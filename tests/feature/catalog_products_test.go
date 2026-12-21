package feature_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

const productsPath = "/admin/catalog/products"

func TestCatalogProductListDescriptions(t *testing.T) {
	admin := tests.NewAdmin(t)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	plain := strings.Repeat("Cotone & lino, peso < 100 g. ", 8) + "Lavabile."
	for _, item := range []struct {
		slug, body, want string
		rich             bool
	}{
		{"cotone", plain, plain, false},
		{"acciaio", "<p>Acciaio <strong>inox</strong> &amp; legno</p><p>500 ml</p>", "Acciaio inox & legno\n500 ml", true},
		{"vuoto", "<p></p>", "", true},
	} {
		input := catalogProductData(item.slug, item.slug)
		input["description"], input["description_rich"] = item.body, item.rich
		admin.WithoutRedirects().PostJSON(productsPath, input).AssertStatus(302)
		admin.Get(productsPath+"?model="+item.slug).AssertProp("products.data.0.description", item.want)
	}
}

func TestCatalogSimpleProductCanBeEditedAndFound(t *testing.T) {
	admin := tests.NewAdmin(t)
	admin.Get(productsPath).AssertRedirect("/admin/login")
	regular := admin.Create(factories.User)
	admin.ActingAs(&regular).Get(productsPath).AssertForbidden()
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	admin.Get(productsPath+"/new").AssertInertia("Admin/Catalog/ProductForm").AssertProp("product.status", "draft")
	admin.PostJSON("/admin/catalog/references/categories", map[string]any{"name": "Abbigliamento"}).
		AssertRedirect("/admin/catalog/references")
	categoryID := catalogID(t, admin, "catalog_categories", "slug", "abbigliamento")
	taxID := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")

	input := catalogProductData("borsa-tela", "bt-10")
	input["name"] = "Borsa in tela"
	input["status"] = "published"
	input["category_id"] = categoryID
	input["price"] = "12,40"
	input["stock"] = 25
	input["image_key"] = "/catalog/borsa.webp"
	input["gallery"] = []string{"/catalog/borsa-retro.webp", "/catalog/borsa-lato.webp"}
	input["english"] = map[string]string{"name": "Canvas bag", "description": "Cotton bag", "seo_title": "Buy a canvas bag"}
	admin.PostJSON(productsPath, input).AssertUnprocessable()
	input["tax_class_id"] = taxID
	input["price_mode"] = "exclusive"
	admin.PostJSON(productsPath, input).AssertUnprocessable().AssertJSONPath("errors.price_mode.0", "La modalità IVA dei prezzi è cambiata. Ricarica la scheda e ricontrolla l’importo.")
	input["price_mode"] = "inclusive"
	admin.WithoutRedirects().PostJSON(productsPath, input).AssertStatus(302)
	id := catalogID(t, admin, "catalog_products", "slug", "borsa-tela")
	url := fmt.Sprintf("%s/%d", productsPath, id)
	admin.AssertDatabaseHas("catalog_products", db.Values{
		"id": id, "model": "BT-10", "status": "published", "price_cents": 1240,
		"stock": 25, "minimum_quantity": 2, "packs": 2, "stock_revision": 0,
	})
	admin.DeleteJSON(url, map[string]any{"confirm": true}).AssertUnprocessable()
	admin.Get(url).AssertInertia("Admin/Catalog/ProductForm").AssertProp("english.seo_title", "Buy a canvas bag").
		AssertProp("gallery.0", "/catalog/borsa-retro.webp")
	admin.Get(productsPath+"?q=Canvas&type=simple&status=published&sort=price&direction=desc").
		AssertInertia("Admin/Catalog/Products").AssertProp("products.total", 1).AssertProp("products.data.0.category", "Abbigliamento").
		AssertProp("products.data.0.display_price", 1240).AssertProp("products.data.0.display_stock", 25)
	admin.Get(productsPath+"?q=borsa-tela&model=bt-10&price=12%2C40&stock=24&stock_op=gt").
		AssertProp("products.total", 1).AssertProp("products.data.0.id", id)
	admin.Get(productsPath+"?q=borsa-tela&model=incompatibile").AssertProp("products.total", 0)
	admin.Get(productsPath+"?price_op=lt&price=12.40").AssertProp("products.total", 0)
	admin.PostJSON(productsPath, input).AssertUnprocessable()
	input["revision"] = 0
	input["stock"] = 32
	admin.PutJSON(url, input).AssertRedirect(url)
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": id, "stock": 32, "stock_revision": 1})
	admin.PutJSON(url, input).AssertUnprocessable()
	input["revision"] = 1
	input["manage_stock"] = false
	input["stock"] = 0
	admin.PutJSON(url, input).AssertRedirect(url)
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": id, "manage_stock": false, "stock": 32, "stock_revision": 2})
	admin.Get(productsPath+"?stock=32").AssertProp("products.total", 1).AssertProp("products.data.0.display_stock", nil)
	admin.DeleteJSON(url, map[string]any{"confirm": false, "revision": 1}).AssertUnprocessable()
	admin.DeleteJSON(url, map[string]any{"confirm": true, "revision": 2}).AssertRedirect(productsPath)
	admin.AssertDatabaseMissing("catalog_products_translations", db.Values{"entity_id": id})
	admin.AssertDatabaseMissing("catalog_product_images", db.Values{"product_id": id})
}

