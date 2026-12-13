package feature_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"
)

// Only run on a dedicated PostgreSQL instance. pg_stat_statements is shared by all sessions.
func recordConfiguratorBaseline(t *testing.T, shop, admin *laraveltest.Client, input map[string]any) {
	dir := os.Getenv("CONFIGURATOR_BASELINE_DIR")
	if dir == "" {
		return
	}
	const product = "/products/maglia-stampa"
	const basket = "/cart?country=IT"
	const methods = "/admin/catalog/checkout-methods"
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT"}, "guest_enabled": true})).AssertRedirect(methods)
	for _, kind := range []string{"pickup", "cash_on_delivery"} {

		method := map[string]any{"name": "Contrassegno", "kind": kind, "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0"}
		if kind == "pickup" {
			method["name"] = "Ritiro"
			method["countries"] = []string{"IT"}
		}
		admin.PostJSON(methods, withMethodRevisions(t, admin, method)).AssertRedirect(methods)
	}
	shipping := catalogID(t, admin, "shop_checkout_methods", "name", "Ritiro")
	payment := catalogID(t, admin, "shop_checkout_methods", "name", "Contrassegno")
	checkout := fmt.Sprintf("/checkout?country=IT&shipping=%d&payment=%d", shipping, payment)
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for lang, prefix := range map[string]string{"it": "", "en": "/en"} {
		write(lang+"-cart.html", shop.Get(prefix+basket).AssertOK().Body)
		write(lang+"-checkout.html", shop.Get(prefix+checkout).AssertProp("quote.totals.gross", "62000").Body)
	}
	clearCart := func() {
		page := shop.Get(basket)
		url := fmt.Sprintf("/cart/items/%d?configuration=true", page.Prop[int64]("quote.lines.0.id"))
		shop.DeleteJSON(url, map[string]any{"revision": page.Prop[int64]("revision")}).AssertRedirect(basket)
	}
	clearCart()
	for lang, prefix := range map[string]string{"it": "", "en": "/en"} {
		write(lang+"-product.html", shop.Get(prefix+product).AssertOK().Body)
	}
	count := func() int64 {
		rows, err := db.Select[struct{ Calls int64 }](shop.Context(), `SELECT coalesce(sum(calls),0)::bigint AS calls FROM pg_stat_statements
   WHERE dbid=(SELECT oid FROM pg_database WHERE datname=current_database()) AND toplevel
   AND query ~* '^\s*(select|insert|update|delete|with)\M' AND query NOT LIKE '%pg_stat_statements%'`)
		if err != nil {
			t.Fatal(err)
		}
		return rows[0].Calls
	}
	type sample struct {
		Step                  string
		Microseconds, Queries int64
		Bytes                 int
	}
	var samples []sample
	for i := range 33 {
		measure := func(step string, request func() *webtest.Response) *webtest.Response {
			before := count()
			start := time.Now()
			response := request()
			elapsed := time.Since(start)
			queries := count() - before
			if queries <= 0 {
				t.Fatalf("%s: nessuna query rilevata", step)
			}
			if i >= 3 {
				samples = append(samples, sample{step, elapsed.Microseconds(), queries, len(response.Body)})
			}
			return response
		}
		measure("product", func() *webtest.Response { return shop.Get(product) }).AssertProp("configurator.minimum", 3)
		measure("quote", func() *webtest.Response {
			return shop.PostJSON(product+"/quote", map[string]any{"lines": input["lines"]})
		}).AssertJSONPath("options.0.gross", "8000")
		input["request_key"] = fmt.Sprintf("%032x", i+10)
		measure("add", func() *webtest.Response { return shop.WithoutRedirects().PostJSON("/cart/configurations", input) }).AssertRedirect(basket)
		measure("checkout", func() *webtest.Response { return shop.Get(checkout) }).AssertProp("quote.totals.gross", "62000")
		clearCart()
	}
	raw, err := json.MarshalIndent(samples, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	write("samples.json", string(raw))
}
