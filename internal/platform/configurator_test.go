package platform

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"app/internal/shopmodules"
	"app/support/offerpricing"
	"github.com/jackc/pgx/v5"
)

func enableConfigurator(t *testing.T, r *Registry, s Store) Store {
	t.Helper()
	op := operator{registry: r}
	_, err := op.apply(t.Context(), action{Domain: s.Domain, Revision: s.Revision, Operation: "plan", Plan: "Pro", Configurator: true})
	if err != nil {
		t.Fatal(err)
	}
	updated, err := r.ByID(t.Context(), s.ID)
	if err != nil || !updated.Configurator {
		t.Fatal("module not licensed")
	}
	return updated
}

func exerciseVariant(t *testing.T, srv *httptest.Server, conn *pgx.Conn, s Store, slug string, key offerpricing.Key, root, version string) {
	t.Helper()
	ctx := t.Context()
	client := *srv.Client()
	client.Jar, _ = cookiejar.New(nil)
	var digest string
	if s.Configurator {
		entries, err := shopmodules.Load(root)
		if err != nil || len(entries) != 1 {
			t.Fatal("missing test module")
		}
		digest = entries[0].Digest
		if _, err = conn.Exec(ctx, `INSERT INTO product_print_codes(product_id,code_id) SELECT $1,id FROM print_codes WHERE code='A1'`, key.ProductID); err != nil {
			t.Fatal(err)
		}
	}
	send := func(path, payload string, version string, want int, contentType string) []byte {
		t.Helper()
		req, err := http.NewRequest("POST", srv.URL+path, strings.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		req.Host = s.Domain
		req.Header.Set("Content-Type", contentType)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		req.Header.Set("Origin", "http://"+s.Domain)
		req.Header.Set("X-Configurator-Version", version)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil || res.StatusCode != want || strings.Contains(string(data), "11.50") {
			t.Fatalf("%s %s %d %.150s", s.Domain, path, res.StatusCode, data)
		}
		return data
	}
	post := func(path, payload, version string, want int) []byte {
		return send(path, payload, version, want, "application/json")
	}
	var other int64
	if err := conn.QueryRow(ctx, "SELECT id FROM catalog_variants WHERE product_id=$1 AND id<>$2 AND active", key.ProductID, key.VariantID).Scan(&other); err != nil {
		t.Fatal(err)
	}
	lines := fmt.Sprintf(`[{"variant_id":%d,"quantity":30},{"variant_id":%d,"quantity":20}]`, key.VariantID, other)
	payload := `{"country":"IT","lines":` + lines + `}`
	path := "/products/" + slug + "/quote"
	if !s.Configurator {
		post(path, payload, "", 404)
	} else {
		post(path, payload, "old", 409)
		data := post(path, payload, digest, 200)
		var quote struct {
			Revision string
			Goods    string `json:"goods_gross"`
			Options  []struct {
				ID        int64  `json:"combination_id"`
				Gross     string `json:"gross"`
				Technique string `json:"technique"`
				Position  string `json:"position"`
			}
		}
		if err := json.Unmarshal(data, &quote); err != nil || quote.Revision == "" || len(quote.Options) == 0 || quote.Goods == "" {
			t.Fatalf("print options %.200s", data)
		}
		input := fmt.Sprintf(`{"revision":%q,"product_id":%d,"country":"IT","currency":"EUR","request_key":"0123456789abcdef0123456789abcdef","total_gross":%q,"lines":%s,"prints":[]}`, quote.Revision, key.ProductID, quote.Goods, lines)
		post("/cart/configurations", input, digest, 302)
		var printed bool
		for _, option := range quote.Options {
			if option.Technique != "Serigrafia 1 colore" || option.Position != "Fronte" {
				continue
			}
			goods, err := strconv.ParseInt(quote.Goods, 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			extra, err := strconv.ParseInt(option.Gross, 10, 64)
			if err != nil || extra <= 0 {
				t.Fatal("print fee")
			}
			input = fmt.Sprintf(`{"revision":%q,"product_id":%d,"country":"IT","currency":"EUR","request_key":"1123456789abcdef0123456789abcdef","total_gross":"%d","lines":%s,"prints":[{"combination_id":%d,"format":"A4"}]}`, quote.Revision, key.ProductID, goods+extra, lines, option.ID)
			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			if err = writer.WriteField("configuration", input); err != nil {
				t.Fatal(err)
			}
			if err = writer.WriteField("positions", fmt.Sprintf("[%d]", option.ID)); err != nil {
				t.Fatal(err)
			}
			file, err := writer.CreateFormFile("files[0]", "logo.pdf")
			if err != nil {
				t.Fatal(err)
			}
			if _, err = fmt.Fprint(file, "%PDF-1.4 ", s.Domain); err != nil {
				t.Fatal(err)
			}
			if err = writer.Close(); err != nil {
				t.Fatal(err)
			}
			send("/cart/configurations", body.String(), digest, 302, writer.FormDataContentType())
			var content []byte
			if err = conn.QueryRow(ctx, "SELECT content FROM print_artworks WHERE filename='logo.pdf'").Scan(&content); err != nil || string(content) != "%PDF-1.4 "+s.Domain {
				t.Fatal("wrong artwork", err)
			}
			printed = true
			break
		}
		if !printed {
			t.Fatal("print combination missing")
		}
	}
	post("/cart/items", fmt.Sprintf(`{"product_id":%d,"variant_id":%d,"country":"IT","quantity":1}`, key.ProductID, key.VariantID), "", 302)
	var configured, ordinary int
	if err := conn.QueryRow(ctx, `SELECT count(*) FILTER(WHERE quantity=30),count(*) FILTER(WHERE quantity=1) FROM shop_cart_items WHERE product_id=$1 AND variant_id=$2`, key.ProductID, key.VariantID).Scan(&configured, &ordinary); err != nil || ordinary != 1 || configured != map[bool]int{true: 2, false: 0}[s.Configurator] {
		t.Fatalf("cart %s %v %d %d", s.Domain, err, configured, ordinary)
	}
	_, err := conn.Exec(ctx, `UPDATE shop_checkout_settings SET guest_enabled=true;
 INSERT INTO shop_checkout_countries(country) VALUES('IT') ON CONFLICT DO NOTHING;
 INSERT INTO shop_checkout_methods(name,kind,active,fee_kind) VALUES('Ritiro','pickup',true,'fixed'),('Contrassegno','cash_on_delivery',true,'fixed');
 INSERT INTO shop_checkout_destinations(method_id,country) SELECT id,'IT' FROM shop_checkout_methods WHERE kind='pickup';`)
	if err != nil {
		t.Fatal(err)
	}
	var shipping, payment int64
	if err = conn.QueryRow(ctx, `SELECT min(id) FILTER(WHERE kind='pickup'), min(id) FILTER(WHERE kind='cash_on_delivery') FROM shop_checkout_methods`).Scan(&shipping, &payment); err != nil {
		t.Fatal(err)
	}
	post("/checkout/guest-details", `{"kind":"private","contact":{"email":"ordine@example.test","first_name":"Ada","last_name":"Rossi"},"shipping":{"recipient_first_name":"Ada","recipient_last_name":"Rossi","phone":"+390612345678","shipping_country":"IT","shipping_street":"Via Roma","shipping_number":"12","shipping_city":"Roma","shipping_postal":"00100","shipping_region":"RM"}}`, "", 302)
	req, err := http.NewRequest("GET", fmt.Sprintf("%s/checkout?country=IT&shipping=%d&payment=%d", srv.URL, shipping, payment), nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = s.Domain
	req.Header.Set("X-Inertia", "true")
	req.Header.Set("X-Inertia-Version", version)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var page struct {
		Props struct {
			ReviewToken     string
			SupplierPending bool
		}
	}
	err = json.NewDecoder(res.Body).Decode(&page)
	res.Body.Close()
	if err != nil || page.Props.ReviewToken == "" || !page.Props.SupplierPending {
		t.Fatalf("checkout %d %v pending=%v", res.StatusCode, err, page.Props.SupplierPending)
	}
	post("/checkout/guest-orders", fmt.Sprintf(`{"review_token":%q,"confirm":true}`, page.Props.ReviewToken), "", 302)
	var held, paid, stock, artwork bool
	if err = conn.QueryRow(ctx, `SELECT supplier_pending,payment_status='paid',EXISTS(SELECT FROM shop_order_stock_movements),EXISTS(SELECT FROM print_artworks WHERE order_id=o.id) FROM shop_orders o`).Scan(&held, &paid, &stock, &artwork); err != nil || !held || paid || stock || artwork != s.Configurator {
		t.Fatalf("order %v held %v paid %v stock %v file %v", err, held, paid, stock, artwork)
	}
}