func TestCatalogVariantsOwnPriceStockAndOptionCombinations(t *testing.T) {
	admin := tests.NewAdmin(t)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	admin.PostJSON("/admin/catalog/options", map[string]any{"name": "Taglia", "values": []string{"S", "M"}}).
		AssertRedirect("/admin/catalog/options")
	admin.PostJSON("/admin/catalog/options", map[string]any{"name": "Colore", "values": []string{"Verde", "Blu"}}).
		AssertRedirect("/admin/catalog/options")
	color := catalogID(t, admin, "catalog_options", "name", "Colore")
	size := catalogID(t, admin, "catalog_options", "name", "Taglia")
	green := catalogID(t, admin, "catalog_option_values", "name", "Verde")
	blue := catalogID(t, admin, "catalog_option_values", "name", "Blu")
	small := catalogID(t, admin, "catalog_option_values", "name", "S")
	admin.Get("/admin/catalog/options").AssertInertia("Admin/Catalog/Options")

	input := catalogProductData("polo", "polo")
	input["option_ids"] = []int64{color, size}
	input["price"] = "900"
	input["stock"] = 999
	admin.WithoutRedirects().PostJSON(productsPath, input).AssertStatus(302)
	id := catalogID(t, admin, "catalog_products", "slug", "polo")
	url := fmt.Sprintf("%s/%d", productsPath, id)
	variantsURL := url + "/variants"
	admin.Get(variantsURL).AssertInertia("Admin/Catalog/Variants").AssertProp("axes.0.name", "Colore").AssertProp("axes.1.name", "Taglia")
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": id, "price_cents": 0, "stock": 0})
	admin.Get(url).AssertProp("variantCommerce.minimum_price", nil).AssertProp("variantCommerce.stock", 0)

	input["status"] = "published"
	input["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	input["revision"] = 0
	admin.PutJSON(url, input).AssertUnprocessable()
	first := map[string]any{"sku": "polo-verde-s", "price": "14,95", "stock": 12, "active": true, "value_ids": []int64{small, green}}
	admin.PostJSON(variantsURL, first).AssertUnprocessable()
	first["value_ids"] = []int64{green, small}
	admin.PostJSON(variantsURL, first).AssertRedirect(variantsURL)
	greenID := catalogID(t, admin, "catalog_variants", "sku", "POLO-VERDE-S")
	first["sku"] = "duplicate"
	admin.PostJSON(variantsURL, first).AssertUnprocessable().AssertJSONPath("errors.value_ids.0", "Questa combinazione di opzioni esiste già.")
	first["sku"] = "POLO-VERDE-S"
	first["value_ids"] = []int64{blue, small}
	admin.PostJSON(variantsURL, first).AssertUnprocessable().AssertJSONPath("errors.sku.0", "Questo SKU è già assegnato a una variante.")
	first["sku"] = "POLO-BLU-S"
	first["active"] = false
	first["price"] = "0,01"
	admin.PostJSON(variantsURL, first).AssertRedirect(variantsURL)
	blueID := catalogID(t, admin, "catalog_variants", "sku", "POLO-BLU-S")
	admin.Get(variantsURL+"?q=blu&status=inactive").AssertInertia("Admin/Catalog/Variants").
		AssertProp("variants.total", 1).AssertProp("variants.data.0.value_ids", []int64{blue, small})
	admin.Get(productsPath+"?type=variable&q=POLO-BLU&sort=stock").AssertInertia("Admin/Catalog/Products").
		AssertProp("products.data.0.display_price", 1495).AssertProp("products.data.0.display_stock", 12).AssertProp("products.data.0.variant_count", 2)
	admin.Get(productsPath+"?type=variable&price_op=gt&price=10&stock=12").
		AssertProp("products.total", 1).AssertProp("products.data.0.id", id)
	admin.Get(productsPath+"?type=variable&price=0.01").AssertProp("products.total", 0)
	admin.Get(productsPath+"?type=variable&stock_op=gt&stock=12").AssertProp("products.total", 0)
	admin.Get(url).AssertProp("variantCommerce.minimum_price", 1495).AssertProp("variantCommerce.maximum_price", 1495).
		AssertProp("variantCommerce.stock", 12)

	input["revision"] = 2
	input["option_ids"] = []int64{size, color}
	admin.PutJSON(url, input).AssertUnprocessable()
	input["option_ids"] = []int64{color, size}
	admin.PutJSON(url, input).AssertRedirect(url)
	other := admin.Create(factories.CatalogProduct)
	admin.PutJSON(fmt.Sprintf("%s/%d/variants/%d", productsPath, other.ID, greenID), first).AssertNotFound()

	first["value_ids"] = []int64{green, small}
	first["sku"] = "POLO-VERDE-S"
	first["price"] = "14,95"
	first["revision"] = 0
	first["stock"] = 8
	admin.PutJSON(fmt.Sprintf("%s/%d", variantsURL, greenID), first).AssertRedirect(variantsURL)
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": id, "status": "draft", "price_cents": 0})
	admin.AssertDatabaseHas("catalog_variants", db.Values{"id": greenID, "active": false, "stock": 8, "stock_revision": 1})
	admin.DeleteJSON(fmt.Sprintf("%s/%d", variantsURL, greenID), map[string]any{"confirm": true, "revision": 1}).AssertRedirect(variantsURL)
	admin.DeleteJSON(fmt.Sprintf("%s/%d", variantsURL, blueID), map[string]any{"confirm": true, "revision": 0}).AssertRedirect(variantsURL)
	admin.AssertDatabaseMissing("catalog_variant_values", db.Values{"variant_id": greenID})
	input["revision"] = 6
	input["option_ids"] = []int64{}
	admin.PutJSON(url, input).AssertRedirect(url)
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": id, "status": "draft", "price_cents": 0})
	admin.Get(productsPath+"?type=simple&q=POLO").AssertInertia("Admin/Catalog/Products").AssertProp("products.total", 1)
}

func TestCatalogProductSearchKeepsLiteralMatchesAndUniqueIDs(t *testing.T) {
	admin := tests.NewAdmin(t)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	ctx := admin.Context()
	for _, statement := range []string{
		`INSERT INTO catalog_products (id,name,model,slug) VALUES
			(701,'Polo!_50%','POLO_A','polo-a'),
			(702,'Polo!X500','POLOXA','secondo'),
			(703,'Altro','TERZO','ultimo')`,
		`INSERT INTO catalog_products_translations (entity_id,locale,name) VALUES
			(701,'en','Polo!_50%'),(703,'en','Shirt!_50%')`,
		`INSERT INTO catalog_options (id,name) VALUES (701,'Taglia')`,
		`INSERT INTO catalog_option_values (id,option_id,name) VALUES (701,701,'S'),(702,701,'M')`,
		`INSERT INTO catalog_product_options (product_id,option_id,position) VALUES (701,701,1)`,
		`INSERT INTO catalog_variants (product_id,sku,value_ids,price_cents,active,stock) VALUES
			(701,'POLO-A-S','[701]',100,true,3),(701,'POLO-A-M','[702]',100,false,12)`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	admin.Get(productsPath+"?q=polo!_50%25").AssertProp("products.total", 1).AssertProp("products.data.0.id", 701)
	admin.Get(productsPath+"?q=shirt!_50%25").AssertProp("products.total", 1).AssertProp("products.data.0.id", 703)
	admin.Get(productsPath+"?model=polo_").AssertProp("products.total", 1).AssertProp("products.data.0.id", 701)
	admin.Get(productsPath+"?q=PoLo-A").AssertProp("products.total", 1).AssertProp("products.data.0.variant_count", 2)
	admin.Get(productsPath+"?q=a-m").AssertProp("products.total", 1).AssertProp("products.data.0.id", 701)
	admin.Get(productsPath+"?q=ULTIMO").AssertProp("products.total", 1).AssertProp("products.data.0.id", 703)
}

func TestCatalogStockSortCountsOnlyActiveVariantsAndKeepsUnmanagedLast(t *testing.T) {
	admin := tests.NewAdmin(t)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	for _, statement := range []string{
		`INSERT INTO catalog_products (id,name,model,slug,stock,manage_stock) VALUES
			(711,'Variabile','VAR','variabile',0,true),
			(712,'Semplice','SEM','semplice',9,true),
			(713,'Libero','LIB','libero',200,false),
			(714,'Senza varianti','VUO','vuoto',0,true)`,
		`INSERT INTO catalog_options (id,name) VALUES (711,'Taglia')`,
		`INSERT INTO catalog_option_values (id,option_id,name) VALUES (711,711,'S'),(712,711,'M'),(713,711,'L')`,
		`INSERT INTO catalog_product_options (product_id,option_id,position) VALUES (711,711,1),(714,711,1)`,
		`INSERT INTO catalog_variants (product_id,sku,value_ids,price_cents,active,stock) VALUES
			(711,'VAR-S','[711]',100,true,3),(711,'VAR-M','[712]',100,false,12),(711,'VAR-L','[713]',100,true,4)`,
	} {
		if _, err := db.Exec(admin.Context(), statement); err != nil {
			t.Fatal(err)
		}
	}
	for _, suffix := range []string{"", "&status=draft"} {
		admin.Get(productsPath+"?sort=stock&direction=desc"+suffix).AssertProp("products.total", 4).
			AssertProp("products.data.0.id", 712).AssertProp("products.data.0.display_stock", 9).
			AssertProp("products.data.1.id", 711).AssertProp("products.data.1.display_stock", 7).
			AssertProp("products.data.2.display_stock", nil).AssertProp("products.data.3.display_stock", nil)
	}
}

func TestCatalogProductListFiltersByLocalChangeDayAndSupportsFullPageBulk(t *testing.T) {
	admin := tests.NewAdmin(t)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	taxClass := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	if _, err := db.Exec(admin.Context(), `
		INSERT INTO catalog_products (name, model, slug, tax_class_id, price_cents, stock, status, created_at, updated_at)
		SELECT 'Campione '||lpad(n::text,3,'0'), 'BATCH-'||n, 'campione-admin-'||n, ?, 1200, 5, 'draft', now(), now()
		FROM generate_series(1,501) n`, taxClass); err != nil {
		t.Fatal(err)
	}
	product := catalogID(t, admin, "catalog_products", "slug", "campione-admin-1")
	if err := db.Table("operation_events").Insert(admin.Context(), db.Values{"area": "catalog",
		"resource": "catalog_products_translations", "resource_key": fmt.Sprint(product), "action": "UPDATE",
		"created_at": "2099-12-30T23:30:00Z"}); err != nil {
		t.Fatal(err)
	}
	admin.Get(productsPath+"?modified_date=2099-12-31").AssertProp("products.total", 1).AssertProp("products.data.0.id", product)
	admin.Get(productsPath+"?modified_date=2099-12-30").AssertProp("products.total", 0)
	admin.Get(productsPath+"?sort=updated_at&direction=desc").AssertProp("products.data.0.id", product)
	for _, invalid := range []string{"modified_date=2099-02-29", "price=12.345", "stock=-1", "stock_op=invalid", "stock=9223372036854775808"} {
		admin.Get(productsPath + "?" + invalid).AssertStatus(400)
	}
	const listing = productsPath + "?per_page=500&price=12&stock=5"
	const preference = "retepromo_admin_product_page_size"
	page := admin.Get(listing).AssertCookie(preference, "500").AssertProp("products.total", 501).AssertProp("products.to", 500)
	next, err := url.Parse(page.Prop[string]("products.next_page_url"))
	if err != nil || next.Query().Get("per_page") != "500" || next.Query().Get("price") != "12" || next.Query().Get("stock") != "5" {
		t.Fatalf("filtri della seconda pagina persi: %v, %v", next, err)
	}
	admin.Get(productsPath+"?page=999").AssertProp("products.per_page", 500).AssertProp("products.current_page", 2).AssertProp("products.from", 501)
	selection := page.Prop[[]struct {
		ID       int64 `json:"id"`
		Revision int64 `json:"revision"`
	}]("products.data")
	const bulk = productsPath + "/bulk"
	review := admin.WithoutRedirects().PostJSON(bulk, map[string]any{"products": selection, "return_to": listing}).
		AssertRedirectContains(bulk + "?preview=").Header.Get("Location")
	preview := admin.Get(review).AssertProp("count", 500).Prop[string]("preview")
	admin.PutJSON(bulk, map[string]any{"preview": preview, "status": "published", "confirm": true}).AssertRedirect(listing)
	admin.Get(listing+"&status=published").AssertProp("products.total", 500)
	admin.Get(listing+"&status=draft").AssertProp("products.total", 1)
}

func TestCatalogProductColumnsArePersonalToEachReader(t *testing.T) {
	admin := tests.NewAdmin(t)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	const roles = "/admin/settings/roles"
	admin.PostJSON(roles, map[string]any{"name": "Lettore prodotti", "permissions": []string{"products.read"}}).AssertRedirect(roles)
	role := catalogID(t, admin, "admin_roles", "name", "Lettore prodotti")
	reader := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &role
	}))
	browser := admin.NewBrowser().ActingAs(&reader)
	const columns = productsPath + "/columns"
	const listing = productsPath + "?q=borsa&sort=name"
	admin.NewBrowser().PutJSON(columns, map[string]any{"hidden": []string{"image_key"}}).AssertUnauthorized()
	browser.Get(listing).AssertProp("hiddenColumns", []string{})
	for _, invalid := range [][]string{{"actions"}, {"brand", "brand"}, {"unknown"}} {
		browser.PutJSON(columns, map[string]any{"hidden": invalid}).AssertUnprocessable()
	}
	browser.From(listing).PutJSON(columns, map[string]any{"hidden": []string{"brand", "image_key"}, "user_id": owner.ID}).AssertRedirect(listing)
	browser.NewBrowser().ActingAs(&reader).Get(listing).AssertProp("hiddenColumns", []string{"image_key", "brand"})
	admin.Get(listing).AssertProp("hiddenColumns", []string{})
	browser.From(listing).PutJSON(columns, map[string]any{"hidden": []string{}}).AssertRedirect(listing)
	browser.Get(listing).AssertProp("hiddenColumns", []string{})
}

