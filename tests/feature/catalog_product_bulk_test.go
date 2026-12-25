package feature_test

import (
	"fmt"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestBulkProductsAreAtomicAndAllCategoriesRemainSearchable(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	const refs = "/admin/catalog/references/categories"
	admin.PostJSON(refs, map[string]any{"name": "Principale"}).AssertRedirect("/admin/catalog/references")
	admin.PostJSON(refs, map[string]any{"name": "Aggiuntiva"}).AssertRedirect("/admin/catalog/references")
	primary := catalogID(t, admin, "catalog_categories", "slug", "principale")
	extra := catalogID(t, admin, "catalog_categories", "slug", "aggiuntiva")
	taxClass := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	ready := catalogProductData("pubblicabile", "PUBBLICABILE")
	ready["tax_class_id"], ready["category_ids"] = taxClass, []int64{extra}
	draft := catalogProductData("incompleto", "INCOMPLETO")
	for _, data := range []map[string]any{ready, draft} {
		admin.WithoutRedirects().PostJSON(productsPath, data).AssertStatus(302)
	}
	a := catalogID(t, admin, "catalog_products", "slug", "pubblicabile")
	b := catalogID(t, admin, "catalog_products", "slug", "incompleto")
	const bulk = productsPath + "/bulk"
	selection := []map[string]any{{"id": a, "revision": 0}, {"id": b, "revision": 0}}
	admin.PutJSON(bulk, map[string]any{"products": selection, "status": "published", "category_ids": []int64{primary, primary}, "confirm": true}).AssertUnprocessable()
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": a, "status": "draft", "revision": 0})
	admin.AssertDatabaseHas("catalog_product_categories", db.Values{"product_id": a, "category_id": extra})
	filter := productsPath + "?q=pubblicabile"
	admin.From(filter).PutJSON(bulk, map[string]any{"products": selection[:1], "status": "published", "category_ids": []int64{primary, primary}, "confirm": true}).AssertRedirect(filter)
	shop.Get("/products?category=principale").AssertProp("products.total", 1)
	shop.Get("/products?category=aggiuntiva").AssertProp("products.total", 1)
	admin.Get(fmt.Sprintf("%s/%d", productsPath, a)).AssertProp("categoryIds.0", primary).AssertProp("categoryIds.1", extra)
	admin.PutJSON(bulk, map[string]any{"products": selection, "delete": true, "confirm": true}).AssertUnprocessable()
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": b, "status": "draft"})
	selection[0]["revision"] = 1
	admin.PutJSON(bulk, map[string]any{"products": selection, "delete": true, "confirm": false}).AssertUnprocessable()
	admin.From(productsPath).PutJSON(bulk, map[string]any{"products": selection, "delete": true, "confirm": true}).AssertRedirect(productsPath)
	shop.Get("/products/pubblicabile").AssertNotFound()
	admin.AssertDatabaseMissing("catalog_product_categories", db.Values{"product_id": a})
}

func TestProductBatchPreviewPreservesSelectionAndListingContext(t *testing.T) {
	client := tests.NewAdmin(t)
	owner := client.Create(factories.User.State(factories.Admin))
	admin := client.ActingAs(&owner)
	const bulk = productsPath + "/bulk"
	const filter = productsPath + "?model=LOTTO&sort=id&direction=desc&per_page=25"
	const refs = "/admin/catalog/references/categories"
	admin.PostJSON(refs, map[string]any{"name": "Abbigliamento"}).AssertRedirect("/admin/catalog/references")
	parent := catalogID(t, admin, "catalog_categories", "slug", "abbigliamento")
	admin.PostJSON(refs, map[string]any{"name": "Polo", "parent_id": parent}).AssertRedirect("/admin/catalog/references")
	child := catalogID(t, admin, "catalog_categories", "slug", "polo")
	tax := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	first := catalogProductData("lotto-a", "LOTTO-A")
	second := catalogProductData("lotto-b", "LOTTO-B")
	for _, row := range []map[string]any{first, second} {
		row["tax_class_id"] = tax
		admin.WithoutRedirects().PostJSON(productsPath, row).AssertStatus(302)
	}
	a := catalogID(t, admin, "catalog_products", "slug", "lotto-a")
	b := catalogID(t, admin, "catalog_products", "slug", "lotto-b")
	selection := []map[string]any{{"id": a, "revision": 0}, {"id": b, "revision": 0}}
	create := func(items []map[string]any, returnTo string) string {
		t.Helper()
		result := admin.WithoutRedirects().PostJSON(bulk, map[string]any{"products": items, "return_to": returnTo}).
			AssertRedirectContains(bulk + "?preview=")
		return result.Header.Get("Location")
	}
	admin.NewBrowser().PostJSON(bulk, map[string]any{"products": selection}).AssertStatus(401)
	admin.PostJSON(bulk, map[string]any{"products": selection[:0]}).AssertUnprocessable()
	admin.PostJSON(bulk, map[string]any{"products": []map[string]any{selection[0], selection[0]}}).AssertUnprocessable()
	combined := create(selection, filter)
	admin.Get(combined).AssertInertia("Admin/Catalog/ProductBatch").AssertHeader("Cache-Control", "no-store").
		AssertProp("count", 2).AssertProp("returnTo", filter).
		AssertProp("products.0.model", "LOTTO-A").AssertProp("products.1.model", "LOTTO-B").
		AssertProp("categories.1.path", "Abbigliamento / Polo")
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": a, "status": "draft", "revision": 0})

	otherSession := client.NewBrowser().ActingAs(&owner)
	otherSession.Get(combined).AssertRedirect(productsPath)
	otherSession.PutJSON(bulk, map[string]any{"preview": admin.Get(combined).Prop[string]("preview"), "delete": true, "confirm": true}).
		AssertUnprocessable().AssertJSONPath("errors.products.0", "Selezione scaduta. Scegli di nuovo i prodotti.")
	const roles = "/admin/settings/roles"
	admin.PostJSON(roles, map[string]any{"name": "Lettore lotti", "permissions": []string{"products.read"}}).AssertRedirect(roles)
	role := catalogID(t, admin, "admin_roles", "name", "Lettore lotti")
	reader := client.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &role
	}))
	readOnly := client.NewBrowser().ActingAs(&reader)
	readOnly.Get(combined).AssertForbidden()
	readOnly.PostJSON(bulk, map[string]any{"products": selection}).AssertForbidden()
	readOnly.PutJSON(bulk, map[string]any{"products": selection, "status": "draft", "confirm": true}).AssertForbidden()

	unsafe := create(selection[:1], "//example.com/admin/catalog/products")
	admin.Get(unsafe).AssertProp("returnTo", productsPath)
	single := create(selection[:1], filter)
	code := admin.Get(single).Prop[string]("preview")
	admin.PutJSON(bulk, map[string]any{"preview": code, "status": "published"}).AssertUnprocessable().
		AssertJSONPath("errors.confirm.0", "Conferma le azioni sui prodotti selezionati.")
	admin.PutJSON(bulk, map[string]any{"preview": code, "status": "published", "delete": true, "confirm": true}).AssertUnprocessable()
	admin.PutJSON(bulk, map[string]any{"preview": code, "status": "published", "confirm": true, "products": selection}).AssertUnprocessable()
	admin.PutJSON(bulk, map[string]any{"preview": code, "status": "published", "category_id": child, "confirm": true}).AssertRedirect(filter)
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": a, "status": "published", "revision": 1})
	admin.AssertDatabaseHas("catalog_product_categories", db.Values{"product_id": a, "category_id": child})

	old := admin.Get(combined).AssertProp("selectionError", "Il prodotto LOTTO-A è cambiato. Ricarica l’elenco.").Prop[string]("preview")
	admin.PutJSON(bulk, map[string]any{"preview": old, "delete": true, "confirm": true}).AssertUnprocessable().
		AssertJSONPath("errors.products.0", "Il prodotto LOTTO-A è cambiato. Ricarica l’elenco.")
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": b, "status": "draft", "revision": 0})
	admin.Travel(31 * time.Minute)
	admin.Get(single).AssertRedirect(productsPath)
}

