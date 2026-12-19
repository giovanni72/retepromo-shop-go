package feature_test

import (
	"fmt"
	"image/png"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
	"app/support/media"
	"app/tests"
)

const mediaFilesPath = "/admin/media/files"

func TestMediaLibraryNativeFormsKeepTheCurrentLibraryAndFolder(t *testing.T) {
	admin := tests.NewAdmin(t, laraveltest.FakeDisk(media.Disk))
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	html := admin.WithHeader("Accept", "text/html").WithoutRedirects()
	for _, library := range []string{"/admin/media", "/admin/account/media"} {
		name := "Cartella HTML " + library
		name = strings.ReplaceAll(name, "/", "-")
		html.Post(library+"/folders", url.Values{"name": {name}}).
			AssertStatus(http.StatusSeeOther).AssertRedirect(library)
		folder := catalogID(t, admin, "media_folders", "name", name)
		query := fmt.Sprintf("?folder=%d", folder)
		html.Upload(library+"/files"+query, url.Values{"folder_id": {fmt.Sprint(folder)}},
			webtest.FakeImage("file", "modulo.png", 32, 32)).AssertStatus(http.StatusSeeOther).AssertRedirect(library + query)
		id := catalogID(t, admin, "media_files", "name", "modulo.png")
		file := fmt.Sprintf("%s/files/%d", library, id)
		html.Get(library+query).AssertInertia("Admin/Media/Index").
			AssertProp("listing.files.data.0.id", id).AssertProp("filter.folder", folder)
		html.Post(file+query, url.Values{"_method": {"PUT"}, "name": {"rinominata.png"}, "folder_id": {fmt.Sprint(folder)}}).
			AssertStatus(http.StatusSeeOther).AssertRedirect(library + query)
		admin.Get(file).AssertJSONPath("file.name", "rinominata.png")
		html.Post(file+query, url.Values{"_method": {"DELETE"}}).
			AssertStatus(http.StatusSeeOther).AssertRedirect(library + query)
		html.Get(library+"?trash=true").AssertProp("listing.files.data.0.id", id).AssertProp("filter.trash", true)
		html.Post(file+"/restore?trash=true", nil).AssertStatus(http.StatusSeeOther).AssertRedirect(library + "?trash=true")
		html.Get(library+query).AssertProp("listing.files.data.0.id", id)
		html.Post(file+query, url.Values{"_method": {"DELETE"}}).AssertStatus(http.StatusSeeOther)
		html.From(library+"?trash=true").Post(file+"/purge?trash=true", nil).AssertRedirectBackWithErrors("confirm")
		html.Post(file+"/purge?trash=true", url.Values{"confirm": {"true"}}).
			AssertStatus(http.StatusSeeOther).AssertRedirect(library + "?trash=true")
		admin.AssertDatabaseMissing("media_files", db.Values{"id": id})
	}
}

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
	readerRole := catalogID(t, admin, "admin_roles", "name", "Lettore")
	reader := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &readerRole
	}))
	viewer := admin.NewBrowser().ActingAs(&reader)
	viewer.Get(mainPath).AssertJSONPath("in_use", true).AssertJSONPath("uses", []any{})
	viewer.DeleteJSON(mainPath, nil).AssertForbidden()
	viewer.PostJSON(mainPath+"/copies", map[string]any{"name": "principale.png", "folder_id": folder}).AssertForbidden()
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

