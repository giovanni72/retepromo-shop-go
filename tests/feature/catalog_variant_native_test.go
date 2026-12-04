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

func TestNativeVariantEditorStagesImagesAndPreservesCommercialRevisions(t *testing.T) {
	admin := tests.NewAdmin(t, laraveltest.FakeDisk(media.Disk))
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const options = "/admin/catalog/options"
	admin.PostJSON(options, map[string]any{"name": "Colore", "values": []string{"Blu", "Rosso"}}).AssertRedirect(options)
	admin.PostJSON(options, map[string]any{"name": "Taglia", "values": []string{"Piccola"}}).AssertRedirect(options)
	color := catalogID(t, admin, "catalog_options", "name", "Colore")
	size := catalogID(t, admin, "catalog_options", "name", "Taglia")
	blue := catalogID(t, admin, "catalog_option_values", "name", "Blu")
	red := catalogID(t, admin, "catalog_option_values", "name", "Rosso")
	small := catalogID(t, admin, "catalog_option_values", "name", "Piccola")
	for id, english := range map[int64]string{blue: "Blue", small: "Small"} {
		if _, err := db.Table("catalog_option_values").WhereEq("id", id).Update(admin.Context(), db.Values{"name_en": english}); err != nil {
			t.Fatal(err)
		}
	}
	product := catalogProductData("prodotto-varianti-native", "PROD-VARIANTI-NATIVE")
	product["option_ids"] = []int64{color, size}
	admin.WithoutRedirects().PostJSON(productsPath, product).AssertStatus(302)
	productID := catalogID(t, admin, "catalog_products", "slug", "prodotto-varianti-native")
	base := fmt.Sprintf("%s/%d/variants", productsPath, productID)
	admin.Get(base+"/new").AssertInertia("Admin/Catalog/Variants").AssertProp("editor", true).AssertProp("axes.0.name", "Colore")
	admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, nil,
		webtest.FakeImage("image", "variante-nativa.png", 80, 60)).AssertStatus(201)
	image := catalogID(t, admin, "media_files", "name", "variante-nativa.png")
	imageKey := fmt.Sprintf("media:%d", image)

	form := url.Values{
		"native": {"true"}, "currency": {"EUR"}, "price_mode": {"inclusive"},
		"sku": {"HTML-BLU-S"}, "price": {"12,80"}, "stock": {"3"}, "active": {"true"},
		"value_ids[0]": {strconv.FormatInt(blue, 10)}, "value_ids[1]": {strconv.FormatInt(small, 10)},
		"product_stock_revision": {"0"}, "revision": {"0"},
		"editor_action": {"image-search"}, "image_search": {"variante-nativa"},
	}
	admin.Post(base, form).AssertOK().AssertProp("imageCandidates.0.id", image).AssertProp("draft.sku", "HTML-BLU-S")
	form.Set("editor_action", fmt.Sprintf("image-main:%d", image))
	admin.Post(base, form).AssertOK().AssertProp("draft.image_key", imageKey).AssertProp("draft.value_ids", []int64{blue, small})
	admin.AssertDatabaseCount("catalog_variants", 0)

	form.Del("editor_action")
	form.Set("image_key", imageKey)
	form.Set("price", "prezzo non valido")
	admin.Post(base, form).AssertUnprocessable().AssertProp("draft.image_key", imageKey).
		AssertProp("editorIssues.price.0", "Inserisci un prezzo da 0 con al massimo due decimali.")
	form.Set("price", "12,80")
	admin.Post(base+"?sku=HTML&per_page=10", form).AssertRedirect(base + "?per_page=10&sku=HTML")
	id := catalogID(t, admin, "catalog_variants", "sku", "HTML-BLU-S")
	admin.AssertDatabaseHas("catalog_variants", db.Values{"id": id, "media_id": image, "price_cents": 1280, "stock": 3})
	path := fmt.Sprintf("%s/%d", base, id)
	admin.Get(path).AssertProp("variant.id", id)
	other := admin.Create(factories.CatalogProduct)
	admin.Get(fmt.Sprintf("%s/%d/variants/%d", productsPath, other.ID, id)).AssertNotFound()

	admin.PostJSON(base, map[string]any{"sku": "HTML-ROSSO-S", "price": "13,80", "stock": 1, "active": false, "value_ids": []int64{red, small}}).
		AssertRedirect(base)
	admin.Get(base+"?sku=HTML&combination=Blue%20%2F%20Small&status=active").
		AssertProp("variants.total", 1).AssertProp("variants.data.0.id", id).AssertProp("variants.per_page", 10)
	admin.Get(base+"?sku=ROSSO&combination=Blu").AssertProp("variants.total", 0)
	admin.Get(base+"?q=ross&status=inactive").AssertProp("variants.total", 1)

	form.Set("_method", "PUT")
	form.Set("currency", "GBP")
	admin.Post(path, form).AssertUnprocessable().AssertProp("stale", true).
		AssertProp("editorIssues.currency.0", "La valuta del negozio è cambiata. Ricarica la pagina e ricontrolla gli importi.")
	form.Set("currency", "EUR")
	form.Set("price_mode", "exclusive")
	admin.Post(path, form).AssertUnprocessable().AssertProp("stale", true).
		AssertProp("editorIssues.price_mode.0", "La modalità IVA dei prezzi è cambiata. Ricarica la scheda e ricontrolla l’importo.")
	form.Set("price_mode", "inclusive")
	form.Set("editor_action", "image-clear")
	admin.Post(path, form).AssertOK().AssertProp("draft.image_key", nil)
	admin.AssertDatabaseHas("catalog_variants", db.Values{"id": id, "media_id": image, "revision": 0})

	form.Del("editor_action")
	form.Set("image_key", "")
	form.Set("stock", "7")
	admin.Post(path, form).AssertRedirect(base)
	admin.AssertDatabaseHas("catalog_variants", db.Values{"id": id, "media_id": nil, "stock": 7, "revision": 1})
	admin.Post(path, form).AssertUnprocessable().AssertProp("stale", true).AssertProp("draft.revision", 0)
	admin.Post(path, url.Values{"_method": {"DELETE"}, "confirm": {"true"}, "revision": {"1"}}).AssertRedirect(base)
	admin.AssertDatabaseMissing("catalog_variants", db.Values{"id": id})

	for i := 1; i <= 10; i++ {
		value, err := db.Table("catalog_option_values").InsertGetID(admin.Context(), db.Values{"option_id": color, "name": fmt.Sprintf("Colore %d", i)})
		if err != nil {
			t.Fatal(err)
		}
		admin.PostJSON(base, map[string]any{"sku": fmt.Sprintf("HTML-EXTRA-%02d", i), "price": "13,80",
			"stock": 1, "active": true, "value_ids": []int64{value, small}}).AssertRedirect(base)
	}
	first := admin.Get(base+"?sku=HTML").AssertProp("variants.total", 11).
		AssertProp("variants.per_page", 10).AssertProp("variants.data.9.sku", "HTML-EXTRA-10")
	next, err := url.Parse(first.Prop[string]("variants.next_page_url"))
	if err != nil {
		t.Fatal(err)
	}
	admin.Get(next.RequestURI()).AssertProp("variants.current_page", 2).
		AssertProp("filters.sku", "HTML").AssertProp("variants.data.0.sku", "HTML-ROSSO-S")
}
