package feature_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"testing"

	"app/bootstrap"
	"app/database/factories"
	"app/models"
	"app/tests"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"
)

// Compiled against both releases by tests/configurator-migration.sh. Commits must
// survive process changes, so use only the disposable database created there.
func TestConfiguratorMigration(t *testing.T) {
	phase := os.Getenv("RP7_STEP")
	if phase == "" {
		t.Skip("run tests/configurator-migration.sh")
	}
	dsn := os.Getenv("DATABASE_URL")
	u, err := url.Parse(dsn)
	if err != nil || u.Hostname() != "127.0.0.1" || u.Path != "/rp7_"+phase || (phase != "legacy" && phase != "module" && phase != "return") {
		t.Fatal("invalid migration fixture")
	}
	env := laraveltest.Env(map[string]string{
		"APP_ENV": "testing", "APP_DEBUG": "true", "DATABASE_URL": dsn, "DB_WRITE_URL": dsn, "DB_READ_HOSTS": "", "DB_READ_URL": "",
		"BCRYPT_ROUNDS": "4", "CACHE_STORE": "memory", "SESSION_DRIVER": "memory", "QUEUE_CONNECTION": "sync", "MAIL_MAILER": "log", "BROADCAST_CONNECTION": "discard", "INERTIA_SSR": "false", "OTEL_SDK_DISABLED": "true",
		"SHOP_MODULE_ROOT": os.Getenv("SHOP_MODULE_ROOT"), "SHOP_CONFIGURATOR": os.Getenv("SHOP_CONFIGURATOR"),
	})
	shop := laraveltest.New(t, bootstrap.ShopOptions(), env)
	admin := tests.AdminOnSharedDatabase(t, shop, env)
	shop.Get("/health/ready").AssertOK()
	if phase == "legacy" {
		admin.Create(factories.User.State(factories.Admin))
	}
	owner, err := db.Table("users").WhereEq("is_admin", true).First[models.User](shop.Context())
	if err != nil {
		t.Fatal(err)
	}
	admin = admin.ActingAs(&owner)
	if phase == "module" {
		digest := os.Getenv("RP7_DIGEST")
		shop = shop.WithHeader("X-Configurator-Version", digest)
		admin = admin.WithHeader("X-Configurator-Version", digest)
	}
	ctx := shop.Context()
	code := catalogID(t, admin, "print_codes", "code", "A1")
	combo, err := db.Table("print_combinations").WhereEq("code_id", code).WhereEq("position_id", catalogID(t, admin, "print_positions", "name", "Fronte")).WhereEq("type_id", catalogID(t, admin, "print_types", "name", "Serigrafia 1 colore")).Value[int64](ctx, "id")
	if err != nil {
		t.Fatal(err)
	}
	if phase == "legacy" {
		id := createPrintProduct(t, shop, admin, 300)
		if _, err = db.Table("print_combinations").WhereEq("code_id", code).Where("id", "<>", combo).Update(ctx, db.Values{"active": false}); err != nil {
			t.Fatal(err)
		}
		if _, err = db.Table("print_prices").WhereEq("combination_id", combo).Update(ctx, db.Values{"setup_cents": 500}); err != nil {
			t.Fatal(err)
		}
		path := fmt.Sprintf("%s/%d/customizations", productsPath, id)
		admin.PutJSON(path, map[string]any{"code_id": code, "minimum": 3, "revision": admin.Get(path).Prop[int64]("revision")}).AssertRedirect(path)
		enablePrintCheckout(t, admin)
	}
	if phase == "module" {
		admin.PutJSON("/admin/settings/artwork", map[string]any{"artwork_required": true}).AssertRedirect("/admin/settings?section=storefront")
	}
	product := catalogID(t, admin, "catalog_products", "slug", "maglia-stampa")
	large := catalogID(t, admin, "catalog_variants", "sku", "MAGLIA-L")
	medium := catalogID(t, admin, "catalog_variants", "sku", "MAGLIA-M")
	lines := []map[string]any{{"variant_id": large, "quantity": 30}, {"variant_id": medium, "quantity": 20}}
	const path = "/products/maglia-stampa"
	shop.Get(path).AssertProp("configurator.minimum", 3)
	quote := shop.PostJSON(path+"/quote", map[string]any{"lines": lines}).AssertOK().AssertJSONPath("goods_gross", "54000").AssertJSONPath("options.0.gross", "8000").AssertJSONPath("artwork_required", phase != "legacy")
	revision := quote.JSON[struct {
		Revision string `json:"revision"`
	}]().Revision
	if phase == "module" && revision == "" {
		t.Fatal("missing revision")
	}
	history := func(count int) {
		t.Helper()
		orders, err := db.Select[struct {
			ID, Gross, File int64
			Content         []byte
		}](ctx, `SELECT o.id,o.gross_cents AS gross,coalesce(a.id,0) AS file,coalesce(a.content,''::bytea) AS content FROM shop_orders o LEFT JOIN print_artworks a ON a.order_id=o.id ORDER BY o.id`)
		if err != nil || len(orders) != count {
			t.Fatalf("expected %d orders, got %d: %v", count, len(orders), err)
		}
		for i, row := range orders {
			page := admin.Get(fmt.Sprintf("/admin/orders/%d", row.ID)).AssertOK()
			if i == 1 || i == 3 {
				if row.Gross != 54000 || row.File != 0 {
					t.Fatal("neutral order changed")
				}
				continue
			}
			if row.Gross != 62000 || len(row.Content) == 0 {
				t.Fatal("printed order changed")
			}
			page.AssertProp("order.snapshot.lines.0.prints.0.filename", "logo.png")
			download := admin.Get(fmt.Sprintf("/admin/orders/%d/artwork/%d", row.ID, row.File)).AssertOK()
			if download.Body != string(row.Content) {
				t.Fatal("artwork mismatch")
			}
		}
	}
	before := map[string]int{"legacy": 0, "module": 1, "return": 3}[phase]
	history(before)
	order := func(printed bool, n int) {
		t.Helper()
		total := "54000"
		input := map[string]any{"product_id": product, "country": "IT", "currency": "EUR", "request_key": fmt.Sprintf("%032x", n), "lines": lines, "prints": []any{}, "total_gross": total}
		if revision != "" {
			input["revision"] = revision
		}
		const basket = "/cart?country=IT"
		if printed {
			total = "62000"
			input["total_gross"] = total
			input["prints"] = []map[string]any{{"combination_id": combo, "format": "A4"}}
			raw, err := json.Marshal(input)
			if err != nil {
				t.Fatal(err)
			}
			shop.Upload("/cart/configurations", url.Values{"configuration": {string(raw)}, "positions": {fmt.Sprintf("[%d]", combo)}}, webtest.FakeImage("files[0]", "logo.png", 2, 2)).AssertRedirect(basket)
		} else {
			shop.PostJSON("/cart/configurations", input).AssertRedirect(basket)
		}
		review := shop.Get(printCheckoutURL(t, shop, admin)).AssertProp("quote.totals.gross", total)
		if printed {
			review.AssertProp("quote.totals.net", "50819").AssertProp("quote.totals.tax", "11181")
		}
		token := review.Prop[string]("reviewToken")
		shop.WithoutRedirects().PostJSON("/checkout/guest-orders", map[string]any{"review_token": token, "confirm": true}).AssertStatus(302)
		history(n)
	}
	if phase == "legacy" {
		order(true, 1)
	} else {
		order(false, before+1)
		if phase == "module" {
			shop = shop.NewBrowser().WithHeader("X-Configurator-Version", os.Getenv("RP7_DIGEST"))
			revision = shop.PostJSON(path+"/quote", map[string]any{"lines": lines}).AssertOK().JSON[struct {
				Revision string `json:"revision"`
			}]().Revision
			order(true, 3)
		}
	}
}
