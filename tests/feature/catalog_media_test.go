package feature_test

import (
	"fmt"
	"image/png"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/support/media"
	"app/tests"
)

const mediaFilesPath = "/admin/media/files"

func TestCatalogMediaUploadAssignAndTrash(t *testing.T) {
	admin := tests.NewAdmin(t, laraveltest.FakeDisk(media.Disk))
	admin.Get("/admin/media").AssertRedirect("/admin/login")
	regular := admin.Create(factories.User)
	admin.ActingAs(&regular).Get(mediaFilesPath).AssertForbidden()
	admin.ActingAs(&regular).Upload(mediaFilesPath, nil, webtest.FakeImage("image", "blocked.png", 1, 1)).AssertForbidden()
	user := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&user)
	admin.Get("/admin/media").AssertInertia("Admin/Media/Index")
	admin.PostJSON("/admin/media/folders", map[string]any{"name": "Prodotti", "parent_id": 1}).AssertStatus(201)
	folder := catalogID(t, admin, "media_folders", "name", "Prodotti")
	admin.PostJSON("/admin/media/folders", map[string]any{"name": "prodotti", "parent_id": 1}).AssertUnprocessable()
	form := url.Values{"folder_id": {fmt.Sprint(folder)}}
	admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, form,
		webtest.File{Field: "image", Name: "invalida.png", Content: []byte("immagine non valida")}).AssertUnprocessable()
	admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, form,
		webtest.FakeImage("image", "principale.png", 640, 480)).AssertStatus(201).AssertJSONPath("width", 640)
	admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, form,
		webtest.FakeImage("image", "retro.png", 80, 60)).AssertStatus(201)
	main := catalogID(t, admin, "media_files", "name", "principale.png")
	rear := catalogID(t, admin, "media_files", "name", "retro.png")
	mainPath := fmt.Sprintf("%s/%d", mediaFilesPath, main)
	mainKey, err := media.Files.WhereEq("id", main).Value[string](admin.Context(), "storage_key")
	if err != nil {
		t.Fatal(err)
	}
	stored := media.File{StorageKey: mainKey}
	admin.Disk(media.Disk).AssertExists(stored.Original()).AssertExists(stored.Thumbnail())
	preview := admin.Get(mainPath+"/preview").AssertOK().AssertHeader("Content-Type", "image/png").AssertHeader("Cache-Control", "no-store")
	thumb, err := png.DecodeConfig(strings.NewReader(preview.Body))
	if err != nil || thumb.Width != 320 || thumb.Height != 240 {
		t.Fatalf("miniatura attesa 320x240, ottenuta %dx%d: %v", thumb.Width, thumb.Height, err)
	}
	admin.Get(mainPath + "/download").AssertDownload("principale.png")
	admin.NewBrowser().Get(mainPath + "/preview").AssertRedirect("/admin/login")
	admin.Get(fmt.Sprintf("%s?folder=%d", mediaFilesPath, folder)).AssertJSONPath("files.total", 2)
	admin.Get(mediaFilesPath+"?folder=1&q=%20%20").AssertJSONPath("files.total", 0)
	admin.Get(mediaFilesPath+"?q=retro").AssertJSONPath("files.total", 1)

	input := catalogProductData("media-demo", "media-demo")
	mainRef, rearRef := fmt.Sprintf("media:%d", main), fmt.Sprintf("media:%d", rear)
	input["image_key"] = mainRef
	input["gallery"] = []string{mainRef}
	admin.PostJSON(productsPath, input).AssertUnprocessable()
	input["gallery"] = []string{rearRef, "/img/legacy.png"}
	admin.WithoutRedirects().PostJSON(productsPath, input).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "media-demo")
	productPath := fmt.Sprintf("%s/%d", productsPath, product)
	admin.Get(productPath).AssertInertia("Admin/Catalog/ProductForm").AssertProp("product.media_id", main).
		AssertProp("gallery.0", rearRef).AssertProp("gallery.1", "/img/legacy.png")
	admin.Get(productsPath+"?q=media-demo").AssertInertia("Admin/Catalog/Products").AssertProp("products.data.0.media_id", main)
	admin.Get(mainPath).AssertJSONPath("uses.0.product_id", product).AssertJSONPath("uses.0.role", "Principale")
	admin.PutJSON(mainPath, map[string]any{"name": "copertina.png", "folder_id": 1}).AssertNoContent()
	admin.Get(mainPath + "/preview").AssertOK()
	admin.Get(mainPath).AssertJSONPath("file.name", "copertina.png")
	admin.DeleteJSON(mainPath, nil).AssertUnprocessable()
	admin.DeleteJSON(fmt.Sprintf("%s/%d", mediaFilesPath, rear), nil).AssertUnprocessable()
	admin.DeleteJSON(fmt.Sprintf("/admin/media/folders/%d", folder), nil).AssertUnprocessable()

	delete(input, "image_key")
	delete(input, "gallery")
	input["revision"] = 0
	admin.PutJSON(productPath, input).AssertRedirect(productPath)
	admin.Get(productPath).AssertProp("product.media_id", main).AssertProp("gallery.0", rearRef).AssertProp("gallery.1", "/img/legacy.png")

	input["revision"], input["image_key"], input["gallery"] = 1, nil, []string{"/img/legacy.png"}
	admin.PutJSON(productPath, input).AssertRedirect(productPath)
	admin.DeleteJSON(mainPath, nil).AssertNoContent()
	admin.Get(mediaFilesPath+"?trash=true").AssertJSONPath("files.data.0.id", main)
	input["revision"], input["image_key"] = 2, mainRef
	admin.PutJSON(productPath, input).AssertUnprocessable()
	admin.PostJSON(mainPath+"/restore", map[string]bool{}).AssertNoContent()
	admin.PutJSON(productPath, input).AssertRedirect(productPath)
	admin.PostJSON(mainPath+"/purge", map[string]bool{"confirm": true}).AssertUnprocessable()
	input["revision"], input["image_key"] = 3, nil
	admin.PutJSON(productPath, input).AssertRedirect(productPath)
	admin.DeleteJSON(mainPath, nil).AssertNoContent()
	admin.PostJSON(mainPath+"/purge", map[string]bool{"confirm": false}).AssertUnprocessable()
	admin.PostJSON(mainPath+"/purge", map[string]bool{"confirm": true}).AssertNoContent()
	admin.AssertDatabaseMissing("media_files", db.Values{"id": main})
	admin.Disk(media.Disk).AssertMissing(stored.Original()).AssertMissing(stored.Thumbnail())
	admin.Get(mainPath + "/preview").AssertNotFound()
}

