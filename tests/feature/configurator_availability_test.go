package feature_test

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"app/database/factories"
	"app/models"
	"app/services"
	"app/support/customization"
	"app/tests"

	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"
)

func TestConfiguratorUnavailableProtectsShopAndAdmin(t *testing.T) {
	shop, admin := configuredClients(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	id := createPrintProduct(t, shop, admin, 100)
	variant := catalogID(t, admin, "catalog_variants", "sku", "MAGLIA-L")
	code := catalogID(t, admin, "print_codes", "code", "A1")
	const catalog = "/admin/catalog/customizations"
	assignment := fmt.Sprintf("%s/%d/customizations", productsPath, id)
	revision := admin.Get(assignment).Prop[int64]("revision")
	admin.PutJSON(assignment, map[string]any{"revision": revision, "minimum": 3, "code_id": code}).AssertRedirect(assignment)
	const product = "/products/maglia-stampa"
	shop.Get(product).AssertProp("configurator.quantity_layout", "swatches")
	admin.PutJSON("/admin/settings/artwork", map[string]any{}).AssertUnprocessable()
	admin.PutJSON("/admin/settings/artwork", map[string]any{"quantity_layout": "grid", "artwork_required": true}).AssertUnprocessable().AssertInvalid("quantity_layout")
	admin.Get("/admin/settings").AssertProp("current.quantity_layout", "swatches").AssertProp("current.artwork_required", false)
	admin.PutJSON("/admin/settings/artwork", map[string]any{"quantity_layout": "table"}).AssertRedirect("/admin/settings?section=storefront")
	admin.Post("/admin/settings/artwork", url.Values{"_method": {"PUT"}, "artwork_required": {"true"}}).AssertRedirect("/admin/settings?section=storefront")
	admin.Get("/admin/settings").AssertProp("configuratorState", "ready").AssertProp("current.artwork_required", true)
	shop.Get(product).AssertProp("configurator.minimum", 3).AssertProp("configurator.quantity_layout", "table")
	captureConfiguratorPages(t, shop, admin, "ready")
	admin.PutJSON("/admin/settings/artwork", map[string]any{"quantity_layout": "swatches"}).AssertRedirect("/admin/settings?section=storefront")
	admin.Get("/admin/settings").AssertProp("current.artwork_required", true).AssertProp("current.quantity_layout", "swatches")
	lines := []map[string]any{{"variant_id": variant, "quantity": 4}}
	neutral := map[string]any{"product_id": id, "country": "IT", "currency": "EUR", "request_key": "0123456789abcdef0123456789abcdef", "lines": lines, "prints": []any{}, "total_gross": "4000"}
	for _, tc := range []struct {
		mode   string
		status int
	}{
		{"disabled", 404}, {"incompatible", 503}, {"unreachable", 503}, {"absent", 404},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			for _, client := range []*laraveltest.Client{shop, admin} {
				services.From(client.Context()).Configurator = customization.New(tc.mode)
			}
			for _, prefix := range []string{"", "/en"} {
				shop.Get(prefix+product).AssertProp("configurator", nil)
				shop.Get(prefix + product + "/customizations?quantity=4").AssertStatus(tc.status)
				shop.PostJSON(prefix+product+"/quote", map[string]any{"lines": lines}).AssertStatus(tc.status)
				shop.PostJSON(prefix+"/cart/configurations", neutral).AssertStatus(tc.status)
			}
			shop.Upload("/cart/configurations", url.Values{"configuration": {"{}"}}, webtest.FakeImage("files[0]", "logo.png", 2, 2)).AssertStatus(tc.status)
			for _, suffix := range []string{"", "/types", "/positions", "/codes", "/tiers", "/lists", "/matrix"} {
				admin.Get(catalog + suffix).AssertStatus(tc.status)
			}
			editor := fmt.Sprintf("%s/%d", productsPath, id)
			admin.Get(editor).AssertPropMissing("printCatalog")
			admin.PutJSON(editor, map[string]any{"revision": revision + 1, "printing": map[string]any{"code_id": 0}}).AssertUnprocessable().AssertInvalid("printing")
			admin.Get(assignment).AssertStatus(tc.status)
			admin.PutJSON(assignment, map[string]any{"revision": revision + 1, "code_id": 0}).AssertStatus(tc.status)
			admin.PostJSON(catalog+"/types", map[string]any{"name": "Stampa sospesa", "active": true}).AssertStatus(tc.status)
			admin.PostJSON(catalog+"/lists", map[string]any{}).AssertStatus(tc.status)
			admin.PutJSON(catalog+"/combinations/1", map[string]any{}).AssertStatus(tc.status)
			admin.Get("/admin/settings").AssertProp("configuratorState", tc.mode).AssertPropMissing("current.mockup_enabled").AssertPropMissing("current.artwork_required").AssertPropMissing("current.quantity_layout")
			admin.PutJSON("/admin/settings/artwork", map[string]any{"artwork_required": false}).AssertStatus(tc.status)
			admin.PutJSON("/admin/settings", map[string]any{"artwork_required": false}).AssertUnprocessable()
			admin.AssertDatabaseMissing("print_types", db.Values{"name": "Stampa sospesa"}).AssertDatabaseHas("product_print_codes", db.Values{"product_id": id, "code_id": code})
			shop.AssertDatabaseCount("shop_cart_items", 0).AssertDatabaseCount("print_artworks", 0).AssertDatabaseCount("print_prices", 1220)
		})
	}
	for _, client := range []*laraveltest.Client{shop, admin} {
		services.From(client.Context()).Configurator = customization.Configurator{}
	}
	captureConfiguratorPages(t, shop, admin, "absent")
	admin.PutJSON("/admin/settings", map[string]any{"languages": map[string]any{"primary": "it", "english": true, "italian": true, "revision": 0}}).AssertRedirect("/admin/settings")
	admin.AssertDatabaseHas("shop_checkout_settings", db.Values{"artwork_required": true})
	enablePrintCheckout(t, admin)
	shop.Get(fmt.Sprintf("%s/price?variant_id=%d&quantity=4&country=IT", product, variant)).AssertOK()
	shop.PostJSON("/cart/items", map[string]any{"product_id": id, "variant_id": variant, "quantity": 4}).AssertRedirect("/cart?country=IT")
	shop.Get("/cart").AssertPropMissing("quote.lines.0.configuration_id").AssertProp("quote.totals.gross", "4000")
	token := shop.Get(printCheckoutURL(t, shop, admin)).AssertProp("quote.totals.gross", "4000").Prop[string]("reviewToken")
	shop.WithoutRedirects().PostJSON("/checkout/guest-orders", map[string]any{"review_token": token, "confirm": true}).AssertStatus(302)
	shop.AssertDatabaseHas("shop_orders", db.Values{"gross_cents": 4000}).AssertDatabaseCount("shop_cart_items", 0)
}

