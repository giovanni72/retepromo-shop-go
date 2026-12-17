package feature_test

import (
	"fmt"
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/support/media"
	"app/tests"
)

func TestNativeProductEditorStagesImagesAndRelatedProductsUntilSave(t *testing.T) {
	shop := tests.New(t, laraveltest.FakeDisk(media.Disk))
	admin := tests.AdminOnSharedDatabase(t, shop, laraveltest.FakeDisk(media.Disk))
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	taxClass := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	candidate := catalogProductData("accessorio-nativo", "ACCESSORIO-NATIVO")
	candidate["status"], candidate["tax_class_id"] = "published", taxClass
	admin.WithoutRedirects().PostJSON(productsPath, candidate).AssertStatus(302)
	linkID := catalogID(t, admin, "catalog_products", "slug", "accessorio-nativo")
	for _, name := range []string{"nativa-principale.png", "nativa-galleria.png"} {
		admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, nil,
			webtest.FakeImage("image", name, 80, 60)).AssertStatus(201)
	}
	main := catalogID(t, admin, "media_files", "name", "nativa-principale.png")
	rear := catalogID(t, admin, "media_files", "name", "nativa-galleria.png")
	form := url.Values{
		"best_seller": {"true"}, "promo": {"true"}, "ean": {"00123"},
		"native": {"true"}, "section": {"general"}, "currency": {"EUR"}, "price_mode": {"inclusive"},
		"name": {"Prodotto da form HTML"}, "model": {"PROD-HTML"}, "slug": {"prodotto-html"},
		"price": {"12,20"}, "manage_stock": {"true"}, "stock": {"8"}, "status": {"draft"},
		"minimum_quantity": {"1"}, "packs": {"1"}, "tax_class_id": {strconv.FormatInt(taxClass, 10)},
		"english[name]": {"Product from HTML form"}, "english[description]": {"An English description"},
		"option_ids[0]": {"0"}, "option_ids[1]": {"0"}, "option_ids[2]": {"0"},
	}
	admin.WithoutRedirects().Post(productsPath, form).AssertStatus(302)
	productID := catalogID(t, admin, "catalog_products", "slug", "prodotto-html")
	path := fmt.Sprintf("%s/%d", productsPath, productID)
	admin.Get(path).AssertProp("english.name", "Product from HTML form").AssertProp("product.stock", 8)
	admin.Get(path).AssertProp("product.best_seller", true).AssertProp("product.promo", true)
	form.Del("best_seller")
	form.Set("_method", "PUT")
	form.Set("revision", "0")
	form.Set("name", "Nome ancora in modifica")
	form.Set("related_search", "ACCESSORIO")
	form.Set("editor_action", "related-search")
	admin.Post(path, form).AssertOK().AssertInertia("Admin/Catalog/ProductForm").
		AssertProp("editorInput.name", "Nome ancora in modifica").
		AssertProp("editorInput.best_seller", false).AssertProp("editorInput.promo", true).AssertProp("editorInput.ean", "00123").
		AssertProp("section", "related").AssertProp("relatedCandidates.0.id", linkID)
	form.Set("editor_action", fmt.Sprintf("related-add:%d", linkID))
	admin.Post(path, form).AssertOK().AssertProp("editorRelated.0.id", linkID)
	form.Set("related_ids[]", strconv.FormatInt(linkID, 10))

	form.Set("image_search", "nativa-principale")
	form.Set("editor_action", fmt.Sprintf("image-main:%d", main))
	admin.Post(path, form).AssertOK().AssertProp("editorInput.image_key", fmt.Sprintf("media:%d", main)).
		AssertProp("editorRelated.0.id", linkID)
	form.Set("image_key", fmt.Sprintf("media:%d", main))
	form.Set("image_search", "nativa-galleria")
	form.Set("editor_action", fmt.Sprintf("gallery-add:%d", rear))
	admin.Post(path, form).AssertOK().AssertProp("editorInput.gallery.0", fmt.Sprintf("media:%d", rear))
	form.Set("gallery[]", fmt.Sprintf("media:%d", rear))
	form.Set("editor_action", "gallery-promote:0")
	admin.Post(path, form).AssertOK().AssertProp("editorInput.image_key", fmt.Sprintf("media:%d", rear)).
		AssertProp("editorInput.gallery.0", fmt.Sprintf("media:%d", main))
	admin.Get(path).AssertProp("product.name", "Prodotto da form HTML").AssertProp("product.revision", 0).
		AssertProp("related", []any{}).AssertProp("gallery", []any{})

	form.Del("editor_action")
	form.Set("section", "image")
	form.Set("image_key", fmt.Sprintf("media:%d", rear))
	form.Set("gallery[]", fmt.Sprintf("media:%d", main))
	form.Set("price", "prezzo non valido")
	admin.Post(path, form).AssertUnprocessable().AssertProp("editorInput.name", "Nome ancora in modifica").
		AssertProp("editorIssues.price.0", "Inserisci un prezzo da 0 con al massimo due decimali.").
		AssertProp("editorRelated.0.id", linkID)
	form.Set("price", "13,40")
	form.Set("status", "published")
	admin.Post(path, form).AssertRedirect(path + "?section=image")
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": productID, "price_cents": 1340, "media_id": rear, "revision": 1})
	admin.Get(path).AssertProp("product.best_seller", false).AssertProp("product.promo", true)
	admin.Get(path).AssertProp("product.name", "Nome ancora in modifica").AssertProp("related.0.id", linkID).
		AssertProp("gallery.0", fmt.Sprintf("media:%d", main))
	shop.Get("/products/prodotto-html").AssertProp("related.0.slug", "accessorio-nativo")
	admin.Post(path, form).AssertUnprocessable().AssertProp("stale", true).AssertProp("editorInput.revision", 0)

	form.Set("revision", "1")
	form.Set("section", "commerce")
	form.Del("manage_stock")
	form.Set("stock", "999")
	admin.Post(path, form).AssertRedirect(path + "?section=commerce")
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": productID, "manage_stock": false, "stock": 8})
}
