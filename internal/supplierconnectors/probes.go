package supplierconnectors

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/textproto"
	"net/url"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/net/html"
)

func session(origin string) *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Timeout: 15 * time.Second, Jar: jar, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 4 || r.Method != "GET" || r.URL.Scheme+"://"+r.URL.Host != origin || r.URL.User != nil {
			return http.ErrUseLastResponse
		}
		return nil
	}}
}

func api(ctx context.Context, p Probe) bool {
	req, e := http.NewRequestWithContext(ctx, "GET", p.Endpoint, nil)
	if e != nil {
		return false
	}
	key := p.Channel
	if key == "api" {
		key = "catalog"
	}
	if v := p.Credentials[key]; v != "" {
		req.Header.Set("Authorization", "Bearer "+v)
	} else if p.Credentials["api_user"] != "" && p.Credentials["api_password"] != "" {
		req.SetBasicAuth(p.Credentials["api_user"], p.Credentials["api_password"])
	} else {
		return false
	}
	res, e := session("").Do(req)
	if e != nil {
		return false
	}
	defer res.Body.Close()
	return res.StatusCode >= 200 && res.StatusCode < 300 && !strings.Contains(res.Header.Get("Content-Type"), "text/html")
}

func portal(ctx context.Context, p Probe) bool {
	return login(ctx, p, session("https://"+strings.Split(strings.TrimPrefix(p.Endpoint, "https://"), "/")[0]))
}
func login(ctx context.Context, p Probe, client *http.Client) bool {
	user, pass := p.Credentials["portal_user"], p.Credentials["portal_password"]
	if user == "" || pass == "" {
		return false
	}
	start, e := http.NewRequestWithContext(ctx, "GET", p.Endpoint, nil)
	if e != nil {
		return false
	}
	origin := "https://" + start.URL.Host

	res, e := client.Do(start)
	if e != nil {
		return false
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return false
	}
	field, target, logout := "authenticity_token", p.Endpoint, "/users/sign_out"
	values := url.Values{"user[email]": {user}, "user[password]": {pass}, "user[remember_me]": {"0"}}
	if p.Supplier == "camac" {
		field, target, logout = "form_key", origin+"/customer/account/loginPost/", "/customer/account/logout"
		values = url.Values{"login[username]": {user}, "login[password]": {pass}}
	}
	z := html.NewTokenizer(io.LimitReader(res.Body, 2<<20))
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			return false
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		t := z.Token()
		if t.Data != "input" && t.Data != "meta" {
			continue
		}
		attrs := map[string]string{}
		for _, a := range t.Attr {
			attrs[a.Key] = a.Val
		}
		if attrs["name"] == field && attrs["value"] != "" {
			values.Set(field, attrs["value"])
			break
		}
		if field == "authenticity_token" && attrs["name"] == "csrf-token" && attrs["content"] != "" {
			values.Set(field, attrs["content"])
			break
		}
	}
	req, e := http.NewRequestWithContext(ctx, "POST", target, strings.NewReader(values.Encode()))
	if e != nil {
		return false
	}
	req.Header.Set("Origin", origin)
	req.Header.Set("Referer", p.Endpoint)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	result, e := client.Do(req)
	if e != nil {
		return false
	}
	defer result.Body.Close()
	if result.StatusCode != 200 {
		return false
	}
	z = html.NewTokenizer(io.LimitReader(result.Body, 3<<20))
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			return false
		}
		if kind != html.StartTagToken {
			continue
		}
		t := z.Token()
		for _, a := range t.Attr {
			if t.Data != "a" && t.Data != "form" || a.Key != "href" && a.Key != "action" {
				continue
			}
			link, err := start.URL.Parse(a.Val)
			if err == nil && link.Scheme == "https" && link.Host == start.URL.Host && (strings.TrimSuffix(link.Path, "/") == logout || strings.HasPrefix(link.Path, logout+"/")) {
				return true
			}
		}
	}
}

func transfer(ctx context.Context, p Probe, pin string) bool {
	u, e := url.Parse(p.Endpoint)
	user, pass := p.Credentials["transfer_user"], p.Credentials["transfer_password"]
	if e != nil || user == "" || strings.ContainsAny(user+pass, "\r\n\x00") || u.Scheme != "sftp" && u.Scheme != "ftps" {
		return false
	}
	d := net.Dialer{Timeout: 6 * time.Second}
	conn, e := d.DialContext(ctx, "tcp", u.Host)
	if e != nil {
		return false
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(12 * time.Second))
	if u.Scheme == "ftps" {
		if pass == "" {
			return false
		}
		plain := textproto.NewConn(conn)
		if _, _, e = plain.ReadResponse(220); e != nil || plain.PrintfLine("AUTH TLS") != nil {
			return false
		}
		if _, _, e = plain.ReadResponse(234); e != nil {
			return false
		}
		secure := textproto.NewConn(tls.Client(conn, &tls.Config{ServerName: u.Hostname(), MinVersion: tls.VersionTLS12}))
		defer secure.Close()
		if secure.PrintfLine("USER %s", user) != nil {
			return false
		}
		if _, _, e = secure.ReadResponse(331); e != nil || secure.PrintfLine("PASS %s", pass) != nil {
			return false
		}
		_, _, e = secure.ReadResponse(230)
		return e == nil
	}
	if pin == "" {
		return false
	}
	var method ssh.AuthMethod
	if k := p.Credentials["private_key"]; k != "" {
		var signer ssh.Signer
		if phrase := p.Credentials["passphrase"]; phrase != "" {
			signer, e = ssh.ParsePrivateKeyWithPassphrase([]byte(k), []byte(phrase))
		} else {
			signer, e = ssh.ParsePrivateKey([]byte(k))
		}
		if e != nil {
			return false
		}
		method = ssh.PublicKeys(signer)
	} else if pass != "" {
		method = ssh.Password(pass)
	} else {
		return false
	}
	cc, ch, req, e := ssh.NewClientConn(conn, u.Host, &ssh.ClientConfig{User: user, Auth: []ssh.AuthMethod{method}, HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
		if ssh.FingerprintSHA256(k) != pin {
			return errors.New("host key")
		}
		return nil
	}})
	if e != nil {
		return false
	}
	client := ssh.NewClient(cc, ch, req)
	defer client.Close()
	s, e := client.NewSession()
	if e != nil {
		return false
	}
	defer s.Close()
	return s.RequestSubsystem("sftp") == nil
}