func TestConfiguratorDisabledAfterNeutralQuote(t *testing.T) {
	shop, admin := configuredClients(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	id := createPrintProduct(t, shop, admin, 100)
	enablePrintCheckout(t, admin)
	variant := catalogID(t, admin, "catalog_variants", "sku", "MAGLIA-L")
	lines := []map[string]any{{"variant_id": variant, "quantity": 4}}
	shop.PostJSON("/cart/configurations", map[string]any{"revision": quoteRevision(t, shop, lines), "product_id": id, "country": "IT", "currency": "EUR", "request_key": "0123456789abcdef0123456789abcdef", "lines": lines, "prints": []any{}, "total_gross": "4000"}).AssertRedirect("/cart?country=IT")
	token := shop.Get(printCheckoutURL(t, shop, admin)).Prop[string]("reviewToken")
	services.From(shop.Context()).Configurator = customization.New("disabled")
	page := shop.Get("/cart").AssertProp("quote.lines.0.configuration_locked", true).AssertProp("quote.totals.gross", "0")
	revision := page.Prop[int64]("revision")
	item := fmt.Sprintf("/cart/items/%d", page.Prop[int64]("quote.lines.0.id"))
	shop.Get("/cart?view=minicart").AssertJSONPath("canCheckout", false)
	shop.PostJSON("/checkout/guest-orders", map[string]any{"review_token": token, "confirm": true}).AssertUnprocessable()
	shop.AssertDatabaseCount("shop_orders", 0).AssertDatabaseCount("shop_cart_items", 1)
	shop.PutJSON(item, map[string]any{"quantity": 6, "revision": revision}).AssertUnprocessable().AssertInvalid("configuration")
	shop.DeleteJSON(item, map[string]any{"revision": revision}).AssertUnprocessable().AssertInvalid("configuration")
	shop.DeleteJSON(item+"?configuration=true", map[string]any{"revision": revision}).AssertRedirect("/cart?country=IT")
	shop.AssertDatabaseCount("shop_cart_items", 0)
}

func captureConfiguratorPages(t *testing.T, shop, admin *laraveltest.Client, state string) {
	t.Helper()
	dir := os.Getenv("CONFIGURATOR_UI_DIR")
	if dir == "" {
		return
	}
	size := catalogID(t, admin, "catalog_option_values", "name", "L")
	color := catalogID(t, admin, "catalog_option_values", "name", "Blu")
	for name, response := range map[string]*webtest.Response{
		"product":  shop.Get(fmt.Sprintf("/products/maglia-stampa?value_1=%d&value_2=%d", size, color)),
		"settings": admin.Get("/admin/settings?section=storefront"),
	} {
		if err := os.WriteFile(filepath.Join(dir, state+"-"+name+".html"), []byte(response.AssertOK().Body), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPrintListPermissions(t *testing.T) {
	admin := tests.NewAdmin(t)
	useRulesSocket(t, admin)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const roles = "/admin/settings/roles"
	const lists = printBase + "/lists"
	for _, permission := range []string{"orders.read", "products.read"} {
		admin.PostJSON(roles, map[string]any{"name": permission, "permissions": []string{permission}}).AssertRedirect(roles)
		role := catalogID(t, admin, "admin_roles", "name", permission)
		user := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
			user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &role
		}))
		reader := withRulesVersion(admin.NewBrowser()).ActingAs(&user)
		if permission == "products.read" {
			reader.Get(lists).AssertOK()
		} else {
			reader.Get(lists).AssertForbidden()
		}
		reader.PostJSON(lists, map[string]any{}).AssertForbidden()
		reader.PutJSON(lists+"/1", map[string]any{}).AssertForbidden()
	}
}
