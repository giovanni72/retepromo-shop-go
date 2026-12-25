package feature_test

import (
	"context"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/services"
	"app/support/catalog"
	"app/tests"
)

func TestStoreMenuCopyAndEdit(t *testing.T) {
	const path = "/admin/catalog/menu"
	admin := tests.NewAdmin(t, laraveltest.Env(map[string]string{"MANAGED_SHOP": "tenant"}))
	if _, err := db.Exec(admin.Context(), "CREATE TEMP TABLE catalog_menu (LIKE public.catalog_menu INCLUDING ALL) ON COMMIT DROP; INSERT INTO catalog_menu(id) VALUES(1)"); err != nil {
		t.Fatal(err)
	}
	admin.Get(path).AssertRedirect("/admin/login")
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	admin.Get(path).AssertProp("menu.revision", 0)
	menu := catalog.Menu{Items: []catalog.MenuItem{{Kind: "categories", Label: "Sport", Slugs: []string{"sport", "scarpe"}}, {Kind: "brands", Label: "Marchi"}, {Kind: "link", Label: "Offerte", Href: "/promotions", Hidden: true}}}
	admin.PutJSON(path, menu).AssertRedirect(path)
	admin.Get(path).AssertProp("menu.items.2.hidden", true).AssertProp("menu.revision", 1)
	admin.PutJSON(path, menu).AssertStatus(422)
	menu.Revision = 1
	menu.Items[2].Href = "//example.org"
	admin.PutJSON(path, menu).AssertStatus(422)
	shop := tests.NewAdmin(t, laraveltest.Env(map[string]string{"MANAGED_SHOP": "other"}))
	services.From(shop.Context()).Central = &services.CentralCatalog{Context: func(context.Context) context.Context { return admin.Context() }}
	user := shop.Create(factories.User.State(factories.Admin))
	shop = shop.ActingAs(&user)
	shop.Get(path).AssertProp("templateItems.0.label", "Sport").AssertPropMissing("templateItems.2").AssertProp("menu.revision", 0)
	menu.Items = menu.Items[:2]
	menu.Revision = 0
	menu.Items[0].Label = "Tempo libero"
	shop.PutJSON(path, menu).AssertRedirect(path)
	shop.Get(path).AssertProp("menu.items.0.label", "Tempo libero").AssertProp("templateItems.0.label", "Sport")
}