func TestEqualCategoryMemberships(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	ctx := admin.Context()
	cats := db.Table("catalog_categories")
	insert := func(name string) int64 {
		id, err := cats.InsertGetID(ctx, db.Values{"name": name, "slug": name})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	a, b := insert("felpe"), insert("sport")
	product := func(slug string, ids ...int64) map[string]any {
		data := catalogProductData(slug, slug)
		data["category_ids"], data["status"], data["related_mode"] = ids, "published", "category"
		data["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
		admin.WithoutRedirects().PostJSON(productsPath, data).AssertStatus(302)
		return data
	}
	item := product("zip", b, a, b)
	product("cappuccio", a)
	product("polo", b)
	id := catalogID(t, admin, "catalog_products", "slug", "zip")
	path := fmt.Sprintf("%s/%d", productsPath, id)
	admin.Get(path).AssertProp("categoryIds", []int64{a, b})
	admin.Get(productsPath+"?q=zip&sort=category").AssertProp("products.data.0.category", "felpe, sport")
	shop.Get("/products/zip").AssertProp("related.0.slug", "cappuccio").AssertProp("related.1.slug", "polo")
	toggle := func(category int64, active bool) {
		if _, err := cats.WhereEq("id", category).Update(ctx, db.Values{"active": active}); err != nil {
			t.Fatal(err)
		}
	}
	toggle(a, false)
	shop.Get("/products/zip").AssertOK().AssertProp("related.0.slug", "polo")
	shop.Get("/products?category=sport").AssertProp("products.total", 2)
	toggle(b, false)
	shop.Get("/products/zip").AssertNotFound()
	toggle(a, true)
	shop.Get("/products/zip").AssertOK().AssertProp("related.0.slug", "cappuccio")
	item["revision"], item["category_ids"] = 0, []int64{a, 999999}
	admin.PutJSON(path, item).AssertUnprocessable()
	admin.Get(path).AssertProp("categoryIds", []int64{a, b})
	item["category_ids"] = []int64{}
	admin.PutJSON(path, item).AssertRedirect(path)
	admin.AssertDatabaseMissing("catalog_product_categories", db.Values{"product_id": id})
	shop.Get("/products/zip").AssertOK().AssertProp("related", []any{})
}