func TestCatalogEditorNeedsLibraryAccessToAttachNewImages(t *testing.T) {
	admin := tests.NewAdmin(t, laraveltest.FakeDisk(media.Disk))
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	upload := func(name string) media.File {
		t.Helper()
		return admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, nil,
			webtest.FakeImage("image", name, 32, 32)).AssertStatus(201).JSON[media.File]()
	}
	main, gallery, extra := upload("principale.png"), upload("galleria.png"), upload("aggiuntiva.png")
	ref := func(file media.File) string { return fmt.Sprintf("media:%d", file.ID) }
	const roles = "/admin/settings/roles"
	admin.PostJSON(roles, map[string]any{"name": "Editor senza libreria", "permissions": []string{"products.write", "products.create", "variants.create"}}).AssertRedirect(roles)
	role := catalogID(t, admin, "admin_roles", "name", "Editor senza libreria")
	user := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &role
	}))
	editor := admin.NewBrowser().ActingAs(&user)

	const options = "/admin/catalog/options"
	admin.PostJSON(options, map[string]any{"name": "Colore", "values": []string{"Blu", "Rosso"}}).AssertRedirect(options)
	option := catalogID(t, admin, "catalog_options", "name", "Colore")
	blue := catalogID(t, admin, "catalog_option_values", "name", "Blu")
	red := catalogID(t, admin, "catalog_option_values", "name", "Rosso")
	input := catalogProductData("prodotto-con-foto", "PRODOTTO-CON-FOTO")
	input["option_ids"], input["image_key"], input["gallery"] = []int64{option}, ref(main), []string{ref(gallery)}
	editor.PostJSON(productsPath, input).AssertForbidden()
	admin.AssertDatabaseMissing("catalog_products", db.Values{"slug": "prodotto-con-foto"})
	admin.WithoutRedirects().PostJSON(productsPath, input).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "prodotto-con-foto")
	path := fmt.Sprintf("%s/%d", productsPath, product)
	input["revision"], input["image_key"] = 0, ref(extra)
	editor.PutJSON(path, input).AssertForbidden()
	input["image_key"], input["gallery"] = ref(main), []string{ref(gallery), ref(extra)}
	editor.PutJSON(path, input).AssertForbidden()
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": product, "media_id": main.ID, "revision": 0})
	admin.AssertDatabaseMissing("catalog_product_images", db.Values{"product_id": product, "media_id": extra.ID})
	input["name"], input["image_key"], input["gallery"] = "Nome aggiornato", ref(gallery), []string{ref(main)}
	editor.PutJSON(path, input).AssertRedirect(path)
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": product, "name": "Nome aggiornato", "media_id": gallery.ID})
	admin.AssertDatabaseHas("catalog_product_images", db.Values{"product_id": product, "media_id": main.ID, "position": 1})

	variants := path + "/variants"
	item := map[string]any{"sku": "VAR-BLU", "price": "12,00", "stock": 3, "active": true,
		"value_ids": []int64{blue}, "image_key": ref(extra)}
	editor.PostJSON(variants, item).AssertForbidden()
	admin.AssertDatabaseMissing("catalog_variants", db.Values{"sku": "VAR-BLU"})
	admin.PostJSON(variants, item).AssertRedirect(variants)
	variant := catalogID(t, admin, "catalog_variants", "sku", "VAR-BLU")
	variantPath := fmt.Sprintf("%s/%d", variants, variant)
	item["revision"], item["image_key"] = 0, ref(main)
	editor.PutJSON(variantPath, item).AssertForbidden()
	item["image_key"], item["stock"] = ref(extra), 5
	editor.PutJSON(variantPath, item).AssertRedirect(variants)
	admin.AssertDatabaseHas("catalog_variants", db.Values{"id": variant, "media_id": extra.ID, "stock": 5})
	item["revision"], item["image_key"] = 1, nil
	editor.PutJSON(variantPath, item).AssertRedirect(variants)
	admin.AssertDatabaseHas("catalog_variants", db.Values{"id": variant, "media_id": nil})
	item["sku"], item["value_ids"] = "VAR-ROSSO", []int64{red}
	editor.PostJSON(variants, item).AssertRedirect(variants)
}

