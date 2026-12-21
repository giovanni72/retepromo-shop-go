package feature_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"app/database/factories"
	"app/models"
	"app/services"
	"app/support/cart"
	"app/support/checkout"
	"app/support/customization"
	"app/tests"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"
)

func TestPrintCatalogManagement(t *testing.T) {
	client := tests.NewAdmin(t)
	useRulesSocket(t, client)
	client = withRulesVersion(client)
	const base = "/admin/catalog/customizations"
	client.Get(base).AssertRedirect("/admin/login")
	admin := client.ActingAs(new(client.Create(factories.User.State(factories.Admin))))
	admin.Get(base).AssertRedirect(base + "/matrix")
	admin.Get(base + "?code=2").AssertRedirect(base + "/matrix?code=2")
	for _, section := range []string{"types", "positions", "codes", "tiers"} {
		admin.Get(base + "?section=" + section).AssertRedirect(base + "/" + section)
		admin.Get(base+"/"+section).AssertInertia("Admin/Catalog/Customizations").AssertProp("section", section).AssertPropMissing("prices")
	}
	admin.Get(base+"/matrix").AssertInertia("Admin/Catalog/Customizations").AssertProp("codes.0.code", "A1").AssertProp("tiers.9.minimum", 1000)
	admin.AssertDatabaseCount("print_combinations", 122).AssertDatabaseCount("print_prices", 1220)
	admin.PostJSON(base+"/types", map[string]any{"name": "Stampa a caldo", "active": true}).AssertRedirect(base + "/types")
	admin.PostJSON(base+"/types", map[string]any{"name": "stampa a caldo", "active": true}).AssertUnprocessable()
	typeID := catalogID(t, admin, "print_types", "name", "Stampa a caldo")
	typePath := fmt.Sprintf("%s/types/%d", base, typeID)
	admin.PutJSON(typePath, map[string]any{"revision": 0, "name": "Stampa a caldo", "active": false}).AssertRedirect(base + "/types")
	admin.PutJSON(typePath, map[string]any{"revision": 0, "name": "Obsoleto"}).AssertUnprocessable()
	admin.PostJSON(base+"/positions", map[string]any{"name": "Tasca", "code": "tas", "active": true, "a3_percent_bp": 1500}).AssertRedirect(base + "/positions")
	admin.PostJSON(base+"/tiers", map[string]any{"minimum": 75, "active": false}).AssertRedirect(base + "/tiers")
	admin.WithoutRedirects().PostJSON(base+"/codes", map[string]any{"code": "x1", "name": "Borse", "active": true}).AssertStatus(302)
	code := catalogID(t, admin, "print_codes", "code", "X1")
	pos := catalogID(t, admin, "print_positions", "code", "TAS")
	tier := catalogID(t, admin, "print_tiers", "minimum", 1)
	rates := []map[string]any{{"tier_id": tier, "unit": "0,73", "setup": "4,01"}}
	form := map[string]any{"tier_version": admin.Get(base + "/matrix").Prop[string]("tierVersion"), "code_id": code, "type_id": typeID, "position_id": pos, "active": true, "rates": rates, "currency": "EUR", "price_mode": "inclusive"}
	admin.PostJSON(base+"/combinations", form).AssertRedirect(fmt.Sprintf("%s/matrix?code=%d", base, code))
	combo := catalogID(t, admin, "print_combinations", "code_id", code)
	path := fmt.Sprintf("%s/combinations/%d", base, combo)
	form["rates"] = []map[string]any{{"tier_id": 999999, "unit": "0,55"}}
	admin.PutJSON(path, form).AssertUnprocessable()
	admin.AssertDatabaseHas("print_prices", db.Values{"combination_id": combo, "unit_cents": 73, "setup_cents": 401})
	form["rates"] = []map[string]any{{"tier_id": tier, "unit": "1.001"}}
	admin.PutJSON(path, form).AssertUnprocessable()
	form["rates"] = rates
	form["guaranteed_quantity"], form["guaranteed"] = 5, "15"
	admin.PutJSON(path, form).AssertRedirect(fmt.Sprintf("%s/matrix?code=%d", base, code))
	admin.PutJSON(path, form).AssertUnprocessable()
	admin.AssertDatabaseHas("print_combinations", db.Values{"id": combo, "guaranteed_quantity": 5, "guaranteed_cents": 1500})
	const taxes = "/admin/catalog/taxes"
	admin.PutJSON(taxes+"/settings", withFiscalRevision(t, admin, map[string]any{"country": "IT", "price_mode": "exclusive"})).AssertUnprocessable().AssertInvalid("price_mode")
	admin.PutJSON(taxes+"/settings", withFiscalRevision(t, admin, map[string]any{"country": "IT", "price_mode": "inclusive", "currency": "USD"})).AssertUnprocessable().AssertInvalid("currency")
	admin.Get(taxes).AssertProp("currencyLocked", true).AssertProp("priceModeLocked", true)
	user := client.Create(factories.User)
	client.ActingAs(&user).PutJSON(path, form).AssertForbidden()
}

