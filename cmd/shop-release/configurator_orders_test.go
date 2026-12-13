package main

import (
	"fmt"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/support/checkout"
	"app/support/fiscal"
)

func configuratorCheckout(t *testing.T, admin *laraveltest.Client) string {
	t.Helper()
	const methods = "/admin/catalog/checkout-methods"
	ctx := admin.Context()
	settings, err := fiscal.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	admin.PutJSON(methods+"/settings", map[string]any{"countries": []string{"IT"}, "guest_enabled": true, "fiscal_revision": settings.Revision}).AssertRedirect(methods)
	ids := []int64{}
	for _, kind := range []string{"pickup", "cash_on_delivery"} {
		rev, err := checkout.LoadMethodRevisions(ctx)
		if err != nil {
			t.Fatal(err)
		}
		admin.PostJSON(methods, map[string]any{"name": kind, "countries": []string{"IT"}, "kind": kind, "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0", "shipping_revision": rev.Shipping, "payment_revision": rev.Payment, "currency": settings.Currency, "price_mode": settings.PriceMode}).AssertRedirect(methods)
		id, err := db.Table("shop_checkout_methods").WhereEq("name", kind).Value[int64](ctx, "id")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	return fmt.Sprintf("/checkout?country=IT&shipping=%d&payment=%d", ids[0], ids[1])
}

func configuratorOrder(t *testing.T, client *laraveltest.Client, path, digest string, product, variant, printing int64) int64 {
	t.Helper()
	shop := client.NewBrowser().WithHeader("X-Configurator-Version", digest)
	lines := []map[string]any{{"variant_id": variant, "quantity": 2}}
	quote := shop.PostJSON("/products/polo/quote", map[string]any{"lines": lines}).AssertOK().AssertJSONPath("options.0.gross", fmt.Sprint(printing)).JSON[struct {
		Revision string `json:"revision"`
		Options  []struct {
			ID int64   `json:"combination_id"`
			A3 *string `json:"a3_gross"`
		} `json:"options"`
	}]()
	if len(quote.Options) != 1 {
		t.Fatalf("expected one print option, got %d", len(quote.Options))
	}
	format := ""
	if quote.Options[0].A3 != nil {
		format = "A4"
	}
	total := 2400 + printing
	shop.PostJSON("/cart/configurations", map[string]any{"revision": quote.Revision, "product_id": product, "country": "IT", "currency": "EUR", "total_gross": fmt.Sprint(total), "request_key": "cafebabe0123456789abcdef01234567", "lines": lines, "prints": []map[string]any{{"combination_id": quote.Options[0].ID, "format": format}}}).AssertRedirect("/cart?country=IT")
	shop.PostJSON("/checkout/guest-details", map[string]any{"kind": "private", "contact": map[string]string{"email": "test@example.test", "first_name": "Ada", "last_name": "Rossi"}, "shipping": map[string]string{"recipient_first_name": "Ada", "recipient_last_name": "Rossi", "phone": "+390612345678", "shipping_country": "IT", "shipping_street": "Via Roma", "shipping_number": "12", "shipping_city": "Roma", "shipping_postal": "00100", "shipping_region": "RM"}}).AssertRedirect("/checkout")
	token := shop.Get(path).AssertProp("quote.totals.gross", fmt.Sprint(total)).Prop[string]("reviewToken")
	shop.WithoutRedirects().PostJSON("/checkout/guest-orders", map[string]any{"review_token": token, "confirm": true}).AssertStatus(302)
	order, err := db.Table("shop_orders").WhereEq("gross_cents", total).Value[int64](shop.Context(), "id")
	if err != nil {
		t.Fatal(err)
	}
	return order
}
