package supplierconnectors

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"app/internal/supplierconnectors/koala"
)

var remoteError = errors.New("Download file non riuscito. Verifica endpoint e accessi del fornitore")

func remoteStock(ctx context.Context, p Probe) ([]byte, error) {
	return remoteFeed(ctx, FileRequest{Access: p})
}
func remoteFeed(ctx context.Context, in FileRequest) ([]byte, error) {
	p, catalog := in.Access, in.Catalog
	if catalog && !koala.OnlineCatalogs[p.Supplier] {
		return nil, remoteError
	}
	remote, ok := koala.Remotes[p.Supplier]
	if !ok || p.Endpoint != remote.Endpoint || p.Channel != koala.Channel(p.Supplier) {
		return nil, remoteError
	}
	if catalog && p.Supplier == "promit" {
		remote.Keys = []string{"prices"}
	}
	for _, k := range remote.Keys {
		if p.Credentials[k] == "" || strings.ContainsAny(p.Credentials[k], "\x00\r\n") {
			return nil, remoteError
		}
	}
	if p.Channel == "transfer" {
		return download(ctx, p, "stock")
	}
	client := http.Client{Timeout: 120 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	user, pass, token := p.Credentials["api_user"], p.Credentials["api_password"], p.Credentials["catalog"]
	send := func(target string, body map[string]string, auth string) ([]byte, error) {
		method := "GET"
		var reader io.Reader
		if body != nil {
			method = "POST"
			b, _ := json.Marshal(body)
			reader = bytes.NewReader(b)
		}
		req, e := http.NewRequestWithContext(ctx, method, target, reader)
		if e != nil {
			return nil, remoteError
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if p.Supplier == "toptex" {
			req.Header.Set("x-api-key", token)
			if auth != "" {
				req.Header.Set("x-toptex-authorization", auth)
			}
		} else if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		if p.Supplier == "silan" {
			req.SetBasicAuth(user, pass)
		}
		if p.Supplier == "imaco" {
			req.Header.Set("Origin", "https://portale.imacosrl.com")
			req.Header.Set("Referer", "https://portale.imacosrl.com/")
		}
		resp, e := client.Do(req)
		if e != nil {
			return nil, remoteError
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK && !(p.Supplier == "james_ross" && body != nil && resp.StatusCode == http.StatusCreated) {
			return nil, remoteError
		}
		const limit = 48 << 20
		b, e := io.ReadAll(io.LimitReader(resp.Body, limit+1))
		if e != nil || len(b) == 0 || len(b) > limit {
			return nil, remoteError
		}
		return b, nil
	}
	if p.Supplier == "toptex" {
		return topExport(in, send)
	}
	endpoint := remote.Endpoint
	if catalog {
		switch p.Supplier {
		case "torregrossa":
			return torregrossaProducts(func(page int) ([]byte, error) {
				return send(fmt.Sprintf("https://www.grafichetorregrossa.it/api/v1/products?per_page=200&page=%d", page), nil, "Bearer "+token)
			})
		case "sipec":
			endpoint = "https://www.sipec.com/d/api-rivenditori/download-database/anagrafiche_articoli/"
		case "promit":
			return send("https://webservice.promitspa.it/listino?"+url.Values{"user": {p.Credentials["prices"]}, "type": {"json"}, "mode": {"file"}}.Encode(), nil, "")
		case "james_ross":
			endpoint = "https://api.jamesross.it/api/v1/it/productsByCategory?offset=0&limit=10000"
		case "basic":
			if koala.BasicBrands[in.Brand] == "" {
				return nil, remoteError
			}
			return send("https://webapi-basic.sys-web.it/Basic.WebAPI/api/Basic/ListaProdotti", map[string]string{"marchio": in.Brand}, "Basic "+token)
		case "makito":
			const base = "https://print.makito.es/user/xml/"
			return downloadBundle([]string{"alldatafile_ita.xml", "pricefile.xml"}, func(name string) ([]byte, error) {
				target := base + "ItemDataFile.php?ldl=ita&pszinternal="
				if name == "pricefile.xml" {
					target = base + "PriceListFile.php?pszinternal="
				}
				return send(target+url.QueryEscape(token), nil, "")
			})
		case "stricker":
			return downloadBundle([]string{"products_IT.json", "optionals_IT.json"}, func(name string) ([]byte, error) {
				part := strings.TrimSuffix(name, "_IT.json")
				return send(endpoint+"?"+url.Values{"AccessKey": {token}, "data": {part}, "lang": {"IT"}, "extension": {"json"}}.Encode(), nil, "")
			})
		}
	}
	switch p.Supplier {
	case "portwest", "silicon", "silan":
		return send(endpoint, nil, "")
	case "torregrossa":
		return send(endpoint, nil, "Bearer "+token)
	case "basic":
		return send(endpoint, map[string]string{}, "Basic "+token)
	case "sipec":
		return send(endpoint+"?formato=json", nil, "api-key "+token)
	case "stricker":
		return send(endpoint+"?"+url.Values{"AccessKey": {token}, "data": {"stocks"}, "lang": {"IT"}, "extension": {"json"}}.Encode(), nil, "")
	case "promit":
		return send(endpoint+"?"+url.Values{"user": {user}, "api": {token}, "type": {"json"}}.Encode(), nil, "")
	case "makito":
		return send(endpoint+"?pszinternal="+url.QueryEscape(token), nil, "")
	case "james_ross":
		b, e := send("https://api.jamesross.it/api/v1/auth/login", map[string]string{"email": user, "password": pass}, "")
		var auth struct{ AccessToken string }
		if e != nil || json.Unmarshal(b, &auth) != nil || auth.AccessToken == "" {
			return nil, remoteError
		}
		return send(endpoint, nil, "Bearer "+auth.AccessToken)
	case "imaco":
		b, e := send(endpoint+"/login", map[string]string{"username": user, "apikey": pass}, "")
		var login struct{ Data struct{ Token string } }
		if e != nil || json.Unmarshal(b, &login) != nil || login.Data.Token == "" {
			return nil, remoteError
		}
		b, e = send(endpoint+"/listiniUpload/generaCsvEcommerceDisp/", map[string]string{"tipologiaOrdine": "1"}, "Bearer "+login.Data.Token)
		var files struct{ Data []string }
		if e != nil || json.Unmarshal(b, &files) != nil || len(files.Data) == 0 {
			return nil, remoteError
		}
		u, e := url.Parse(files.Data[0])
		if e != nil || u.Scheme != "https" || u.Host != "api.portale.imacosrl.com" || u.User != nil || !strings.HasSuffix(strings.ToLower(u.Path), ".csv") {
			return nil, remoteError
		}
		return send(u.String(), nil, "")
	case "socim":
		q := url.Values{"usr": {user}, "pwd": {pass}, "server": {p.Credentials["company"]}, "env": {p.Credentials["customer"]}, "device": {"W"}}
		b, e := send(endpoint+"/AuthenticateService?"+q.Encode(), nil, "")
		var login struct {
			Info struct {
				Code      string `xml:"Codice,attr"`
				Key       string `xml:"J8_HASH_KEY,attr"`
				Timestamp string `xml:"ProviderTime,attr"`
			} `xml:"Oggetto"`
		}
		if e != nil || xml.Unmarshal(b, &login) != nil || login.Info.Code == "" || login.Info.Key == "" || login.Info.Timestamp == "" {
			return nil, remoteError
		}
		i := login.Info
		const fn = "F(EXB;XWSE_0014;LAB.DIS)1(AR;ART;)2(;;)INPUT()"
		signature := fmt.Sprintf("%x", sha1.Sum([]byte(i.Code+fn+i.Timestamp+"SME"+i.Key+"UP")))
		q = url.Values{"timestamp": {i.Timestamp}, "FUN": {fn}, "codcon": {i.Code}, "hash": {signature}, "outfor": {"JSON"}}
		return send(endpoint+"/A39Service?"+q.Encode(), nil, "")
	}
	return nil, remoteError
}

// Do not forward the bearer token to pagination links supplied by the feed.
func torregrossaProducts(fetch func(int) ([]byte, error)) ([]byte, error) {
	var out struct {
		Data []json.RawMessage `json:"data"`
	}
	remaining := 64 << 20
	last, total := 0, 0
	seen := map[string]bool{}
	for n := 1; n <= 500; n++ {
		var page struct {
			Data []json.RawMessage
			Meta struct {
				Page  int `json:"current_page"`
				Last  int `json:"last_page"`
				Total int
			}
		}
		b, e := fetch(n)
		remaining -= len(b)
		if e != nil || remaining < 0 || json.Unmarshal(b, &page) != nil || page.Meta.Page != n || len(page.Data) == 0 || len(page.Data) > 200 {
			return nil, remoteError
		}
		if n == 1 {
			last, total = page.Meta.Last, page.Meta.Total
		}
		if last < n || last > 500 || last != page.Meta.Last || total != page.Meta.Total || total < 1 || total > last*200 {
			return nil, remoteError
		}
		for _, row := range page.Data {
			var item struct{ Model string }
			if json.Unmarshal(row, &item) != nil || item.Model == "" || seen[item.Model] {
				return nil, remoteError
			}
			seen[item.Model] = true
			out.Data = append(out.Data, row)
		}
		if n == last {
			if len(out.Data) != total {
				return nil, remoteError
			}
			return json.Marshal(out)
		}
	}
	return nil, remoteError
}

func downloadBundle(names []string, fetch func(string) ([]byte, error)) ([]byte, error) {
	var out bytes.Buffer
	writer := zip.NewWriter(&out)
	remaining := 192 << 20
	for _, name := range names {
		b, e := fetch(name)
		remaining -= len(b)
		if e != nil || remaining < 0 || strings.HasSuffix(name, ".json") && !json.Valid(b) {
			return nil, remoteError
		}
		file, e := writer.Create(name)
		if e != nil {
			return nil, remoteError
		}
		if _, e = file.Write(b); e != nil {
			return nil, remoteError
		}
	}
	if writer.Close() != nil || out.Len() > 64<<20 {
		return nil, remoteError
	}
	return out.Bytes(), nil
}
