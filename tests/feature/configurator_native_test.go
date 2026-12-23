package feature_test

import (
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"app/database/factories"
	"app/services"
	"app/tests"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"
)

func TestConfiguratorNative(t *testing.T) {
	checkConfiguratorNative(t, tests.New(t))
}

func TestConfiguratorNativeLostCommit(t *testing.T) {
	shop := commercialFixture(t, &lostReply{prefix: "commit-target", commitOn: "update shop_carts set revision", everyCommit: true})
	checkConfiguratorNative(t, shop)
}
func checkConfiguratorNative(t *testing.T, shop *laraveltest.Client) {
	t.Helper()
	admin := tests.AdminOnSharedDatabase(t, shop)
	useRulesSocket(t, shop, admin)
	admin = withRulesVersion(admin).ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	id := createPrintProduct(t, shop, admin, 100)
	digest := services.From(shop.Context()).ModuleConfigurator.Extension().Digest
	const product = "/products/maglia-stampa"
	path := product + "/configure/" + digest
	basket := "/cart/configurations/" + digest
	shop.Get(product).AssertProp("configurator.native", true)
	if _, err := db.Table("catalog_products").WhereEq("id", id).Update(shop.Context(), db.Values{"seo_title": "Titolo test", "seo_description": "Descrizione test"}); err != nil {
		t.Fatal(err)
	}
	shop.Get(path).AssertOK().AssertTitle("Titolo test").AssertMeta("description", "Descrizione test").AssertHeader("X-Robots-Tag", "noindex, nofollow").AssertDontSeeHTML(`"@type":"Product"`)
	shop.Get(product + "/configure/old").AssertStatus(409)
	fragment := shop.Get(product).AssertInertia("Shop/Products/Show").Prop[string]("nativeQuote.wizard")
	if !strings.Contains(fragment, "MAGLIA-L") || !strings.Contains(fragment, "Blu") {
		t.Fatal("missing inline quantities")
	}
	large := catalogID(t, admin, "catalog_variants", "sku", "MAGLIA-L")
	medium := catalogID(t, admin, "catalog_variants", "sku", "MAGLIA-M")
	form := url.Values{"step": {"refresh"}, "mode": {"neutral"}, "lines[0][id]": {fmt.Sprint(large)}, "lines[0][quantity]": {"101"}, "lines[1][id]": {fmt.Sprint(medium)}, "lines[1][quantity]": {""}}
	submit := func() string {
		return shop.Post(path, form).AssertOK().AssertInertia("Shop/Products/Show").Prop[string]("nativeQuote.wizard")
	}
	if body := submit(); !strings.Contains(body, `role="alert"`) || strings.Contains(body, "Aggiungi al carrello") {
		t.Fatal("invalid quantity accepted")
	}
	form.Set("lines[0][quantity]", "6")
	form.Set("lines[1][quantity]", "4")
	payload := func(body string) string {
		t.Helper()
		match := regexp.MustCompile(`name="configuration" value="([^"]+)"`).FindStringSubmatch(body)
		if len(match) != 2 {
			t.Fatal("missing cart form")
		}
		return html.UnescapeString(match[1])
	}
	admin.PutJSON("/admin/catalog/taxes/settings", withFiscalRevision(t, admin, map[string]any{"country": "IT", "price_mode": "inclusive", "price_display": "both"})).AssertRedirect("/admin/catalog/taxes")
	neutral := submit()
	if !strings.Contains(html.UnescapeString(neutral), `<span class="price-tax">+ IVA</span> (108,00 € <span class="price-tax">IVA inclusa</span>)`) {
		t.Fatal("missing both prices")
	}
	if !strings.Contains(neutral, "108,00 €") {
		t.Fatal("unexpected total")
	}
	shop.Upload(basket, url.Values{"configuration": {payload(neutral)}}).AssertRedirect("/cart?country=IT")
	code := catalogID(t, admin, "print_codes", "code", "A1")
	assignment := fmt.Sprintf("%s/%d/customizations", productsPath, id)
	admin.PutJSON(assignment, map[string]any{"code_id": code, "minimum": 3, "revision": admin.Get(assignment).Prop[int64]("revision")}).AssertRedirect(assignment)
	screen := catalogID(t, admin, "print_types", "name", "Serigrafia 1 colore")
	front := catalogID(t, admin, "print_positions", "name", "Fronte")
	combo, err := db.Table("print_combinations").WhereEq("code_id", code).WhereEq("type_id", screen).WhereEq("position_id", front).Value[int64](admin.Context(), "id")
	if err != nil {
		t.Fatal(err)
	}
	form.Set("mode", "print")
	form.Set("step", "print")
	if body := submit(); !strings.Contains(body, "Fronte") || strings.Contains(body, "Aggiungi al carrello") {
		t.Fatal("missing print step")
	}
	form.Set("step", "review")
	form.Set("choices[0]", "none")
	form.Set("choices[1]", fmt.Sprintf("%d-A3", combo))
	form.Set("step", "print")
	if body := submit(); !strings.Contains(body, "Merce senza stampa") || !strings.Contains(body, "selected") {
		t.Fatal("expected preserved print choice and merchandise subtotal")
	}
	form.Set("step", "review")
	form.Set("choices[0]", fmt.Sprintf("%d-A4", combo))
	if body := submit(); !strings.Contains(body, "una sola tecnica") || strings.Contains(body, "Aggiungi al carrello") {
		t.Fatal("duplicate print position accepted")
	}
	form.Set("choices[0]", "none")
	printed := submit()
	if !strings.Contains(printed, `name="artwork[0][file]"`) {
		t.Fatal("missing upload")
	}
	fields := url.Values{"configuration": {payload(printed)}, "artwork[0][id]": {fmt.Sprint(combo)}}
	shop.Upload(basket, fields, webtest.FakeImage("artwork[0][file]", "logo.png", 2, 2)).AssertRedirect("/cart?country=IT")
	shop.AssertDatabaseCount("print_artworks", 1).AssertDatabaseCount("shop_orders", 0)
}
