package feature_test

import (
	"fmt"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/support/media"
	"app/tests"
)

func TestMediaDocumentsStayPrivateAndOutOfImagePickers(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop, laraveltest.FakeDisk(media.Disk))
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	pdf := []byte("%PDF-1.7\nScheda tecnica\n%%EOF")
	admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, nil,
		webtest.File{Field: "file", Name: "invalido.pdf", Content: []byte("testo ordinario")}).AssertUnprocessable()
	doc := admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, nil,
		webtest.File{Field: "file", Name: "guida.pdf", Content: pdf}).
		AssertStatus(201).AssertJSONPath("content_type", "application/pdf").JSON[media.File]()
	admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, nil,
		webtest.FakeImage("image", "copertina.png", 640, 480)).AssertStatus(201)
	admin.Get(mediaFilesPath+"?format=document").AssertJSONPath("files.total", 1).
		AssertJSONPath("files.data.0.id", doc.ID)
	admin.Get(mediaFilesPath+"?images_only=true").AssertJSONPath("files.total", 1).
		AssertJSONPath("files.data.0.name", "copertina.png")
	docURL := fmt.Sprintf("%s/%d", mediaFilesPath, doc.ID)
	admin.NewBrowser().Get(docURL + "/download").AssertRedirect("/admin/login")
	admin.Get(docURL+"/download").AssertDownload("guida.pdf").
		AssertHeader("Content-Type", "application/pdf").AssertHeader("X-Content-Type-Options", "nosniff")
	admin.Get(docURL + "/preview?original=1").AssertNotFound()
	shop.Get(fmt.Sprintf("/catalog-media/%d/original", doc.ID)).AssertNotFound()
	product := catalogProductData("documento-privato", "DOC-PRIVATO")
	product["image_key"] = fmt.Sprintf("media:%d", doc.ID)
	admin.PostJSON(productsPath, product).AssertUnprocessable().AssertInvalid("image_key")
	admin.PostJSON("/admin/content/pages", map[string]any{
		"slug": "documento-privato", "name": "Documento privato", "rich": true,
		"body": fmt.Sprintf(`<img data-media-id="%d" alt="">`, doc.ID),
	}).AssertUnprocessable().AssertInvalid("body")
	copy := admin.PostJSON(docURL+"/copies", map[string]any{"name": "guida.pdf", "folder_id": 1}).
		AssertStatus(201).AssertJSONPath("name", "guida-2.pdf").JSON[media.File]()
	download := admin.Get(fmt.Sprintf("%s/%d/download", mediaFilesPath, copy.ID)).AssertDownload("guida-2.pdf")
	if download.Body != string(pdf) {
		t.Fatal("la copia del documento ha alterato i dati")
	}
	admin.PutJSON(docURL, map[string]any{"name": "guida.html", "folder_id": 1}).AssertUnprocessable()
	admin.PostJSON(mediaMaintenancePath, map[string]any{"kind": "rebuild", "confirm": true}).AssertStatus(202)
	if err := media.RunMaintenance(admin.Context()); err != nil {
		t.Fatal(err)
	}
	admin.Get(mediaMaintenancePath).AssertJSONPath("changed", 1).AssertJSONPath("failed", 0)
}
