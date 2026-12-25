package supplierconnectors

import (
	"context"
	"crypto/sha256"
	"encoding/xml"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"app/internal/supplierconnectors/koala"
	"golang.org/x/net/html"
)

const socimHost = "https://b2b.socim.it"
const SocimPortal = socimHost + "/Web/views/web/webuplogin.jsf"

var socimAction = regexp.MustCompile(`^/Web/views/web/webuplogin\.jsf(;jsessionid=[a-zA-Z0-9._-]+)?$`)

func socimForm(r io.Reader) (string, url.Values, string, string) {
	z := html.NewTokenizer(io.LimitReader(r, 2<<20))
	var form, action, user, pass, submit string
	values := url.Values{}
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			return "", nil, "", ""
		}
		t := z.Token()
		if kind == html.EndTagToken && t.Data == "form" {
			if form != "" && submit != "" && user != "" && pass != "" && user != pass && values.Get("_csrf") != "" && values.Get("javax.faces.ViewState") != "" {
				values.Set("javax.faces.partial.ajax", "true")
				values.Set("javax.faces.source", submit)
				values.Set("javax.faces.partial.execute", "@all")
				values.Set("javax.faces.partial.render", form)
				values.Set(submit, submit)
				values.Set(form, form)
				values.Set("loginTabView_active", "0")
				return socimHost + action, values, user, pass
			}
			form = ""
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		a := map[string]string{}
		for _, kv := range t.Attr {
			a[kv.Key] = kv.Val
		}
		if t.Data == "form" {
			form, submit, user, pass = "", "", "", ""
			values = url.Values{}
			if strings.HasPrefix(a["id"], "loginTabView:") && socimAction.MatchString(a["action"]) {
				form, action = a["id"], a["action"]
			}
		}
		if form == "" {
			continue
		}
		name := a["name"]
		if t.Data == "button" && a["id"] == form+":loginRolesFun" {
			submit = a["id"]
		}
		if t.Data != "input" {
			continue
		}
		if name == "_csrf" || name == "javax.faces.ViewState" {
			values.Set(name, a["value"])
		}
		if !strings.HasPrefix(name, form+":") {
			continue
		}
		switch a["data-inputname"] {
		case "username":
			user = name
		case "password":
			pass = name
		}
	}
}

func socimLogin(ctx context.Context, p Probe, client *http.Client) bool {
	if p.Supplier != "socim" || p.Channel != "portal" || p.Endpoint != SocimPortal || p.Credentials["portal_user"] == "" || p.Credentials["portal_password"] == "" {
		return false
	}
	req, e := http.NewRequestWithContext(ctx, "GET", SocimPortal, nil)
	if e != nil {
		return false
	}
	res, e := client.Do(req)
	if e != nil {
		return false
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return false
	}
	target, values, user, pass := socimForm(res.Body)
	if target == "" {
		return false
	}
	values.Set(user, p.Credentials["portal_user"])
	values.Set(pass, p.Credentials["portal_password"])
	req, e = http.NewRequestWithContext(ctx, "POST", target, strings.NewReader(values.Encode()))
	if e != nil {
		return false
	}
	req.Header.Set("Faces-Request", "partial/ajax")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded;charset=UTF-8")
	req.Header.Set("Referer", SocimPortal)
	req.Header.Set("Origin", socimHost)
	resp, e := client.Do(req)
	if e != nil {
		return false
	}
	defer resp.Body.Close()
	var reply struct {
		Redirect struct {
			URL string `xml:"url,attr"`
		} `xml:"redirect"`
	}
	if resp.StatusCode != 200 || xml.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&reply) != nil {
		return false
	}
	dest, e := url.Parse(reply.Redirect.URL)
	return e == nil && dest.User == nil && (dest.Host == "" && dest.Scheme == "" || dest.Host == "b2b.socim.it" && dest.Scheme == "https") && strings.HasSuffix(dest.Path, "/webup.jsf")
}

// Reuse the portal cookie only within one short batch with the same account.
var socimSession struct {
	sync.Mutex
	account [32]byte
	client  *http.Client
	until   time.Time
}

func socimImage(ctx context.Context, in FileRequest) ([]byte, error) {
	p := in.Access
	if p.Supplier != "socim" || p.Channel != "portal" || p.Endpoint != SocimPortal || !koala.ImageURL("socim", in.Image) {
		return nil, remoteError
	}
	key := sha256.Sum256([]byte(p.Credentials["portal_user"] + "\x00" + p.Credentials["portal_password"]))
	socimSession.Lock()
	defer socimSession.Unlock()
	client := socimSession.client
	if client == nil || key != socimSession.account || time.Now().After(socimSession.until) {
		client = session(socimHost)
		if !socimLogin(ctx, p, client) {
			return nil, remoteError
		}
		socimSession.client, socimSession.account, socimSession.until = client, key, time.Now().Add(5*time.Minute)
	}
	req, e := http.NewRequestWithContext(ctx, "GET", in.Image, nil)
	if e != nil {
		return nil, remoteError
	}
	req.Header.Set("Referer", socimHost+"/Web/")
	resp, e := client.Do(req)
	if e != nil {
		return nil, remoteError
	}
	defer resp.Body.Close()
	b, e := io.ReadAll(io.LimitReader(resp.Body, (16<<20)+1))
	if resp.StatusCode == 200 && e == nil && len(b) <= 16<<20 {
		switch http.DetectContentType(b) {
		case "image/jpeg", "image/png", "image/webp":
			return b, nil
		}
	}
	if resp.StatusCode == 401 || resp.StatusCode == 403 || strings.Contains(http.DetectContentType(b), "text/html") {
		socimSession.client = nil
	}
	return nil, remoteError
}
