package feature_test

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/support/media"
	"app/tests"
)

func TestResponsiveCatalogMediaUsesSizedCopiesAndRechecksVisibility(t *testing.T) {
	storage := laraveltest.Env(map[string]string{"CATALOG_MEDIA_ROOT": t.TempDir()})
	shop := tests.New(t, storage)
	admin := tests.AdminOnSharedDatabase(t, shop, storage)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	var original bytes.Buffer
	if err := jpeg.Encode(&original, image.NewGray(image.Rect(0, 0, 1600, 800)), nil); err != nil {
		t.Fatal(err)
	}
	admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, nil,
		webtest.File{Field: "image", Name: "sized.jpg", Content: original.Bytes()}).AssertStatus(201)
	admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, nil,
		webtest.FakeImage("image", "transparent.png", 300, 150)).AssertStatus(201)
	main := catalogID(t, admin, "media_files", "name", "sized.jpg")
	rear := catalogID(t, admin, "media_files", "name", "transparent.png")
	item := catalogProductData("media-responsive", "MEDIA-R")
	item["status"], item["stock"] = "published", 6
	item["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	item["image_key"], item["gallery"] = fmt.Sprintf("media:%d", main), []string{fmt.Sprintf("media:%d", rear)}
	mainURL := fmt.Sprintf("/catalog-media/%d/", main)
	rearURL := fmt.Sprintf("/catalog-media/%d/", rear)
	shop.Get(mainURL + "card").AssertNotFound()
	admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "media-responsive")
	shop.Get("/products?q=media-responsive").AssertProp("products.data.0.photo.sources.2.width", 512)
	sizes := shop.Get("/en/products/media-responsive").Prop[map[string]media.Presentation]("photoSizes")
	if len(sizes[mainURL+"original"].Sources) != 5 || len(sizes[rearURL+"original"].Sources) != 2 {
		t.Fatalf("profili delle foto: %+v", sizes)
	}
	card := shop.Get(mainURL+"card").AssertOK().AssertHeader("Content-Type", "image/jpeg").
		AssertHeader("Cache-Control", "public, max-age=0, must-revalidate").AssertHeaderMissing("Location")
	cardSize, _, err := image.DecodeConfig(strings.NewReader(card.Body))
	if err != nil || cardSize.Width != 512 || cardSize.Height != 256 || len(card.Body) >= original.Len() {
		t.Fatalf("immagine card: %dx%d, %d byte, errore: %v", cardSize.Width, cardSize.Height, len(card.Body), err)
	}
	tag := card.Header.Get("ETag")
	if tag == "" {
		t.Fatal("ETag mancante")
	}
	shop.Head(mainURL+"card").AssertOK().AssertHeader("ETag", tag)
	shop.WithHeader("If-None-Match", tag).Get(mainURL + "card").AssertStatus(304)
	unscaled := shop.Get(mainURL + "large").AssertOK()
	if unscaled.Body != original.String() {
		t.Fatal("il formato grande ha alterato un originale già sotto il limite")
	}
	alpha := shop.Get(rearURL+"small").AssertOK().AssertHeader("Content-Type", "image/png")
	preview, _, err := image.Decode(strings.NewReader(alpha.Body))
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, a := preview.At(0, 0).RGBA()
	if a != 0 || preview.Bounds().Dx() != 128 || preview.Bounds().Dy() != 64 {
		t.Fatalf("anteprima trasparente: dimensioni %v, alpha %d", preview.Bounds(), a)
	}
	shop.Get(mainURL + "unknown").AssertNotFound()

	if _, err := media.Files.WhereEq("id", main).Update(shop.Context(), db.Values{"responsive_format": ""}); err != nil {
		t.Fatal(err)
	}
	shop.Get("/products?q=media-responsive").AssertPropMissing("products.data.0.photo.sources")
	fallback := shop.WithHeader("If-None-Match", tag).Get(mainURL + "card").AssertOK()
	if fallback.Body != original.String() || fallback.Header.Get("ETag") == tag {
		t.Fatal("la copia mancante deve ricadere sull’originale con il suo ETag")
	}
	shop.Command("media:build-responsive").AssertSuccessful().AssertOutputContains("Immagini elaborate: 1")
	shop.Command("media:build-responsive").AssertSuccessful().AssertOutputContains("Immagini elaborate: 0")
	shop.Get("/products?q=media-responsive").AssertProp("products.data.0.photo.sources.2.width", 512)
	restoredTag := shop.Get(mainURL + "card").AssertOK().Header.Get("ETag")
	if _, err := db.Table("catalog_products").WhereEq("id", product).Update(shop.Context(), db.Values{"status": "draft"}); err != nil {
		t.Fatal(err)
	}
	shop.WithHeader("If-None-Match", restoredTag).Get(mainURL + "card").AssertNotFound()
	shop.Get(rearURL + "small").AssertNotFound()
}
