package feature_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/services"
	"app/support/checkout"
	"app/support/customization"
)

func TestAdminDraftConfiguration(t *testing.T) {
	shop, admin := configuredClients(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	enablePrintCheckout(t, admin)
	product := createPrintProduct(t, shop, admin, 100)
	code := catalogID(t, admin, "print_codes", "code", "A1")
	assignment := fmt.Sprintf("%s/%d/customizations", productsPath, product)
	admin.PutJSON(assignment, map[string]any{"code_id": code, "minimum": 3, "revision": admin.Get(assignment).Prop[int64]("revision")}).AssertRedirect(assignment)
	admin.PutJSON("/admin/settings/artwork", map[string]any{"artwork_required": true}).AssertRedirect("/admin/settings?section=storefront")
	large := catalogID(t, admin, "catalog_variants", "sku", "MAGLIA-L")
	medium := catalogID(t, admin, "catalog_variants", "sku", "MAGLIA-M")
	draft := admin.WithoutRedirects().PostJSON("/admin/orders/drafts", map[string]any{}).AssertStatus(302).Header.Get("Location")
	endpoint := fmt.Sprintf("%s/products/%d", draft, product)
	selection := map[string]any{"revision": 0}
	admin.PostJSON(endpoint+"/configure", map[string]any{"draft": selection, "variant_id": large}).AssertOK().AssertJSONPath("catalog.minimum", 3).AssertJSONPath("variants.0.sku", "MAGLIA-L")
	lines := []map[string]any{{"variant_id": large, "quantity": 30}, {"variant_id": medium, "quantity": 20}}
	request := map[string]any{"draft": selection, "lines": lines, "country": "IT"}
	selection["existing"] = []map[string]any{{"product_id": product, "variant_id": large, "quantity": 80}}
	admin.PostJSON(endpoint+"/quote", request).AssertUnprocessable().AssertInvalid("lines")
	delete(selection, "existing")
	quote := admin.PostJSON(endpoint+"/quote", request).AssertOK().AssertJSONPath("goods_gross", "54000").AssertJSONPath("artwork_required", true).JSON[struct {
		Revision string `json:"revision"`
		Options  []struct {
			ID        int64  `json:"combination_id"`
			Gross     int64  `json:"gross,string"`
			Position  string `json:"position"`
			Technique string `json:"technique"`
		} `json:"options"`
	}]()
	if quote.Revision != quoteRevision(t, shop, lines) {
		t.Fatal("different storefront and draft quote revisions")
	}
	var combo, price int64
	for _, o := range quote.Options {
		if o.Position == "Fronte" && o.Technique == "Serigrafia 1 colore" {
			combo, price = o.ID, o.Gross
		}
	}
	if combo == 0 {
		t.Fatal("missing front printing")
	}
	details := map[string]any{"shipping_id": catalogID(t, admin, "shop_checkout_methods", "name", "Ritiro stampa"), "payment_id": catalogID(t, admin, "shop_checkout_methods", "name", "Alla consegna"),
		"customer": map[string]any{"kind": "private", "billing_same": true, "contact": map[string]string{"email": "print@example.test", "first_name": "Ada", "last_name": "Rossi"}, "shipping": map[string]string{"recipient_first_name": "Ada", "recipient_last_name": "Rossi", "phone": "+390612345678", "shipping_country": "IT", "shipping_street": "Via Roma", "shipping_number": "12", "shipping_city": "Roma", "shipping_postal": "00100", "shipping_region": "RM"}}}
	total := fmt.Sprint(54000 + price)
	config := map[string]any{"product_id": product, "lines": lines, "prints": []map[string]any{{"combination_id": combo, "format": "A4"}}, "currency": "EUR", "total_gross": total, "revision": quote.Revision}
	save := func(files ...webtest.File) *webtest.Response {
		t.Helper()
		positions := []int64{}
		if len(files) > 0 {
			positions = append(positions, combo)
		}
		payload, err := json.Marshal(map[string]any{"details": details, "configuration": config, "revision": 0, "positions": positions})
		if err != nil {
			t.Fatal(err)
		}
		return admin.WithoutRedirects().WithHeader("Accept", "application/json").Upload(draft+"/configurations", url.Values{"payload": {string(payload)}}, files...)
	}
	request["document"] = config
	checkDocument(t, "configured", admin.PostJSON(endpoint+"/quote", request).AssertDownload("quote.pdf").Body)
	delete(request, "document")
	save().AssertUnprocessable().AssertInvalid("artwork")
	file := webtest.FakeImage("files[0]", "logo.png", 2, 2)
	config["total_gross"] = "1"
	save(file).AssertUnprocessable().AssertInvalid("configuration")
	shop.AssertDatabaseCount("draft_artworks", 0)
	config["total_gross"] = total
	save(file).AssertStatus(302)
	save(file).AssertUnprocessable()
	shop.AssertDatabaseCount("draft_artworks", 1).AssertDatabaseCount("shop_cart_items", 0).AssertDatabaseCount("print_artworks", 0)
	stored := admin.Get(draft).AssertPropCount("draft.details.lines", 2).AssertProp("draft.details.lines.1.prints.0.filename", "logo.png").Prop[checkout.DraftDetails]("draft.details")
	stored.Lines[0].Prints = nil
	admin.PutJSON(draft, map[string]any{"revision": 1, "details": stored}).AssertRedirect(draft)
	review := admin.Get(draft+"?review=1").AssertProp("review.snapshot.totals.gross", total).AssertProp("review.snapshot.lines.0.prints.0.filename", "logo.png")
	admin.WithoutRedirects().PostJSON(draft+"/publication", map[string]any{"token": review.Prop[string]("review.token"), "reason": "test", "confirm": true}).AssertStatus(302)
	shop.AssertDatabaseCount("draft_artworks", 0).AssertDatabaseCount("shop_orders", 1).AssertDatabaseHas("print_artworks", db.Values{"filename": "logo.png", "combination_id": combo})
	orderID := catalogID(t, admin, "shop_orders", "payment_status", "pending")
	draft = admin.WithoutRedirects().PostJSON("/admin/orders/drafts", map[string]any{"order_id": orderID}).AssertStatus(302).Header.Get("Location")
	config["revision"] = quoteRevision(t, shop, lines)
	save(file).AssertStatus(302)
	revised := admin.Get(draft+"?review=1").AssertProp("review.snapshot.totals.gross", total)
	admin.WithoutRedirects().PostJSON(draft+"/publication", map[string]any{"token": revised.Prop[string]("review.token"), "reason": "Nuova grafica", "confirm": true}).AssertStatus(302)
	admin.Get(fmt.Sprintf("/admin/orders/%d", orderID)).AssertPropCount("artworks", 2).AssertPropCount("artworks.0.lines", 2).AssertPropCount("artworks.1.lines", 2)

	draft = admin.WithoutRedirects().PostJSON("/admin/orders/drafts", map[string]any{}).AssertStatus(302).Header.Get("Location")
	endpoint = fmt.Sprintf("%s/products/%d", draft, product)
	config["revision"] = quoteRevision(t, shop, lines)
	config["prints"] = nil
	config["total_gross"] = "54000"
	save().AssertStatus(302)
	neutral := admin.Get(draft).AssertPropCount("draft.details.lines", 2).Prop[checkout.DraftDetails]("draft.details")
	admin.Get(draft+"?review=1").AssertProp("review.snapshot.totals.gross", "54000")
	neutral.Lines[0].ConfigurationID = "inventata"
	admin.PutJSON(draft, map[string]any{"revision": 1, "details": neutral}).AssertUnprocessable()
	draft = admin.WithoutRedirects().PostJSON("/admin/orders/drafts", map[string]any{}).AssertStatus(302).Header.Get("Location")
	endpoint = fmt.Sprintf("%s/products/%d", draft, product)
	config["prints"] = []map[string]any{{"combination_id": combo, "format": "A4"}}
	config["total_gross"] = total
	save(file).AssertStatus(302)
	shop.AssertDatabaseCount("draft_artworks", 1)
	admin.PutJSON(draft, map[string]any{"revision": 1, "details": details}).AssertRedirect(draft)
	shop.AssertDatabaseCount("draft_artworks", 0)
	services.From(admin.Context()).Configurator = customization.New("disabled")
	admin.PostJSON(endpoint+"/quote", request).AssertNotFound()
}