func TestCatalogMediaFiltersCopyAndFolderMove(t *testing.T) {
	admin := tests.NewAdmin(t, laraveltest.FakeDisk(media.Disk))
	user := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&user)
	const folders = "/admin/media/folders"
	folder := func(name string, parent int64) int64 {
		t.Helper()
		return admin.PostJSON(folders, map[string]any{"name": name, "parent_id": parent}).AssertStatus(201).JSON[media.Folder]().ID
	}
	parent := folder("Materiali", media.RootFolder)
	child := folder("Fotografie", parent)
	target := folder("Archivio", media.RootFolder)
	folder("Materiali", target)
	form := url.Values{"folder_id": {fmt.Sprint(child)}}
	source := admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, form,
		webtest.FakeImage("image", "copertina.png", 640, 480)).AssertStatus(201).JSON[media.File]()
	second := admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, url.Values{"folder_id": {fmt.Sprint(target)}},
		webtest.FakeImage("image", "retro.png", 80, 60)).AssertStatus(201).JSON[media.File]()
	id := catalogProductData("libreria-foto", "libreria-foto")
	id["image_key"] = fmt.Sprintf("media:%d", source.ID)
	admin.WithoutRedirects().PostJSON(productsPath, id).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "libreria-foto")
	admin.Get(mediaFilesPath+"?all=true&format=png&usage=used&sort=dimensions").
		AssertJSONPath("files.total", 1).AssertJSONPath("files.data.0.id", source.ID)
	admin.Get(mediaFilesPath+"?all=true&format=png&usage=unused&sort=name").
		AssertJSONPath("files.total", 1).AssertJSONPath("files.data.0.id", second.ID)
	admin.Get(mediaFilesPath+"?all=true&sort=dimensions").AssertJSONPath("files.data.0.id", source.ID)
	admin.Get(mediaFilesPath+"?all=true&sort=newest").AssertJSONPath("files.data.0.id", second.ID)
	admin.Get(fmt.Sprintf("%s?folder=%d&q=retro", mediaFilesPath, child)).AssertJSONPath("files.total", 0)
	admin.Get(mediaFilesPath+"?all=true&format=webp").AssertJSONPath("files.total", 0)
	// Scope and sort are explicit API choices.
	for _, invalid := range []string{"format=unknown", "usage=unknown", "sort=unknown"} {
		admin.Get(mediaFilesPath + "?all=true&" + invalid).AssertStatus(400)
	}

	folderPath := fmt.Sprintf("%s/%d", folders, parent)
	for _, destination := range []int64{parent, child, 999999} {
		admin.PutJSON(folderPath, map[string]any{"name": "Materiali", "parent_id": destination}).AssertUnprocessable()
	}
	admin.PutJSON(folderPath, map[string]any{"name": "Materiali", "parent_id": target}).AssertUnprocessable()
	admin.PutJSON(folderPath, map[string]any{"name": "Scatti archiviati", "parent_id": target}).AssertNoContent()
	admin.AssertDatabaseHas("media_folders", db.Values{"id": parent, "parent_id": target})
	admin.AssertDatabaseHas("media_folders", db.Values{"id": child, "parent_id": parent})
	admin.AssertDatabaseHas("media_files", db.Values{"id": source.ID, "folder_id": child})
	admin.Get(fmt.Sprintf("%s/%d", productsPath, product)).AssertProp("product.media_id", source.ID)

	sourcePath := fmt.Sprintf("%s/%d", mediaFilesPath, source.ID)
	payload := map[string]any{"name": source.Name, "folder_id": child}
	admin.NewBrowser().PostJSON(sourcePath+"/copies", payload).AssertUnauthorized()
	admin.PostJSON(sourcePath+"/copies", map[string]any{"name": "copertina.webp", "folder_id": child}).AssertUnprocessable()
	duplicate := admin.PostJSON(sourcePath+"/copies", payload).AssertStatus(201).AssertJSONPath("name", "copertina-2.png").JSON[media.File]()
	copyPath := fmt.Sprintf("%s/%d", mediaFilesPath, duplicate.ID)
	if duplicate.ID == source.ID || admin.Get(copyPath+"/preview?original=1").AssertOK().Body != admin.Get(sourcePath+"/preview?original=1").AssertOK().Body {
		t.Fatal("la copia deve avere un ID separato e conservare i byte dell’originale")
	}
	admin.Get(copyPath).AssertJSONPath("in_use", false)
	admin.Get(sourcePath).AssertJSONPath("in_use", true)
	admin.DeleteJSON(copyPath, nil).AssertNoContent()
	admin.PostJSON(copyPath+"/copies", payload).AssertUnprocessable()
	admin.PostJSON(copyPath+"/purge", map[string]bool{"confirm": true}).AssertNoContent()
	admin.Get(copyPath + "/preview?original=1").AssertNotFound()
	admin.Get(sourcePath + "/preview?original=1").AssertOK()
}