func createPrintProduct(t *testing.T, shop, admin *laraveltest.Client, stock int) int64 {
	t.Helper()
	const public = "/products/maglia-stampa/customizations"
	item := catalogProductData("maglia-stampa", "MAGLIA")
	item["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	item["status"], item["name"] = "published", "Maglia da personalizzare"
	item["english"] = map[string]any{"name": "Custom T-shirt"}
	admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	id := catalogID(t, admin, "catalog_products", "slug", "maglia-stampa")
	path := fmt.Sprintf("%s/%d/customizations", productsPath, id)
	admin.Get(path).AssertNotFound()
	shop.Get(public+"?quantity=5").AssertOK().AssertJSONPath("offers", []any{})
	admin.WithoutRedirects().PostJSON("/admin/catalog/options", map[string]any{"name": "Taglia", "values": []string{"L", "M"}}).AssertStatus(302)
	admin.WithoutRedirects().PostJSON("/admin/catalog/options", map[string]any{"name": "Colore", "values": []string{"Blu", "Nero"}}).AssertStatus(302)
	color := catalogID(t, admin, "catalog_options", "name", "Colore")
	blue := catalogID(t, admin, "catalog_option_values", "name", "Blu")
	black := catalogID(t, admin, "catalog_option_values", "name", "Nero")
	axis := catalogID(t, admin, "catalog_options", "name", "Taglia")
	size := catalogID(t, admin, "catalog_option_values", "name", "L")
	ctx := admin.Context()
	if err := db.Table("catalog_product_options").Insert(ctx, db.Values{"product_id": id, "option_id": axis, "position": 1}, db.Values{"product_id": id, "option_id": color, "position": 2}); err != nil {
		t.Fatal(err)
	}
	admin.WithoutRedirects().PostJSON(fmt.Sprintf("%s/%d/variants", productsPath, id), map[string]any{"sku": "MAGLIA-L", "price": "10", "stock": stock, "active": true, "value_ids": []int64{size, blue}}).AssertStatus(302)
	secondSize := catalogID(t, admin, "catalog_option_values", "name", "M")
	admin.WithoutRedirects().PostJSON(fmt.Sprintf("%s/%d/variants", productsPath, id), map[string]any{"sku": "MAGLIA-M", "price": "12", "stock": stock, "active": true, "value_ids": []int64{secondSize, black}}).AssertStatus(302)
	if _, err := db.Table("catalog_products").WhereEq("id", id).Update(ctx, db.Values{"status": "published"}); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestConfiguratorShowsVariantStockOnlyWhenManaged(t *testing.T) {
	shop, admin := configuredClients(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	id := createPrintProduct(t, shop, admin, 21)
	large := catalogID(t, admin, "catalog_variants", "sku", "MAGLIA-L")
	medium := catalogID(t, admin, "catalog_variants", "sku", "MAGLIA-M")
	if _, err := db.Table("catalog_variants").WhereEq("id", medium).Update(admin.Context(), db.Values{"stock": 0}); err != nil {
		t.Fatal(err)
	}
	const path = "/products/maglia-stampa"
	shop.Get(path).AssertProp("configurator.stock_by_variant", map[string]int{fmt.Sprint(large): 21, fmt.Sprint(medium): 0})
	if _, err := db.Table("catalog_products").WhereEq("id", id).Update(admin.Context(), db.Values{"minimum_quantity": 5, "packs": 3}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("catalog_variants").WhereEq("id", medium).Update(admin.Context(), db.Values{"stock": 5}); err != nil {
		t.Fatal(err)
	}
	shop.Get(path).AssertProp("firstQuantity", 6).AssertProp("variants.1.available", false).
		AssertProp("configurator.stock_by_variant", map[string]int{fmt.Sprint(large): 21, fmt.Sprint(medium): 5})
	shop.PostJSON("/cart/items", map[string]any{"product_id": id, "variant_id": large, "quantity": 6}).AssertRedirect("/cart?country=IT")
	shop.PostJSON("/cart/items", map[string]any{"product_id": id, "variant_id": large, "quantity": 3}).AssertUnprocessable().AssertInvalid("quantity")
	shop.Get(path).AssertProp("configurator.in_cart_by_variant", map[string]int{fmt.Sprint(large): 6}).
		AssertProp("quantityLimits", map[string]int{fmt.Sprint(large): 15, fmt.Sprint(medium): 0})
	if _, err := db.Table("catalog_products").WhereEq("id", id).Update(admin.Context(), db.Values{"manage_stock": false}); err != nil {
		t.Fatal(err)
	}
	shop.Get("/cart?country=IT").AssertPropMissing("quote.lines.0.maximum_quantity")
	shop.Get(path).AssertProp("variants.1.available", true).AssertProp("configurator.sample_sku", "MAGLIA-L").
		AssertPropMissing("configurator.stock_by_variant").AssertPropMissing("configurator.in_cart_by_variant")
}

func TestPrintOffersFollowProductCodeTiersAndExclusions(t *testing.T) {
	shop, admin := configuredClients(t)
	operator := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&operator)
	const public = "/products/maglia-stampa/customizations"
	id := createPrintProduct(t, shop, admin, 21)
	path := fmt.Sprintf("%s/%d/customizations", productsPath, id)
	ctx := admin.Context()
	code := catalogID(t, admin, "print_codes", "code", "A1")
	screen := catalogID(t, admin, "print_types", "name", "Serigrafia 1 colore")
	front := catalogID(t, admin, "print_positions", "name", "Fronte")
	combo, err := db.Table("print_combinations").WhereEq("code_id", code).WhereEq("type_id", screen).WhereEq("position_id", front).Value[int64](ctx, "id")
	if err != nil {
		t.Fatal(err)
	}
	// Isolate one combination to exercise the exact public response and fallback behavior.
	if _, err = db.Table("print_combinations").WhereEq("code_id", code).Where("id", "<>", combo).Update(ctx, db.Values{"active": false}); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Table("print_combinations").WhereEq("id", combo).Update(ctx, db.Values{"guaranteed_quantity": 5, "guaranteed_cents": 700}); err != nil {
		t.Fatal(err)
	}
	first := catalogID(t, admin, "print_tiers", "minimum", 1)
	if _, err = db.Table("print_prices").WhereEq("combination_id", combo).WhereEq("tier_id", first).Update(ctx, db.Values{"setup_cents": 105}); err != nil {
		t.Fatal(err)
	}
	form := map[string]any{"code_id": code, "minimum": 3, "revision": admin.Get(path).AssertProp("assignment.minimum", 1).Prop[int64]("revision")}
	admin.PutJSON(path, form).AssertRedirect(path)
	admin.PutJSON(path, form).AssertUnprocessable()
	const quotePath = "/products/maglia-stampa/quote"
	large := catalogID(t, admin, "catalog_variants", "sku", "MAGLIA-L")
	medium := catalogID(t, admin, "catalog_variants", "sku", "MAGLIA-M")
	shop.Get("/products/maglia-stampa").AssertProp("configurator.minimum", 3).AssertProp("configurator.examples.0.quantity", 10).
		AssertProp("configurator.examples.0.neutral", 1000).AssertProp("configurator.examples.0.printed", 1230).
		AssertProp("configurator.examples.1.quantity", 20).AssertPropMissing("configurator.examples.2")
	lines := []map[string]any{{"variant_id": large, "quantity": 6}, {"variant_id": medium, "quantity": 4}}
	shop.PostJSON(quotePath, map[string]any{"lines": lines}).AssertOK().AssertJSONPath("quantity", 10).
		AssertJSONPath("goods_gross", "10800").AssertJSONPath("options.0.gross", "2300").AssertJSONPath("options.0.a3_gross", "2530")
	shop.AssertDatabaseCount("shop_cart_items", 0)
	setSale := func(enabled bool) {
		t.Helper()
		if _, err := db.Table("catalog_products").WhereEq("id", id).Update(ctx, db.Values{"promotion_enabled": enabled, "promotion_mode": "percent", "promotion_value": 2000}); err != nil {
			t.Fatal(err)
		}
	}
	setSale(true)
	shop.PostJSON(quotePath, map[string]any{"lines": lines}).AssertOK().AssertJSONPath("goods_gross", "8640").AssertJSONPath("options.0.gross", "2300").AssertJSONPath("options.0.a3_gross", "2530")
	shop.Get("/products/maglia-stampa").AssertProp("configurator.examples.0.neutral", 800).AssertProp("configurator.examples.0.printed", 1030)
	setSale(false)
	checkConfiguredPurchase(t, shop, admin, id, combo, large, medium, operator.ID)
	for _, invalid := range [][]map[string]any{nil, {lines[0], lines[0]}, {{"variant_id": large, "quantity": 101}}, {{"variant_id": 999999, "quantity": 2}}, {{"variant_id": medium, "quantity": 0}}} {
		shop.PostJSON(quotePath, map[string]any{"lines": invalid}).AssertUnprocessable().AssertInvalid("lines")
	}
	shop.Get(public + "?quantity=0").AssertBadRequest()
	shop.Get(public+"?quantity=2").AssertJSONPath("minimum_quantity", 3).AssertJSONPath("offers", []any{})
	shop.Get(public+"?quantity=3").AssertJSONPath("offers.0.guaranteed_applied", false).AssertJSONPath("offers.0.total_cents", 855).AssertJSONPath("offers.0.a3_total_cents", 941)
	for _, minimum := range []struct {
		cents   int
		applied bool
		total   int
	}{{750, false, 855}, {900, true, 1005}, {700, false, 855}} {
		if _, err := db.Table("print_combinations").WhereEq("id", combo).Update(ctx, db.Values{"guaranteed_cents": minimum.cents}); err != nil {
			t.Fatal(err)
		}
		shop.Get(public+"?quantity=3").AssertJSONPath("offers.0.guaranteed_applied", minimum.applied).AssertJSONPath("offers.0.total_cents", minimum.total)
	}
	shop.Get(public+"?quantity=5").AssertJSONPath("offers.0.guaranteed_applied", false).AssertJSONPath("offers.0.total_cents", 1355)
	shop.Get(public+"?quantity=9").AssertJSONPath("offers.0.tier_minimum", 1)
	shop.Get(public+"?quantity=10").AssertJSONPath("offers.0.tier_minimum", 10).AssertJSONPath("offers.0.total_cents", 2300)
	shop.Get(public+"?quantity=9000").AssertJSONPath("offers.0.tier_minimum", 1000)
	form["revision"] = admin.Get(path).Prop[int64]("revision")
	otherCode := catalogID(t, admin, "print_codes", "code", "A2")
	other, err := db.Table("print_combinations").WhereEq("code_id", otherCode).Value[int64](ctx, "id")
	if err != nil {
		t.Fatal(err)
	}
	form["excluded"] = []int64{other}
	admin.PutJSON(path, form).AssertUnprocessable()
	shop.Get(public+"?quantity=3").AssertJSONPath("offers.0.combination_id", combo)
	form["excluded"] = []int64{combo}
	admin.PutJSON(path, form).AssertRedirect(path)
	shop.Get(public+"?quantity=3").AssertJSONPath("offers", []any{})
	form["excluded"] = []int64{}
	form["revision"] = admin.Get(path).Prop[int64]("revision")
	admin.PutJSON(path, form).AssertRedirect(path)
	last := catalogID(t, admin, "print_tiers", "minimum", 1000)
	if _, err = db.Table("print_prices").WhereEq("combination_id", combo).WhereEq("tier_id", last).Delete(ctx); err != nil {
		t.Fatal(err)
	}
	shop.Get(public+"?quantity=10").AssertJSONPath("offers", []any{})
	if _, err = db.Table("print_tiers").WhereEq("id", last).Update(ctx, db.Values{"active": false}); err != nil {
		t.Fatal(err)
	}
	shop.Get(public+"?quantity=10").AssertJSONPath("offers.0.tier_minimum", 10)
	if _, err = db.Table("print_positions").WhereEq("id", front).Update(ctx, db.Values{"active": false}); err != nil {
		t.Fatal(err)
	}
	shop.Get(public+"?quantity=10").AssertJSONPath("offers", []any{})
	form["code_id"] = 0
	form["revision"] = admin.Get(path).Prop[int64]("revision")
	admin.PutJSON(path, form).AssertRedirect(path)
	admin.AssertDatabaseMissing("product_print_codes", db.Values{"product_id": id})
	if _, err = db.Table("catalog_variants").WhereEq("product_id", id).Update(ctx, db.Values{"stock": 0}); err != nil {
		t.Fatal(err)
	}
	shop.Get("/products/maglia-stampa").AssertProp("configurator", nil)
	if _, err = db.Table("catalog_products").WhereEq("id", id).Update(ctx, db.Values{"status": "draft"}); err != nil {
		t.Fatal(err)
	}
	shop.Get(public + "?quantity=10").AssertNotFound()
}

func checkConfiguredPurchase(t *testing.T, shop, admin *laraveltest.Client, product, combo, large, medium, adminID int64) {
	t.Helper()
	const endpoint = "/cart/configurations"
	const basket = "/cart?country=IT"
	prints := []map[string]any{{"combination_id": combo, "format": "A3"}}
	lines := []map[string]any{{"variant_id": large, "quantity": 6}, {"variant_id": medium, "quantity": 4}}
	input := map[string]any{"product_id": product, "country": "IT", "currency": "EUR", "request_key": "0123456789abcdef0123456789abcdef", "lines": lines, "prints": prints, "total_gross": "1"}
	shop.PostJSON(endpoint, input).AssertUnprocessable().AssertInvalid("configuration")
	shop.AssertDatabaseCount("shop_cart_items", 0)
	input["lines"] = make([]map[string]any, cart.ItemLimit+1)
	oversized, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	shop.WithHeader("Accept", "application/json").Upload(endpoint, url.Values{"configuration": {string(oversized)}, "positions": {"[1]"}}, webtest.FakeFile("files[0]", "invalid.txt", 1)).AssertUnprocessable().AssertJSONPath("errors.configuration.0", "Controlla le varianti del preventivo.").AssertJSONMissingPath("errors.artwork")
	input["lines"] = lines
	input["total_gross"] = "13330"
	input["prints"] = append(prints, prints[0])
	shop.PostJSON(endpoint, input).AssertUnprocessable().AssertInvalid("configuration")
	input["prints"] = prints
	admin.PutJSON("/admin/settings/artwork", map[string]any{"artwork_required": true}).AssertRedirect("/admin/settings?section=storefront")
	shop.PostJSON(endpoint, input).AssertUnprocessable().AssertInvalid("artwork")
	input["revision"] = quoteRevision(t, shop, lines)
	payload, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	fields := url.Values{"configuration": {string(payload)}, "positions": {fmt.Sprintf("[%d]", combo)}}
	bad := url.Values{"configuration": {strings.Replace(string(payload), `"13330"`, `"1"`, 1)}, "positions": fields["positions"]}
	shop.WithHeader("Accept", "application/json").Upload(endpoint, bad, webtest.FakeImage("files[0]", "logo.png", 2, 2)).AssertUnprocessable().AssertInvalid("configuration")
	shop.AssertDatabaseCount("print_artworks", 0).AssertDatabaseCount("shop_cart_items", 0)
	checkArtworkMerge(t, shop, fields)
	for range 2 {
		shop.Upload(endpoint, fields, webtest.FakeImage("files[0]", "logo.png", 2, 2)).AssertRedirect(basket)
	}
	shop.AssertDatabaseCount("print_artworks", 1)
	for _, enabled := range []bool{true, false} {
		if _, err := db.Table("catalog_products").WhereEq("id", product).Update(admin.Context(), db.Values{"promotion_enabled": enabled}); err != nil {
			t.Fatal(err)
		}
		if enabled {
			shop.Get(basket).AssertProp("quote.totals.gross", "11170").AssertProp("quote.lines.0.prints.0.gross", "1518").AssertProp("quote.lines.1.prints.0.gross", "1012")
		}
	}
	shop.Get(basket).AssertProp("cartLineCount", 1).AssertProp("revision", 1).AssertProp("quote.totals.gross", "13330").
		AssertProp("quote.totals.net", "10926").AssertProp("quote.totals.tax", "2404").AssertProp("quote.lines.0.prints.0.gross", "1518").AssertProp("quote.lines.1.prints.0.format", "A3").
		AssertProp("quote.lines.0.product_code", "MAGLIA").AssertProp("quote.lines.1.variant_values.0.name", "M")
	services.From(shop.Context()).Configurator = customization.New("disabled")
	shop.Get(basket).AssertProp("quote.lines.0.configuration_locked", true).AssertProp("quote.lines.1.configuration_locked", true).AssertProp("quote.totals.gross", "0")
	shop.AssertDatabaseCount("print_artworks", 1)
	useRulesSocket(t, shop)
	first := shop.Get(basket).AssertProp("quote.totals.gross", "13330").Prop[int64]("quote.lines.0.id")
	assignment := db.Table("product_print_codes").WhereEq("product_id", product)
	if _, err := assignment.Update(shop.Context(), db.Values{"minimum": 11}); err != nil {
		t.Fatal(err)
	}
	shop.Get(basket).AssertProp("quote.lines.0.personalized", true).
		AssertPropMissing("quote.lines.0.prints").AssertProp("quote.totals.gross", "0").
		AssertProp("quote.lines.0.issue", "Stampa non disponibile per questa configurazione. Controlla quantità e lavorazioni.")
	if _, err := assignment.Update(shop.Context(), db.Values{"minimum": 3}); err != nil {
		t.Fatal(err)
	}
	shop.Get(basket).AssertProp("quote.lines.0.prints.0.filename", "logo.png")
	removeGroup := fmt.Sprintf("/cart/items/%d?configuration=true", first)
	shop.DeleteJSON(removeGroup, map[string]any{"revision": 0}).AssertUnprocessable().AssertInvalid("revision")
	shop.DeleteJSON(removeGroup, map[string]any{"revision": 1}).AssertRedirect(basket)
	shop.AssertDatabaseCount("shop_cart_items", 0).AssertDatabaseCount("print_artworks", 0)
	shop.Upload(endpoint, fields, webtest.FakeImage("files[0]", "logo.png", 2, 2)).AssertRedirect(basket)
	const quotePath = "/products/maglia-stampa/quote"
	shop.PostJSON(quotePath, map[string]any{"lines": []map[string]any{{"variant_id": large, "quantity": 16}}}).AssertUnprocessable().AssertJSONPath("errors.lines.0", "MAGLIA-L · Puoi aggiungere ancora 14 pezzi.")
	shop.PostJSON(quotePath, map[string]any{"lines": []map[string]any{{"variant_id": large, "quantity": 14}}}).AssertOK()
	shop.PostJSON("/cart/items", map[string]any{"product_id": product, "variant_id": large, "quantity": 16}).AssertUnprocessable().AssertInvalid("quantity")
	input["request_key"] = "fedcba9876543210fedcba9876543210"
	input["prints"] = []any{}
	input["lines"] = []map[string]any{{"variant_id": large, "quantity": 2}}
	input["total_gross"] = "2000"
	input["revision"] = quoteRevision(t, shop, input["lines"])
	shop.PostJSON(endpoint, input).AssertRedirect(basket)
	shop.Get(basket).AssertProp("cartLineCount", 2).AssertProp("quote.totals.gross", "15330").AssertProp("quote.lines.2.quantity", 2).
		AssertProp("quote.lines.0.maximum_quantity", 18).AssertProp("quote.lines.2.maximum_quantity", 14)
	enablePrintCheckout(t, admin)
	admin.PostJSON("/admin/catalog/coupons", map[string]any{"code": "STAMPA10", "kind": "percent", "value": "10", "active": true}).AssertRedirect("/admin/catalog/coupons")
	shop.PutJSON("/cart/coupon", map[string]any{"code": "STAMPA10", "revision": 4}).AssertRedirect(basket)
	variant := db.Table("catalog_variants").WhereEq("id", medium)
	if _, err := variant.Update(shop.Context(), db.Values{"active": false}); err != nil {
		t.Fatal(err)
	}
	shop.Get(basket).AssertProp("quote.lines.1.issue", "Questo articolo non è più disponibile.").
		AssertProp("quote.totals.gross", "1800").AssertProp("quote.coupon.discount", "200").AssertProp("quote.lines.0.discount", "0")
	shop.Get("/cart?country=IT&view=minicart").AssertJSONPath("quote.totals.gross", "1800").AssertJSONPath("canCheckout", false)
	if _, err := variant.Update(shop.Context(), db.Values{"active": true}); err != nil {
		t.Fatal(err)
	}
	shop.Get(basket).AssertProp("quote.totals.gross", "14050")
	shop.PostJSON("/cart/items", map[string]any{"product_id": product, "variant_id": medium, "quantity": 2}).AssertRedirect(basket)
	shop.Get(basket).AssertProp("cartLineCount", 3).AssertPropMissing("quote.lines.3.configuration_id").AssertProp("quote.lines.3.variant_values.0.name", "M").AssertProp("quote.lines.3.variant_values.1.name", "Nero")
	token := shop.Get(printCheckoutURL(t, shop, admin)).AssertProp("quote.totals.gross", "16210").
		AssertProp("quote.totals.net", "13286").AssertProp("quote.totals.tax", "2924").Prop[string]("reviewToken")
	if _, err := db.Table("catalog_options").WhereEq("name", "Colore").Update(shop.Context(), db.Values{"name_en": "Colour"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("catalog_option_values").WhereEq("name", "Nero").Update(shop.Context(), db.Values{"name_en": "Black"}); err != nil {
		t.Fatal(err)
	}
	admin.Get("/admin/modules").AssertProp("inventory.configuratorImpact.carts", 1).AssertProp("inventory.configuratorImpact.groups", 2)
	interruptPrintCheckout(t, shop, token)
	shop.WithoutRedirects().PostJSON("/checkout/guest-orders", map[string]any{"review_token": token, "confirm": true}).AssertStatus(302)
	order := catalogID(t, shop, "shop_orders", "gross_cents", 16210)
	shop.AssertDatabaseHas("order_mockups", db.Values{"order_id": order, "state": "to_prepare"})
	services.From(admin.Context()).Configurator = customization.Configurator{}
	services.From(shop.Context()).Configurator = customization.Configurator{}
	fileID := catalogID(t, admin, "print_artworks", "order_id", order)
	download := fmt.Sprintf("/admin/orders/%d/artwork/%d", order, fileID)
	admin.Get(download).AssertOK().AssertHeader("Content-Type", "application/octet-stream").AssertHeader("Cache-Control", "no-store")
	admin.Get(fmt.Sprintf("/admin/orders/%d/artwork/%d", order+1, fileID)).AssertNotFound()
	admin.PostJSON("/admin/settings/roles", map[string]any{"name": "Monitoraggio", "permissions": []string{"operations.read"}}).AssertRedirect("/admin/settings/roles")
	role := catalogID(t, admin, "admin_roles", "name", "Monitoraggio")
	operator := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &role
	}))
	reader := admin.NewBrowser().ActingAs(&operator)
	reader.Get(download).AssertForbidden()
	reader.Get("/admin/modules").AssertPropMissing("inventory.configuratorImpact")

	admin.Get(fmt.Sprintf("/admin/orders/%d", order)).
		AssertProp("order.snapshot.lines.3.variant_values.0.name", "M").
		AssertProp("order.snapshot.lines.3.variant_values.1.name", "Nero").
		AssertProp("order.snapshot.lines.3.variant_values.1.axis_en", "Colour").
		AssertProp("order.snapshot.lines.3.variant_values.1.name_en", "Black").
		AssertProp("order.snapshot.lines.0.variant_values.0.axis", "Taglia").
		AssertProp("order.snapshot.lines.1.variant_values.0.name", "M").
		AssertProp("order.snapshot.lines.0.variant_values.1.name", "Blu").
		AssertProp("order.snapshot.lines.0.prints.0.filename", "logo.png").
		AssertProp("artworks.0.lines.0.quantity", 6).
		AssertProp("artworks.0.lines.1.variant", "Taglia M · Colore Nero").
		AssertProp("artworks.0.id", fileID).
		AssertProp("artworks.0.lines.0.code", "MAGLIA-L").
		AssertProp("artworks.0.lines.1.code", "MAGLIA-M").
		AssertPropMissing("artworks.0.lines.2")

	shop.Get(fmt.Sprintf("/checkout/receipt/%d", order)).AssertProp("order.snapshot.lines.0.prints.0.technique", "Serigrafia 1 colore").AssertProp("order.snapshot.lines.1.prints.0.format", "A3")
	shop.AssertDatabaseHas("shop_order_stock_movements", db.Values{"order_id": order, "variant_id": large, "quantity": 8, "kind": "debit"}).AssertDatabaseCount("shop_cart_items", 0)
	checkRetainedPrintPrice(t, admin, adminID, order, combo)
	useRulesSocket(t, shop)
	shop.WithHeader("Accept", "application/json").Upload(endpoint, fields, webtest.FakeImage("files[0]", "logo.png", 2, 2)).AssertUnprocessable().AssertInvalid("configuration")
	shop.AssertDatabaseCount("shop_cart_items", 0).AssertDatabaseCount("print_artworks", 1)
	shop.PostJSON("/cart/items", map[string]any{"product_id": product, "variant_id": large, "quantity": 2}).AssertRedirect(basket)
	cartID, err := cart.Items.Value[int64](shop.Context(), "cart_id")
	if err != nil {
		t.Fatal(err)
	}
	rows := make([]db.Values, 0, cart.ItemLimit-2)
	for i := 0; i < cart.ItemLimit-2; i++ {
		rows = append(rows, db.Values{"cart_id": cartID, "product_id": product, "variant_id": medium, "quantity": 2, "configuration_id": fmt.Sprintf("batch-%d", i), "name": "Maglia", "code": "MAGLIA-M"})
	}
	if err := cart.Items.Insert(shop.Context(), rows...); err != nil {
		t.Fatal(err)
	}
	shop.PostJSON(quotePath, map[string]any{"lines": lines}).AssertUnprocessable().AssertJSONPath("errors.lines.0", "Numero massimo di varianti ancora aggiungibili al carrello: 1.")
	shop.PostJSON(quotePath, map[string]any{"lines": []map[string]any{{"variant_id": large, "quantity": 2}}}).AssertOK()
}

func checkRetainedPrintPrice(t *testing.T, admin *laraveltest.Client, adminID, orderID, combo int64) {
	t.Helper()
	ctx := admin.Context()
	draftID, err := checkout.OpenAdminDraft(ctx, adminID, orderID)
	if err != nil {
		t.Fatal(err)
	}
	draft, err := checkout.AdminDrafts.Find[checkout.AdminDraft](ctx, draftID)
	if err != nil {
		t.Fatal(err)
	}
	draft.Details.V.Customer.Shipping["shipping_street"] = "Via Milano"
	tier := catalogID(t, admin, "print_tiers", "minimum", 10)
	rate := db.Table("print_prices").WhereEq("combination_id", combo).WhereEq("tier_id", tier)
	unit, err := rate.Value[int64](ctx, "unit_cents")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = rate.Update(ctx, db.Values{"unit_cents": unit + 100}); err != nil {
		t.Fatal(err)
	}
	combination := db.Table("print_combinations").WhereEq("id", combo)
	preview, err := checkout.PreviewAdminDraft(ctx, draft)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Totals.Gross != 16210 || preview.Totals.Net != 13286 || preview.Totals.Tax != 2924 || preview.Lines[0].Prints[0].Gross != 1518 {
		t.Fatalf("importi della bozza: %+v", preview.Totals)
	}
	draft.Details.V.Lines[0].Quantity += 2
	draft.Details.V.Lines[1].Quantity -= 2
	if _, err = checkout.PreviewAdminDraft(ctx, draft); err == nil {
		t.Fatal("redistribuzione tra SKU senza configuratore")
	}
	draft.Details.V.Lines[1].Quantity += 2
	if _, err = checkout.PreviewAdminDraft(ctx, draft); err == nil {
		t.Fatal("ricalcolo senza configuratore")
	}
	if _, err = combination.Update(ctx, db.Values{"active": false}); err != nil {
		t.Fatal(err)
	}
	useRulesSocket(t, admin)
	draft.Details.V.Lines[0].Quantity -= 2
	preview, err = checkout.PreviewAdminDraft(ctx, draft)
	if err != nil || preview.Totals.Gross != 16210 {
		t.Fatalf("importo storico con combinazione disattivata: %+v, %v", preview.Totals, err)
	}
	draft.Details.V.Lines[0].Quantity += 2
	if _, err = checkout.PreviewAdminDraft(ctx, draft); err == nil {
		t.Fatal("la quantità modificata richiede una tariffa disponibile")
	}
	if _, err = combination.Update(ctx, db.Values{"active": true}); err != nil {
		t.Fatal(err)
	}
	useRulesSocket(t, admin)
	preview, err = checkout.PreviewAdminDraft(ctx, draft)
	if err != nil || preview.Lines[0].Prints[0].Filename != "logo.png" {
		t.Fatalf("ricalcolo dopo riattivazione: %v", err)
	}
	digest, err := preview.Digest()
	if err != nil {
		t.Fatal(err)
	}
	if err = checkout.SaveAdminDraft(ctx, draft.ID, draft.Revision, adminID, draft.Details.V); err != nil {
		t.Fatal(err)
	}
	review := checkout.AdminReview{DraftID: draft.ID, Revision: draft.Revision + 1, AdminID: adminID, Digest: digest, ExpiresAt: date.Now(ctx).Add(time.Hour)}
	services.From(ctx).Configurator = customization.New("absent")
	if _, err = checkout.PublishAdminDraft(ctx, review, "Cambio quantità", false); err == nil {
		t.Fatal("revisione pubblicata senza ricalcolo")
	}
	admin.AssertDatabaseCount("shop_orders", 1).AssertDatabaseHas("shop_orders", db.Values{"id": orderID, "commercial_revision": 0})
	useRulesSocket(t, admin)
	if _, err = checkout.PublishAdminDraft(ctx, review, "Cambio quantità", false); err != nil {
		t.Fatal(err)
	}
	admin.Get(fmt.Sprintf("/admin/orders/%d", orderID)).AssertProp("order.snapshot.lines.0.prints.0.filename", "logo.png")
	useRulesSocket(t, admin)
	if _, err = rate.Update(ctx, db.Values{"unit_cents": unit}); err != nil {
		t.Fatal(err)
	}
}

func TestAdminOrderDistinguishesIdenticallyNamedArtworkAfterRevision(t *testing.T) {
	admin := tests.NewAdmin(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	ctx := admin.Context()
	lines := []map[string]string{
		{"configuration_id": "front-a", "name": "Maglia", "code": "MAGLIA-L"},
		{"configuration_id": "front-b", "name": "Maglia", "code": "MAGLIA-L"},
	}
	id, err := db.Table("shop_orders").InsertGetID(ctx, db.Values{
		"cart_id": 1, "cart_revision": 1, "created_at": date.Now(ctx), "gross_cents": 0,
		"snapshot": db.NewJSON(map[string]any{"currency": "EUR", "lines": lines}),
	})
	if err != nil {
		t.Fatal(err)
	}
	original, err := checkout.OrderLineIDs(ctx, id, 0)
	if err != nil || len(original) != 2 || original[0] == original[1] {
		t.Fatalf("expected two distinct original rows, got %v (%v)", original, err)
	}
	for _, line := range lines {
		err := db.Table("print_artworks").Insert(ctx, db.Values{
			"order_id": id, "configuration_id": line["configuration_id"], "combination_id": 1,
			"filename": "logo.pdf", "label": "Fronte A4", "content": []byte(line["configuration_id"]),
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err = db.Table("shop_orders").WhereEq("id", id).Update(ctx, db.Values{
		"commercial_revision": 1, "snapshot": db.NewJSON(map[string]any{"currency": "EUR", "lines": lines[1:]}),
	})
	if err != nil {
		t.Fatal(err)
	}
	page := admin.Get(fmt.Sprintf("/admin/orders/%d", id)).AssertOK()
	for i, lineID := range original {
		prefix := fmt.Sprintf("artworks.%d.", i)
		page.AssertProp(prefix+"filename", "logo.pdf").AssertProp(prefix+"lines.0.id", lineID).
			AssertProp(prefix+"lines.0.code", "MAGLIA-L").AssertPropMissing(prefix + "lines.1")
	}
}

func TestConfiguratorPrintRuns(t *testing.T) {

	for _, split := range []bool{false, true} {
		name := "one-run"
		if split {
			name = "two-runs"
		}
		t.Run(name, func(t *testing.T) {
			shop, admin := configuredClients(t)
			admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
			simple := catalogProductData("borsa", "BORSA")
			simple["status"], simple["price"], simple["stock"] = "published", "12,20", 100
			simple["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
			admin.WithoutRedirects().PostJSON(productsPath, simple).AssertStatus(302)
			shop.Get("/products/borsa").AssertProp("configurator", nil)
			id := createPrintProduct(t, shop, admin, 100)
			const product = "/products/maglia-stampa"
			const basket = "/cart?country=IT"
			path := fmt.Sprintf("%s/%d/customizations", productsPath, id)
			large := catalogID(t, admin, "catalog_variants", "sku", "MAGLIA-L")
			medium := catalogID(t, admin, "catalog_variants", "sku", "MAGLIA-M")
			lines := []map[string]any{{"variant_id": large, "quantity": 30}, {"variant_id": medium, "quantity": 20}}
			shop.Get(product).AssertProp("configurator.minimum", nil)
			shop.PostJSON(product+"/quote", map[string]any{"lines": lines}).AssertJSONPath("goods_gross", "54000").AssertJSONPath("options", []any{})
			front := catalogID(t, admin, "print_positions", "name", "Fronte")
			technique := catalogID(t, admin, "print_types", "name", "Serigrafia 1 colore")
			assign := func(code string) int64 {
				t.Helper()
				codeID := catalogID(t, admin, "print_codes", "code", code)
				combo, err := db.Table("print_combinations").WhereEq("code_id", codeID).WhereEq("position_id", front).WhereEq("type_id", technique).Value[int64](shop.Context(), "id")
				if err != nil {
					t.Fatal(err)
				}
				if _, err = db.Table("print_combinations").WhereEq("code_id", codeID).Where("id", "<>", combo).Update(shop.Context(), db.Values{"active": false}); err != nil {
					t.Fatal(err)
				}
				if _, err = db.Table("print_prices").WhereEq("combination_id", combo).Update(shop.Context(), db.Values{"setup_cents": 500}); err != nil {
					t.Fatal(err)
				}
				admin.PutJSON(path, map[string]any{"code_id": codeID, "minimum": 3, "revision": admin.Get(path).Prop[int64]("revision")}).AssertRedirect(path)
				return combo
			}
			assign("A2")
			shop.PostJSON(product+"/quote", map[string]any{"lines": lines}).AssertJSONPath("options.0.gross", "9000")
			combo := assign("A1")
			for _, prefix := range []string{"", "/en"} {
				shop.Get(prefix+product).AssertProp("configurator.minimum", 3)
				shop.PostJSON(prefix+product+"/quote", map[string]any{"lines": lines}).AssertJSONPath("goods_gross", "54000").AssertJSONPath("options.0.setup_gross", "500").AssertJSONPath("options.0.gross", "8000")
			}
			input := map[string]any{"product_id": id, "country": "IT", "currency": "EUR", "request_key": fmt.Sprintf("%032x", 1), "lines": lines, "prints": []map[string]any{{"combination_id": combo, "format": "A4"}}, "total_gross": "62000"}
			request := map[string]any{"lines": lines, "country": "IT", "document": map[string]any{"revision": quoteRevision(t, shop, lines), "prints": input["prints"], "currency": "EUR", "total_gross": "62000"}}
			checkDocument(t, "configured", shop.PostJSON(product+"/quote", request).AssertDownload("quote.pdf").Body)
			add := func() {
				t.Helper()
				input["revision"] = quoteRevision(t, shop, input["lines"])
				shop.PostJSON("/cart/configurations", input).AssertRedirect(basket)
			}
			if split {
				input["lines"], input["total_gross"] = lines[:1], "36200"
				add()
				input["request_key"], input["lines"], input["total_gross"] = fmt.Sprintf("%032x", 2), lines[1:], "28700"
			}
			add()
			cartPage := shop.Get(basket).AssertProp("quote.lines.0.quantity", 30).AssertProp("quote.lines.1.quantity", 20).AssertProp("quote.lines.0.prints.0.format", "A4")
			first := cartPage.Prop[string]("quote.lines.0.configuration_id")
			second := cartPage.Prop[string]("quote.lines.1.configuration_id")
			if first == "" || second == "" || (first == second) == split {
				t.Fatal("raggruppamento tirature errato")
			}
			if split {
				cartPage.AssertProp("quote.lines.0.prints.0.gross", "6200").AssertProp("quote.lines.1.prints.0.gross", "4700").AssertProp("quote.totals.gross", "64900").AssertProp("quote.totals.net", "53196").AssertProp("quote.totals.tax", "11704")
				return
			}
			cartPage.AssertProp("quote.lines.0.prints.0.gross", "4800").AssertProp("quote.lines.1.prints.0.gross", "3200").AssertProp("quote.totals.gross", "62000").AssertProp("quote.totals.net", "50819").AssertProp("quote.totals.tax", "11181")
			recordConfiguratorBaseline(t, shop, admin, input)
		})
	}
}

func enablePrintCheckout(t *testing.T, admin *laraveltest.Client) {
	t.Helper()
	const methods = "/admin/catalog/checkout-methods"
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT"}, "guest_enabled": true})).AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{"name": "Ritiro stampa", "countries": []string{"IT"}, "kind": "pickup", "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0"})).AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{"name": "Alla consegna", "kind": "cash_on_delivery", "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0"})).AssertRedirect(methods)
}

func printCheckoutURL(t *testing.T, shop, admin *laraveltest.Client) string {
	t.Helper()
	shop.PostJSON("/checkout/guest-details", map[string]any{"kind": "private", "contact": map[string]string{"email": "print@example.test", "first_name": "Ada", "last_name": "Rossi"}, "shipping": map[string]string{"recipient_first_name": "Ada", "recipient_last_name": "Rossi", "phone": "+390612345678", "shipping_country": "IT", "shipping_street": "Via Roma", "shipping_number": "12", "shipping_city": "Roma", "shipping_postal": "00100", "shipping_region": "RM"}}).AssertRedirect("/checkout")
	shipping := catalogID(t, admin, "shop_checkout_methods", "name", "Ritiro stampa")
	payment := catalogID(t, admin, "shop_checkout_methods", "name", "Alla consegna")
	return fmt.Sprintf("/checkout?country=IT&shipping=%d&payment=%d", shipping, payment)
}

func checkArtworkMerge(t *testing.T, shop *laraveltest.Client, fields url.Values) {
	t.Helper()
	customer := createVerifiedCustomer(t, shop, "printed-merge@example.test", models.PrivateCustomer)
	guest := withRulesVersion(shop.NewBrowser())
	guest.Upload("/cart/configurations", fields, webtest.FakeImage("files[0]", "merge.png", 2, 2)).AssertRedirect("/cart?country=IT")
	id := guest.Get("/cart").Prop[string]("quote.lines.0.configuration_id")
	svc := services.From(shop.Context())
	svc.Configurator = customization.New("disabled")
	signed := guest.ActingAs(&customer)
	page := signed.Get("/cart").AssertProp("mergePending", false).AssertProp("quote.lines.0.configuration_id", id).AssertProp("quote.lines.1.configuration_id", id).AssertProp("quote.lines.1.configuration_locked", true)
	target := catalogID(t, shop, "shop_carts", "customer_id", customer.ID)
	shop.AssertDatabaseHas("print_artworks", db.Values{"configuration_id": id, "cart_id": target, "filename": "merge.png"})
	useRulesSocket(t, shop)
	signed.Get("/cart").AssertProp("quote.totals.gross", "13330").AssertProp("quote.lines.0.prints.0.filename", "merge.png")
	svc.Configurator = customization.New("disabled")
	signed.DeleteJSON(fmt.Sprintf("/cart/items/%d?configuration=true", page.Prop[int64]("quote.lines.0.id")), map[string]any{"revision": page.Prop[int64]("revision")}).AssertRedirect("/cart?country=IT")
	shop.AssertDatabaseCount("print_artworks", 0).AssertDatabaseCount("shop_cart_items", 0)
	useRulesSocket(t, shop)
}

func TestConfiguredQuoteAppliesDestinationTaxToNetPrintAndGoods(t *testing.T) {
	shop, admin := configuredClients(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const taxes = "/admin/catalog/taxes"
	admin.PutJSON(taxes+"/settings", withFiscalRevision(t, admin, map[string]any{"country": "IT", "price_mode": "exclusive"})).AssertRedirect(taxes)
	admin.PostJSON(taxes+"/rates", withFiscalRevision(t, admin, map[string]any{"name": "IVA prova", "percentage": "7,25", "active": true})).AssertRedirect(taxes)
	class := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	rate := catalogID(t, admin, "catalog_tax_rates", "name", "IVA prova")
	admin.PostJSON(taxes+"/rules", withFiscalRevision(t, admin, map[string]any{"class_id": class, "rate_id": rate, "country": "DE"})).AssertRedirect(taxes)
	product := createPrintProduct(t, shop, admin, 100)
	code := catalogID(t, admin, "print_codes", "code", "A1")
	path := fmt.Sprintf("%s/%d/customizations", productsPath, product)
	admin.PutJSON(path, map[string]any{"code_id": code, "minimum": 3, "revision": admin.Get(path).Prop[int64]("revision")}).AssertRedirect(path)
	if _, err := db.Table("print_prices").WhereRaw("combination_id IN (SELECT id FROM print_combinations WHERE code_id=?)", code).Update(shop.Context(), db.Values{"setup_cents": 500, "unit_cents": 150}); err != nil {
		t.Fatal(err)
	}
	variant := catalogID(t, admin, "catalog_variants", "sku", "MAGLIA-L")
	lines := []map[string]any{{"variant_id": variant, "quantity": 10}}
	for _, tc := range []struct{ country, goods, printing, setup string }{
		{"IT", "12200", "2440", "610"}, {"DE", "10725", "2145", "536"},
	} {
		shop.PostJSON("/products/maglia-stampa/quote", map[string]any{"country": tc.country, "lines": lines}).AssertOK().
			AssertJSONPath("goods_net", "10000").AssertJSONPath("options.0.net", "2000").
			AssertJSONPath("goods_gross", tc.goods).AssertJSONPath("options.0.gross", tc.printing).AssertJSONPath("options.0.setup_gross", tc.setup)
	}
}

func TestPrintCodePositionTechniques(t *testing.T) {
	shop, admin := configuredClients(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	product := createPrintProduct(t, shop, admin, 10)
	const codes = "/admin/catalog/customizations/codes"
	const public = "/products/maglia-stampa/customizations?quantity=5"
	admin.Get(codes).AssertProp("positions.0.name", "Lato Cuore").AssertProp("types.0.name", "Serigrafia 1 colore").AssertProp("codeLinks.0.active", true)
	front := catalogID(t, admin, "print_positions", "name", "Fronte")
	back := catalogID(t, admin, "print_positions", "name", "Retro")
	screen := catalogID(t, admin, "print_types", "name", "Serigrafia 1 colore")
	embroidery := catalogID(t, admin, "print_types", "name", "Ricamo")
	link := map[string]any{"position_id": front, "type_id": screen, "active": true}
	other := map[string]any{"position_id": back, "type_id": embroidery, "active": true}
	form := map[string]any{"name": "Maglie", "code": "M1", "active": true, "changes": []any{link, other}}
	admin.WithoutRedirects().PostJSON(codes, form).AssertStatus(302)
	code := catalogID(t, admin, "print_codes", "code", "M1")
	path := fmt.Sprintf("%s/%d", codes, code)
	admin.AssertDatabaseHas("print_combinations", db.Values{"code_id": code, "position_id": back, "type_id": embroidery, "active": true})
	admin.AssertDatabaseMissing("print_combinations", db.Values{"code_id": code, "position_id": back, "type_id": screen})
	assignment := fmt.Sprintf("%s/%d/customizations", productsPath, product)
	admin.PutJSON(assignment, map[string]any{"code_id": code, "minimum": 1, "revision": admin.Get(assignment).Prop[int64]("revision")}).AssertRedirect(assignment)
	shop.Get(public).AssertJSONPath("offers", []any{})
	ctx := admin.Context()
	id, err := db.Table("print_combinations").WhereEq("code_id", code).WhereEq("position_id", front).Value[int64](ctx, "id")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "INSERT INTO print_prices (combination_id,tier_id,unit_cents) SELECT ?,id,125 FROM print_tiers", id); err != nil {
		t.Fatal(err)
	}
	shop.Get(public).AssertJSONPath("offers.0.combination_id", id).AssertJSONPath("offers.0.tier_unit_cents", 125)
	link["id"], link["active"], link["revision"] = id, false, 0
	form["changes"] = []any{link}
	admin.WithoutRedirects().PutJSON(path, form).AssertStatus(302)
	shop.Get(public).AssertJSONPath("offers", []any{})
	form["revision"], link["active"] = 1, true
	admin.PutJSON(path, form).AssertUnprocessable().AssertInvalid("changes")
	link["revision"] = 1
	admin.WithoutRedirects().PutJSON(path, form).AssertStatus(302)
	shop.Get(public).AssertJSONPath("offers.0.combination_id", id).AssertJSONPath("offers.0.tier_unit_cents", 125)
	form["revision"], form["name"] = 2, "Invalid"
	link["revision"], link["active"] = 2, false
	for _, changes := range [][]any{
		{map[string]any{"id": id, "position_id": front, "type_id": screen, "revision": 2}},
		{map[string]any{"id": id, "position_id": front, "type_id": screen, "active": false}},
		{link, link},
		{link, map[string]any{"position_id": front, "type_id": 999999, "active": true}},
		{link, map[string]any{"position_id": back, "type_id": embroidery, "active": true}},
	} {
		form["changes"] = changes
		admin.PutJSON(path, form).AssertUnprocessable().AssertInvalid("changes")
		admin.AssertDatabaseHas("print_combinations", db.Values{"id": id, "revision": 2, "active": true})
	}
	admin.AssertDatabaseHas("print_codes", db.Values{"id": code, "name": "Maglie", "revision": 2})
}

func TestProductPrintCodeColumn(t *testing.T) {
	shop, admin := configuredClients(t)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	id := createPrintProduct(t, shop, admin, 21)
	const columns = productsPath + "/columns"
	const listing = productsPath + "?model=MAGLIA"
	const field = "products.data.0.print_code"
	const name = "products.data.0.print_code_name"
	svc := services.From(admin.Context())
	active := svc.Configurator
	svc.Configurator = customization.New("disabled")
	admin.From(listing).PutJSON(columns, map[string]any{"hidden": []string{"brand"}}).AssertRedirect(listing)
	svc.Configurator = active
	admin.Get(listing).AssertProp("hiddenColumns", []string{"brand", "print_code"}).AssertPropMissing(field).AssertPropMissing(name)
	admin.From(listing).PutJSON(columns, map[string]any{"hidden": []string{"brand"}}).AssertRedirect(listing)
	admin.Get(listing).AssertProp("hiddenColumns", []string{"brand"}).AssertProp("products.data.0.id", id).AssertPropMissing(field).AssertPropMissing(name)

	path := fmt.Sprintf("%s/%d/customizations", productsPath, id)
	revision := admin.Get(path).Prop[int64]("revision")
	code := catalogID(t, admin, "print_codes", "code", "A1")
	byCode := fmt.Sprintf("%s&print_code_id=%d", listing, code)
	const withoutCode = listing + "&print_code_id=-1"
	admin.Get(withoutCode).AssertProp("products.data.0.id", id)
	admin.Get(byCode).AssertProp("products.total", 0)
	admin.PutJSON(path, map[string]any{"revision": revision, "minimum": 3, "code_id": code}).AssertRedirect(path)
	admin.Get(withoutCode).AssertProp("products.total", 0)
	admin.Get(byCode).AssertProp("filters.print_code_id", code).AssertProp("products.data.0.id", id)
	admin.Get(listing).AssertProp(field, "A1").AssertProp(name, "T-shirt").AssertProp("products.total", 1)
	other := admin.Create(factories.User.State(factories.Admin))
	admin.NewBrowser().ActingAs(&other).Get(listing).AssertProp("hiddenColumns", []string{"print_code"}).AssertPropMissing(field).AssertPropMissing(name)

	svc.Configurator = customization.New("disabled")
	admin.Get(withoutCode).AssertPropMissing("references.printCodes").AssertProp("filters.print_code_id", 0).AssertProp("products.total", 1).
		AssertProp("hiddenColumns", []string{"brand"}).AssertPropMissing(field).AssertPropMissing(name)
	admin.PutJSON(columns, map[string]any{"hidden": []string{"print_code"}}).AssertUnprocessable()
	admin.From(listing).PutJSON(columns, map[string]any{"hidden": []string{}}).AssertRedirect(listing)
	svc.Configurator = active
	admin.Get(listing).AssertProp("hiddenColumns", []string{}).AssertProp(field, "A1")
	admin.From(listing).PutJSON(columns, map[string]any{"hidden": []string{"print_code"}}).AssertRedirect(listing)
	admin.Get(byCode).AssertProp("references.printCodes.0.name", "A1 · T-shirt").AssertProp("products.data.0.id", id).
		AssertProp("hiddenColumns", []string{"print_code"}).AssertPropMissing(field).AssertPropMissing(name)
}

func TestPrintAssignmentInProductEditor(t *testing.T) {
	shop, admin := configuredClients(t)
	operator := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&operator)
	id := createPrintProduct(t, shop, admin, 21)
	path := fmt.Sprintf("%s/%d", productsPath, id)
	const public = "/products/maglia-stampa/customizations?quantity=6"
	code := catalogID(t, admin, "print_codes", "code", "A1")
	combo := catalogID(t, admin, "print_combinations", "code_id", code)
	if _, err := db.Table("print_combinations").WhereEq("code_id", code).Where("id", "<>", combo).Update(admin.Context(), db.Values{"active": false}); err != nil {
		t.Fatal(err)
	}
	editor := admin.Get(path).AssertProp("printCatalog.assignment.code_id", 0)
	item := catalogProductData("maglia-stampa", "MAGLIA")
	item["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	item["status"] = "published"
	item["revision"] = editor.Prop[int64]("product.revision")
	assignment := map[string]any{"code_id": code, "minimum": 3, "excluded": []int64{combo}}
	item["printing"] = assignment
	admin.WithoutRedirects().PutJSON(path, item).AssertStatus(302)
	editor = admin.Get(path).AssertProp("printCatalog.assignment.code_id", code).AssertProp("printCatalog.assignment.minimum", 3).AssertProp("printCatalog.assignment.excluded.0", combo)
	shop.Get(public).AssertJSONPath("offers", []any{})
	item["revision"] = editor.Prop[int64]("product.revision")
	item["model"] = "NEW-MODEL"
	assignment["excluded"] = []int64{999999}
	admin.PutJSON(path, item).AssertUnprocessable()
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": id, "model": "MAGLIA"})
	admin.AssertDatabaseHas("product_print_exclusions", db.Values{"product_id": id, "combination_id": combo})
	assignment["excluded"] = []int64{}
	admin.WithoutRedirects().PutJSON(path, item).AssertStatus(302)
	shop.Get(public).AssertJSONPath("offers.0.combination_id", combo)
	item["revision"] = admin.Get(path).Prop[int64]("product.revision")
	item["printing"] = map[string]any{"code_id": 0}
	admin.WithoutRedirects().PutJSON(path, item).AssertStatus(302)
	admin.AssertDatabaseMissing("product_print_codes", db.Values{"product_id": id})
}

func TestPrintAssignmentOnProductCreation(t *testing.T) {
	_, admin := configuredClients(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	code := catalogID(t, admin, "print_codes", "code", "A1")
	editor := admin.Get(productsPath+"/new").AssertProp("printCatalog.codes.0.code", "A1").AssertProp("printCatalog.choices.0.code_id", code).AssertProp("printCatalog.choices.0.missing_prices", false)
	combo := editor.Prop[int64]("printCatalog.choices.0.id")
	tier := catalogID(t, admin, "print_tiers", "minimum", 1)
	if _, err := db.Table("print_prices").WhereEq("combination_id", combo).WhereEq("tier_id", tier).Delete(admin.Context()); err != nil {
		t.Fatal(err)
	}
	admin.Get(productsPath+"/new").AssertProp("printCatalog.choices.0.missing_prices", true)
	item := catalogProductData("felpa-stampa", "FELPA")
	item["printing"] = map[string]any{"code_id": code, "minimum": 1, "excluded": []int64{combo}}
	admin.PostJSON(productsPath, item).AssertUnprocessable()
	admin.WithoutRedirects().PostJSON("/admin/catalog/options", map[string]any{"name": "Taglia", "values": []string{"L", "M"}}).AssertStatus(302)
	item["option_ids"] = []int64{catalogID(t, admin, "catalog_options", "name", "Taglia")}
	admin.WithHeader("X-Configurator-Version", "obsolete").PostJSON(productsPath, item).AssertUnprocessable()
	admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	id := catalogID(t, admin, "catalog_products", "slug", "felpa-stampa")
	path := fmt.Sprintf("%s/%d", productsPath, id)
	item["revision"] = admin.Get(path).Prop[int64]("product.revision")
	delete(item, "printing")
	admin.WithoutRedirects().PutJSON(path, item).AssertStatus(302)
	admin.AssertDatabaseHas("product_print_exclusions", db.Values{"product_id": id, "combination_id": combo})
}

func TestPrintExclusionsAreScopedToProductAndCode(t *testing.T) {
	_, admin := configuredClients(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	admin.WithoutRedirects().PostJSON("/admin/catalog/options", map[string]any{"name": "Taglia", "values": []string{"L", "M"}}).AssertStatus(302)
	axis := catalogID(t, admin, "catalog_options", "name", "Taglia")
	code := catalogID(t, admin, "print_codes", "code", "A1")
	other := catalogID(t, admin, "print_codes", "code", "A2")
	combo := catalogID(t, admin, "print_combinations", "code_id", code)
	first := catalogProductData("felpa-uno", "FELPA1")
	second := catalogProductData("felpa-due", "FELPA2")
	for _, item := range []map[string]any{first, second} {
		item["option_ids"] = []int64{axis}
		item["printing"] = map[string]any{"code_id": code, "minimum": 1}
		admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
		id := catalogID(t, admin, "catalog_products", "slug", item["slug"])
		item["revision"] = admin.Get(fmt.Sprintf("%s/%d", productsPath, id)).Prop[int64]("product.revision")
	}
	a := catalogID(t, admin, "catalog_products", "slug", "felpa-uno")
	b := catalogID(t, admin, "catalog_products", "slug", "felpa-due")
	path := fmt.Sprintf("%s/%d", productsPath, a)
	first["printing"] = map[string]any{"code_id": code, "minimum": 1, "excluded": []int64{combo}}
	admin.WithoutRedirects().PutJSON(path, first).AssertStatus(302)
	admin.PutJSON(path, first).AssertUnprocessable().AssertInvalid("revision")
	admin.AssertDatabaseMissing("product_print_exclusions", db.Values{"product_id": b})
	if _, err := db.Table("print_combinations").WhereEq("id", combo).Update(admin.Context(), db.Values{"active": false}); err != nil {
		t.Fatal(err)
	}
	second["printing"] = first["printing"]
	admin.PutJSON(fmt.Sprintf("%s/%d", productsPath, b), second).AssertUnprocessable().AssertInvalid("printing")
	first["revision"] = admin.Get(path).Prop[int64]("product.revision")
	first["printing"] = map[string]any{"code_id": code, "minimum": 5, "excluded": []int64{combo}}
	admin.WithoutRedirects().PutJSON(path, first).AssertStatus(302)
	first["revision"] = admin.Get(path).AssertProp("printCatalog.assignment.excluded.0", combo).Prop[int64]("product.revision")
	first["printing"] = map[string]any{"code_id": other, "minimum": 5, "excluded": []int64{combo}}
	admin.PutJSON(path, first).AssertUnprocessable().AssertInvalid("printing")
	first["printing"] = map[string]any{"code_id": other, "minimum": 5}
	admin.WithoutRedirects().PutJSON(path, first).AssertStatus(302)
	admin.AssertDatabaseMissing("product_print_exclusions", db.Values{"product_id": a})
	admin.AssertDatabaseHas("product_print_codes", db.Values{"product_id": b, "code_id": code, "minimum": 1})
}