func TestCatalogVariantCanAssignAndRemoveLibraryImage(t *testing.T) {
	admin := tests.NewAdmin(t, laraveltest.FakeDisk(media.Disk))
	user := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&user)
	admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, nil,
		webtest.FakeImage("image", "variante.png", 32, 32)).AssertStatus(201)
	file := catalogID(t, admin, "media_files", "name", "variante.png")
	filePath := fmt.Sprintf("%s/%d", mediaFilesPath, file)
	admin.PostJSON("/admin/catalog/options", map[string]any{"name": "Colore", "values": []string{"Verde"}}).AssertRedirect("/admin/catalog/options")
	option := catalogID(t, admin, "catalog_options", "name", "Colore")
	value := catalogID(t, admin, "catalog_option_values", "name", "Verde")
	input := catalogProductData("variabile-media", "variabile-media")
	input["option_ids"] = []int64{option}
	admin.WithoutRedirects().PostJSON(productsPath, input).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "variabile-media")
	variants := fmt.Sprintf("%s/%d/variants", productsPath, product)
	item := map[string]any{"sku": "VAR-VERDE", "price": "12,00", "stock": 3, "active": true,
		"value_ids": []int64{value}, "image_key": fmt.Sprintf("media:%d", file)}
	admin.PostJSON(variants, item).AssertRedirect(variants)
	id := catalogID(t, admin, "catalog_variants", "sku", "VAR-VERDE")
	admin.Get(variants).AssertInertia("Admin/Catalog/Variants").AssertProp("variants.data.0.media_id", file)
	admin.Get(filePath).AssertJSONPath("uses.0.role", "Variante VAR-VERDE")
	admin.DeleteJSON(filePath, nil).AssertUnprocessable()
	item["revision"], item["image_key"] = 0, ""
	admin.PutJSON(fmt.Sprintf("%s/%d", variants, id), item).AssertRedirect(variants)
	admin.DeleteJSON(filePath, nil).AssertNoContent()
	admin.Get(filePath).AssertJSONPath("uses", []any{})
	admin.Get(mediaFilesPath+"?q="+url.QueryEscape(strings.ToUpper("variante"))).AssertJSONPath("files.total", 0)
}
