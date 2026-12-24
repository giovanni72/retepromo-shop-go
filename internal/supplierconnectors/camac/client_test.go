package camac

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestLiveCamac(t *testing.T) {
	if os.Getenv("CAMAC_READ_ONLY") != "1" {
		t.Skip("test API su richiesta")
	}
	var keys [2]string
	if err := json.NewDecoder(os.Stdin).Decode(&keys); err != nil || keys[0] == "" || keys[1] == "" {
		t.Fatal("credenziali di test assenti")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	brands, err := Fetch(ctx, Request{Operation: "brands", Token: keys[0]})
	if err != nil {
		t.Fatal(err)
	}
	labels, err := Labels(brands)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("marchi", len(labels))
	if labels["379420"] == "" {
		t.Fatal("marchio pilota non disponibile")
	}
	page, err := Fetch(ctx, Request{Operation: "catalog", Brand: "379420", Page: 1, Token: keys[0]})
	if err != nil {
		t.Fatal(err)
	}
	var p Page
	if err = json.Unmarshal(page, &p); err != nil || len(p.Items) == 0 {
		t.Fatal("pagina non valida", err)
	}
	t.Log("pagina", len(p.Items), "totale", p.Total)
	for n := 2; len(p.Items) < p.Total; n++ {
		raw, e := Fetch(ctx, Request{Operation: "catalog", Brand: "379420", Page: n, Token: keys[0]})
		var next Page
		if e != nil || json.Unmarshal(raw, &next) != nil || next.Total != p.Total || len(next.Items) != min(PageSize, p.Total-len(p.Items)) {
			t.Fatal("pagina non coerente", n, e)
		}
		p.Items = append(p.Items, next.Items...)
	}
	opts := Options{}
	for _, attr := range OptionNames {
		b, e := Fetch(ctx, Request{Operation: "options", Path: attr, Token: keys[0]})
		if e != nil {
			t.Fatal(e)
		}
		opts[attr], e = Labels(b)
		if e != nil {
			t.Fatal(e)
		}
	}
	parents := map[string]Item{}
	child := map[string][]Item{}
	for _, i := range p.Items {
		parts := strings.SplitN(i.SKU, "-", 3)
		if len(parts) == 3 {
			child[parts[0]] = append(child[parts[0]], i)
		} else {
			parents[parts[0]] = i
		}
	}
	valid, missing, variantsCount := 0, 0, 0
	photo := false
	for code, variants := range child {
		base, ok := parents[code]
		if !ok {
			missing++
			continue
		}
		product := Normalize(base, variants, opts)
		if product.Problem != "" {
			t.Log(product.Problem)
			continue
		}
		valid++
		variantsCount += len(product.Variants)
		if !photo && len(product.Images) > 0 && len(product.Variants) > 0 {
			image, e := Fetch(ctx, Request{Operation: "image", Path: product.Images[0]})
			if e != nil {
				t.Error(e)
			}
			t.Log("immagine", http.DetectContentType(image), "varianti", len(product.Variants))
			photo = strings.HasPrefix(http.DetectContentType(image), "image/")
		}
	}
	t.Log("modelli validi", valid, "varianti", variantsCount, "padri da recuperare", missing)
	if !photo || valid == 0 {
		t.Fatal("nessun modello con foto verificata")
	}
	data, err := Fetch(ctx, Request{Operation: "stock", Token: keys[1]})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := Stock(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("disponibilità", len(rows))
}

type mock func(*http.Request) (*http.Response, error)

func (m mock) RoundTrip(r *http.Request) (*http.Response, error) { return m(r) }
func TestCamacDownloadScopes(t *testing.T) {
	n := 0
	c := &http.Client{Transport: mock(func(r *http.Request) (*http.Response, error) {
		n++
		body := "ok"
		if n == 1 {
			if r.Header.Get("Authorization") != "Bearer fixture" {
				t.Fatal("token mancante")
			}
			body = fmt.Sprintf(`"https://api.action-wear.com/rest/V1/export-download?expires=%d&signature=x&file=export%%2Fstock%%2Fexport_stockall.json.zip"`, time.Now().Unix()+60)
		} else if r.Header.Get("Authorization") != "" {
			t.Fatal("token inviato al download firmato")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	if _, err := fetch(t.Context(), c, Request{Token: "fixture", Operation: "stock"}); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	if _, err := fetch(t.Context(), c, Request{Token: "fixture", Operation: "image", Path: "/../bad"}); err == nil {
		t.Fatal("percorso non valido")
	}
}

func TestCamacRules(t *testing.T) {
	for code, want := range map[string]int64{"102": 10, "103": 50, "104": 1, "105": 10, "106": 1} {
		if n := packs(map[string]string{"camac_order": code, "camac_imballo": "10", "camac_cartone": "50"}); n != want {
			t.Fatal(code, n)
		}
	}
	var page Page
	err := json.Unmarshal([]byte(`{"items":[{"sku":"AX","name":"Polo","custom_attributes":[{"attribute_code":"camac_fit","value":"1"}]},{"sku":"AX-NV-52/46","price":3.558,"custom_attributes":[{"attribute_code":"camac_order","value":"103"},{"attribute_code":"camac_cartone","value":"12"}]},{"sku":"AX-Y-L","price":3,"custom_attributes":[{"attribute_code":"camac_order","value":"103"},{"attribute_code":"camac_cartone","value":"12"},{"attribute_code":"product_labels","value":"{\"outlet\":{\"value\":1}}"}]},{"sku":"AX-Z-L","custom_attributes":[{"attribute_code":"product_labels","value":"{\"stockout\":{\"value\":1}}"}]}]}`), &page)
	if err != nil {
		t.Fatal(err)
	}
	p := Normalize(page.Items[0], page.Items[1:], Options{"camac_fit": {"1": "Regular"}})
	if p.Packs != 12 || len(p.Variants) != 2 || p.Variants[1].SKU != "CMC-AX-Y-L" || p.Variants[0].Size != "52/46" || p.Variants[0].Net != 35580 || !strings.Contains(p.Description, "Regular") {
		t.Fatal(p)
	}
}