func catalogProductData(slug, model string) map[string]any {
	return map[string]any{
		"name": slug, "slug": slug, "model": model, "status": "draft", "price": "0,00",
		"stock": 0, "manage_stock": true, "minimum_quantity": 2, "packs": 2,
	}
}

func catalogID(t *testing.T, client *laraveltest.Client, table, column string, key any) int64 {
	t.Helper()
	id, err := db.Table(table).WhereEq(column, key).Value[int64](client.Context(), "id")
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestProductEditorSavesVariantsTogether(t *testing.T) {
	admin := tests.NewAdmin(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	admin.PostJSON("/admin/catalog/options", map[string]any{"name": "Taglia", "values": []string{"S", "M"}}).AssertRedirect("/admin/catalog/options")
	axis := catalogID(t, admin, "catalog_options", "name", "Taglia")
	small := catalogID(t, admin, "catalog_option_values", "name", "S")
	medium := catalogID(t, admin, "catalog_option_values", "name", "M")
	input := catalogProductData("felpa", "FELPA")
	input["status"] = "published"
	input["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	input["option_ids"] = []int64{axis}
	input["currency"], input["price_mode"] = "EUR", "inclusive"
	input["promotion"] = map[string]any{"mode": "variant", "enabled": true, "badge": true}
	first := map[string]any{"special_price": "12,25", "sku": "felpa-s", "price": "14,50", "active": true, "stock": 10, "value_ids": []int64{small}}
	second := map[string]any{"sku": "felpa-m", "price": "16,00", "active": false, "stock": 5, "value_ids": []int64{medium}}
	input["variants"] = []any{first, second}
	admin.WithoutRedirects().PostJSON(productsPath, input).AssertStatus(302)
	id := catalogID(t, admin, "catalog_products", "slug", "felpa")
	path := fmt.Sprintf("%s/%d", productsPath, id)
	admin.Get(path+"?section=options").AssertProp("section", "options").AssertProp("variants.0.sku", "FELPA-M").AssertProp("variants.1.price_cents", 1450).AssertProp("variants.1.special_cents", 1225)
	a := catalogID(t, admin, "catalog_variants", "sku", "FELPA-S")
	b := catalogID(t, admin, "catalog_variants", "sku", "FELPA-M")
	input["name"], input["revision"] = "Felpa nuova", 0
	first["id"], first["revision"], first["price"], first["stock"] = a, 0, "18,45", 8
	second["id"], second["revision"], second["sku"] = b, 0, "FELPA-S"
	admin.PutJSON(path, input).AssertUnprocessable().AssertInvalid("variants.1.sku")
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": id, "name": "felpa", "revision": 0})
	admin.AssertDatabaseHas("catalog_variants", db.Values{"id": a, "stock": 10, "revision": 0})
	second["sku"], second["revision"] = "FELPA-M", 3
	admin.PutJSON(path, input).AssertUnprocessable().AssertInvalid("variants.1.revision")
	input["variants"] = []any{first}
	first["special_price"] = "19"
	admin.PutJSON(path, input).AssertUnprocessable().AssertInvalid("variants.0.special_price")
	first["special_price"] = ""
	admin.PutJSON(path, input).AssertRedirect(path)
	admin.Get(path).AssertProp("variants.1.special_cents", nil)
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": id, "name": "Felpa nuova", "revision": 1})
	admin.AssertDatabaseHas("catalog_variants", db.Values{"id": a, "price_cents": 1845, "stock": 8, "stock_revision": 1, "revision": 1})
	admin.AssertDatabaseHas("catalog_variants", db.Values{"id": b, "revision": 0})
	input["revision"] = 1
	input["variants"] = []any{map[string]any{"id": a, "revision": 1, "remove": true}}
	admin.PutJSON(path, input).AssertUnprocessable().AssertInvalid("status")
	input["status"] = "draft"
	admin.PutJSON(path, input).AssertRedirect(path)
	admin.AssertDatabaseMissing("catalog_variants", db.Values{"id": a})
}

func TestProductEditorProtectsVariantOwnershipAndStock(t *testing.T) {
	admin := tests.NewAdmin(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const options = "/admin/catalog/options"
	admin.PostJSON(options, map[string]any{"name": "Taglia", "values": []string{"S", "M"}}).AssertRedirect(options)
	admin.PostJSON(options, map[string]any{"name": "Colore", "values": []string{"Blu"}}).AssertRedirect(options)
	axis := catalogID(t, admin, "catalog_options", "name", "Taglia")
	small := catalogID(t, admin, "catalog_option_values", "name", "S")
	create := func(slug string) (string, int64) {
		t.Helper()
		input := catalogProductData(slug, slug)
		input["option_ids"] = []int64{axis}
		admin.WithoutRedirects().PostJSON(productsPath, input).AssertStatus(302)
		path := fmt.Sprintf("%s/%d", productsPath, catalogID(t, admin, "catalog_products", "slug", slug))
		admin.PostJSON(path+"/variants", map[string]any{"sku": slug + "-S", "price": "10", "stock": 7, "active": true, "value_ids": []int64{small}}).AssertRedirect(path + "/variants")
		return path, catalogID(t, admin, "catalog_variants", "sku", strings.ToUpper(slug)+"-S")
	}
	path, id := create("maglia")
	_, other := create("polo")
	admin.Get(path+"?section=variants").AssertProp("section", "variants").AssertProp("options.0.id", axis).AssertPropMissing("options.1")
	input := catalogProductData("maglia", "MAGLIA")
	input["revision"], input["currency"], input["price_mode"] = 1, "EUR", "inclusive"
	row := map[string]any{"id": id, "revision": 0, "sku": "maglia-s", "price": "12,80", "stock": 7, "active": true, "value_ids": []int64{small}}
	input["variants"] = []any{row, map[string]any{"id": other, "revision": 0, "remove": true}}
	admin.PutJSON(path, input).AssertUnprocessable().AssertInvalid("variants")
	admin.AssertDatabaseHas("catalog_variants", db.Values{"id": other, "revision": 0})
	input["variants"] = []any{row, row}
	admin.PutJSON(path, input).AssertUnprocessable().AssertInvalid("variants")
	input["variants"] = []any{row}
	row["stock"] = nil
	admin.PutJSON(path, input).AssertUnprocessable().AssertInvalid("variants.0.stock")
	// Checkout may change a variant without touching the parent revision.
	_, err := db.Table("catalog_variants").WhereEq("id", id).Update(admin.Context(), db.Values{"stock": 4, "revision": 1, "stock_revision": 1})
	if err != nil {
		t.Fatal(err)
	}
	row["stock"] = 7
	admin.PutJSON(path, input).AssertUnprocessable().AssertInvalid("variants.0.revision")
	admin.AssertDatabaseHas("catalog_variants", db.Values{"id": id, "stock": 4, "price_cents": 1000})
	input["manage_stock"] = false
	row["revision"] = 1
	delete(row, "stock")
	admin.PutJSON(path, input).AssertRedirect(path)
	admin.AssertDatabaseHas("catalog_variants", db.Values{"id": id, "stock": 4, "stock_revision": 1, "revision": 2, "price_cents": 1280})
	admin.AssertDatabaseHas("catalog_variant_values", db.Values{"variant_id": id, "value_id": small})
}

func TestCatalogProductDetails(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	admin.PostJSON("/admin/catalog/references/categories", map[string]any{"name": "Accessori"}).AssertRedirect("/admin/catalog/references")
	item := catalogProductData("zeta", "ZETA")
	item["status"], item["category_id"], item["tax_class_id"] = "published", catalogID(t, admin, "catalog_categories", "slug", "accessori"), catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	item["ean"], item["location"], item["weight"] = "0012345", "A-12", "0,1234"
	item["best_seller"], item["promo"], item["sort_order"] = true, true, 1
	admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	path := fmt.Sprintf("%s/%d", productsPath, catalogID(t, admin, "catalog_products", "slug", "zeta"))
	page := admin.Get(path).AssertProp("product.ean", "0012345").AssertProp("product.location", "A-12").AssertProp("product.weight", "0.1234").AssertProp("product.sort_order", 1)
	shop.Get("/products/zeta").AssertProp("product.best_seller", true).AssertProp("product.promo", true)
	item["name"], item["model"], item["slug"], item["sort_order"] = "alfa", "ALFA", "alfa", 2
	admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	shop.Get("/products").AssertProp("products.data.0.slug", "zeta").AssertProp("products.data.0.best_seller", true).AssertProp("products.data.0.promo", true)
	item["name"], item["model"], item["slug"], item["revision"] = "zeta", "ZETA", "zeta", page.Prop[int64]("product.revision")
	for key, bad := range map[string]any{"ean": strings.Repeat("0", 21), "location": strings.Repeat("a", 101), "weight": "0,00001", "sort_order": -1} {
		old := item[key]
		item[key] = bad
		admin.PutJSON(path, item).AssertUnprocessable()
		item[key] = old
	}
	item["ean"], item["location"], item["weight"], item["best_seller"], item["promo"] = "", "", "", false, false
	admin.PutJSON(path, item).AssertRedirect(path)
	admin.Get(path).AssertProp("product.ean", "").AssertProp("product.location", "").AssertProp("product.weight", nil).AssertProp("product.best_seller", false).AssertProp("product.promo", false)
}

func TestCatalogPromotions(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	item := catalogProductData("offerta", "OFFERTA")
	item["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	item["price"], item["stock"], item["status"] = "10", 20, "published"
	promo := map[string]any{"mode": "fixed", "enabled": true, "badge": true, "value": "7,50"}
	item["promotion"] = promo
	admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	path := fmt.Sprintf("%s/%d", productsPath, catalogID(t, admin, "catalog_products", "slug", "offerta"))
	shop.Get("/products/offerta").AssertProp("product.totals.gross", 750).AssertProp("product.sale_bp", 2500)
	shop.Get("/products?q=offerta").AssertProp("products.data.0.price_cents", 750).AssertProp("products.data.0.original", 1000)
	item["revision"] = admin.Get(path).Prop[int64]("product.revision")
	promo["from"], promo["to"] = "2032-01-02", "2032-01-01"
	admin.PutJSON(path, item).AssertUnprocessable().AssertInvalid("promotion.to")
	promo["from"], promo["to"] = "", "2000-01-01"
	admin.PutJSON(path, item).AssertRedirect(path)
	shop.Get("/products/offerta").AssertProp("product.totals.gross", 1000).AssertProp("product.sale_bp", 0)
	item["revision"] = admin.Get(path).Prop[int64]("product.revision")
	promo["mode"], promo["value"], promo["to"] = "percent", "100", ""
	admin.PutJSON(path, item).AssertUnprocessable().AssertInvalid("promotion.value")
	promo["value"] = "20"
	admin.PutJSON(path, item).AssertRedirect(path)
	shop.Get("/products/offerta").AssertProp("product.totals.gross", 800)
	item["revision"] = admin.Get(path).Prop[int64]("product.revision")
	promo["from"], promo["to"], promo["badge"] = "2032-01-02", "2032-01-02", false
	admin.PutJSON(path, item).AssertRedirect(path)
	for day, want := range map[int]int{1: 1000, 2: 800, 3: 1000} {
		shop.TravelTo(time.Date(2032, 1, day, 12, 0, 0, 0, time.UTC)).Get("/products/offerta").AssertProp("product.totals.gross", want).AssertProp("product.sale_bp", 0)
	}
}
