package supplierconnectors

import (
	"app/internal/supplierconnectors/koala"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestSupplierPublicFeeds(t *testing.T) {
	if os.Getenv("TEST_PUBLIC_SUPPLIER_FEEDS") != "1" {
		t.Skip("Download HTTPS opzionale")
	}
	for _, id := range []string{"portwest", "silicon"} {
		t.Run(id, func(t *testing.T) {
			p := Probe{Supplier: id, Channel: "api", Endpoint: koala.Remotes[id].Endpoint}
			b, e := SupplierFile(context.Background(), FileRequest{Supplier: id, Access: p})
			if e != nil {
				t.Fatal(e)
			}
			m, e := koala.Stock(id, bytes.NewReader(b))
			if e != nil {
				t.Fatal(e)
			}
			zero := 0
			for _, v := range m {
				if v == 0 {
					zero++
				}
			}
			t.Log(id, len(m), zero)
			if len(m) == 0 || zero == len(m) {
				t.Fatal("feed vuoto o senza disponibilità")
			}
		})
	}
}
func TestSupplierFixedEndpoints(t *testing.T) {
	for id, src := range koala.Remotes {
		p := Probe{Supplier: id, Channel: koala.Channel(id), Endpoint: src.Endpoint + "/altro"}
		if _, e := remoteStock(context.Background(), p); e == nil {
			t.Fatal(id)
		}
		if p.Channel == "api" && (Config{API: p.Endpoint}).Valid(id) {
			t.Fatal("endpoint arbitrario", id)
		}
	}
}
func TestSupplierSiggi(t *testing.T) {
	if n := siggiLatest([]string{"FTDB2X2026122401.CSV", "FTDB2X2026122402.CSV", "FTDB2X2099010101.CSV", "FTDB2X../evil.csv"}, "20261224"); n != "FTDB2X2026122402.CSV" {
		t.Fatal(n)
	}
	if !siggiValid([]byte("SKU;QTY\nX;1")) || siggiValid([]byte("X;Y\n")) || siggiValid([]byte("a;b\na;b\nc")) {
		t.Fatal("validazione CSV")
	}
	if _, e := SiggiFile(context.Background(), Probe{Supplier: "siggi", Channel: "transfer", Endpoint: koala.Remotes["siggi"].Endpoint}, nil); e == nil {
		t.Fatal("chiave non verificata")
	}
}

func TestSupplierOnlineCatalogs(t *testing.T) {
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	for id, path := range map[string]string{"basic": "/ListaProdotti", "makito": ".php", "sipec": "anagrafiche_articoli/", "promit": "/listino", "james_ross": "/it/productsByCategory", "stricker": "/file", "silicon": "/articoli-listino-full.xml", "torregrossa": "/products"} {
		t.Run(id, func(t *testing.T) {
			calls := 0
			http.DefaultTransport = transport(func(r *http.Request) (*http.Response, error) {
				calls++
				status := 200
				body := "[]"
				if id == "james_ross" && calls == 1 {
					status = 201
					body = `{"accessToken":"mock"}`
				} else if !strings.HasSuffix(r.URL.Path, path) {
					t.Fatal(r.URL.Path)
				}
				if id == "basic" {
					var d map[string]string
					if r.Method != "POST" || r.Header.Get("Authorization") != "Basic mock" || json.NewDecoder(r.Body).Decode(&d) != nil || d["marchio"] != "JHK" {
						t.Fatal("marchio Basic")
					}
				}
				if id == "makito" {
					if r.URL.Scheme != "https" || r.URL.Host != "print.makito.es" || r.URL.Query().Get("pszinternal") != "mock" || calls == 1 && (r.URL.Query().Get("ldl") != "ita" || !strings.HasSuffix(r.URL.Path, "/ItemDataFile.php")) || calls == 2 && !strings.HasSuffix(r.URL.Path, "/PriceListFile.php") {
						t.Fatal("URL Makito")
					}
					body = "<products/>"
				}
				if id == "promit" && (r.URL.Query().Has("api") || r.URL.Query().Get("user") != "price-user") {
					t.Fatal("unexpected stock key")
				}
				if id == "torregrossa" {
					if r.URL.Host != "www.grafichetorregrossa.it" || r.Header.Get("Authorization") != "Bearer mock" || calls > 2 {
						t.Fatal("pagination")
					}
					body = fmt.Sprintf(`{"links":{"next":"https://other.invalid"},"data":[{"model":"M%d"}],"meta":{"current_page":%d,"last_page":2,"total":2}}`, calls, calls)
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
			})
			src := koala.Remotes[id]
			p := Probe{Supplier: id, Endpoint: src.Endpoint, Channel: "api", Credentials: map[string]string{}}
			for _, k := range src.Keys {
				p.Credentials[k] = "mock"
			}
			if id == "promit" {
				p.Credentials = map[string]string{"prices": "price-user"}
			}
			b, e := SupplierFile(context.Background(), FileRequest{Supplier: id, Access: p, Catalog: true, Brand: "JHK"})
			if e != nil || len(b) == 0 || calls == 0 {
				t.Fatal(e)
			}
			if (id == "makito" || id == "stricker" || id == "james_ross" || id == "torregrossa") && calls != 2 {
				t.Fatal(calls)
			}
		})
	}
	if _, err := torregrossaProducts(func(n int) ([]byte, error) {
		return []byte(`{"data":[{"model":"A"}],"meta":{"current_page":1,"last_page":1,"total":2}}`), nil
	}); err == nil {
		t.Fatal("catalogo troncato")
	}
}

func TestSupplierTopTexExport(t *testing.T) {
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	access := Probe{Supplier: "toptex", Channel: "api", Endpoint: koala.Remotes["toptex"].Endpoint, Credentials: map[string]string{"api_user": "customer", "api_password": "secret", "catalog": "key"}}
	calls := 0
	http.DefaultTransport = transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Host != "api.toptex.io" || r.Header.Get("x-api-key") != "key" || r.Header.Get("Authorization") != "" || calls > 1 && r.Header.Get("x-toptex-authorization") != "test" {
			t.Fatal("autenticazione TopTex")
		}
		var body string
		switch r.URL.Path {
		case "/v3/authenticate":
			body = `{"token":"test"}`
		case "/v3/products/all":
			if r.URL.Query().Get("brand") != "A & B" || r.URL.Query().Get("page_number") != "2" {
				t.Fatal("marchio o pagina")
			}
			body = `{"page_size":"3","page_number":"2","total_count":4,"items":[{"brand":"A & B","catalogReference":"a b","saleState":"active","designation":{"it":"Maglia"},"colors":[{"saleState":"active","colors":{"it":"Blu"},"sizes":[{"sku":"abc","saleState":"active","size":"L","orderMode":["unite"]}]}]}]}`
		case "/v3/products/price":
			body = `[{"sku":"abc","catalogReference":"a b","prices":[{"quantity":1,"price":3}]}]`
		case "/v3/products/inventory":
			body = `{"sku":"abc","catalogReference":"a b","warehouses":[{"id":"toptex","stock":0}]}`
		default:
			t.Fatal(r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	req := FileRequest{Access: access, Supplier: "toptex", Page: 2, Brand: "A & B"}
	b, err := SupplierFile(context.Background(), req)
	if err != nil || calls != 4 {
		t.Fatal(err, calls)
	}
	m, err := koala.Stock("toptex", bytes.NewReader(b))
	if v, ok := m["TTX-ABC"]; err != nil || !ok || v != 0 {
		t.Fatal(err, m)
	}
	req.Page = 0
	if _, e := SupplierFile(context.Background(), req); e == nil || calls != 4 {
		t.Fatal("pagina non valida")
	}
	if (topPage{Page: 1, Size: 3, Total: 2, Items: []json.RawMessage{nil}}).valid(1, 3) {
		t.Fatal("pagina troncata")
	}
}

func TestSupplierSocimPublicForm(t *testing.T) {
	if os.Getenv("TEST_PUBLIC_SUPPLIER_FEEDS") != "1" {
		t.Skip("Pagina pubblica opzionale")
	}
	res, err := session(socimHost).Get(SocimPortal)
	if err != nil {
		t.Fatal("pagina non disponibile")
	}
	defer res.Body.Close()
	target, v, u, p := socimForm(res.Body)
	if target == "" || len(v) == 0 || u == "" || p == "" {
		t.Fatal("modulo di accesso non riconosciuto")
	}
}
func TestSupplierSocimSession(t *testing.T) {
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old; socimSession.client = nil }()
	const form = `<form id="loginTabView:test" action="/Web/views/web/webuplogin.jsf"><input name="_csrf" value="test1"><input name="javax.faces.ViewState" value="test2"><input name="loginTabView:test:u" data-inputname="username"><input name="loginTabView:test:p" data-inputname="password"><button id="loginTabView:test:loginRolesFun"></button></form>`
	if target, _, _, _ := socimForm(strings.NewReader(strings.Replace(form, "/Web/", "https://example.net/Web/", 1))); target != "" {
		t.Fatal("destinazione non consentita")
	}
	img := socimHost + "/Web/javax.faces.resource/AR%253B%253BAA10.jsf?ln=smeupImages"
	logins := 0
	http.DefaultTransport = transport(func(r *http.Request) (*http.Response, error) {
		h := http.Header{}
		body := form
		switch r.URL.String() {
		case SocimPortal:
			if r.Method == "POST" {
				logins++
				if r.FormValue("loginTabView:test:p") != "test-password" || r.FormValue("_csrf") != "test1" || r.FormValue("javax.faces.ViewState") != "test2" {
					t.Fatal("form incompleto")
				}
				h.Set("Set-Cookie", "sid=test; Secure; Path=/")
				body = `<partial-response><redirect url="/Web/views/web/webup.jsf"/></partial-response>`
			}
		case img:
			if r.Header.Get("Cookie") != "sid=test" || r.Header.Get("Authorization") != "" {
				t.Fatal("sessione non isolata")
			}
			body = "\xff\xd8\xff"
		default:
			t.Fatal("destinazione inattesa")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: h}, nil
	})
	req := FileRequest{Supplier: "socim", Image: img, Access: Probe{Supplier: "socim", Channel: "portal", Endpoint: SocimPortal, Credentials: map[string]string{"portal_user": "test", "portal_password": "test-password"}}}
	for _, u := range []string{"test", "test", "other"} {
		req.Access.Credentials["portal_user"] = u
		if _, e := SupplierFile(context.Background(), req); e != nil {
			t.Fatal(e)
		}
	}
	if logins != 2 {
		t.Fatal(logins)
	}
}

func TestSupplierImacoJPEG(t *testing.T) {
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	data := "\xff\xd8\xff"
	http.DefaultTransport = transport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
	})
	req := FileRequest{Supplier: "imaco", Image: "https://store.imacosrl.com/upload/immagini_prodotto/285/img.bmp"}
	b, e := SupplierFile(context.Background(), req)
	if e != nil || string(b) != data {
		t.Fatal(e)
	}
	data = "<html>missing</html>"
	if _, e = SupplierFile(context.Background(), req); e == nil {
		t.Fatal("pagina di errore accettata")
	}
}
