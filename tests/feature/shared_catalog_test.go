package feature_test

import (
	"context"
	"fmt"
	"go.laravel.com/laraveltest"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/support/catalog"
	"app/support/catalogimport"
	"app/support/media"
	"app/tests"
)

func TestSharedCatalogLab(t *testing.T) {
	if os.Getenv("SHARED_LAB") != "1" {
		t.Skip("requires isolated PostgreSQL and Linux filesystem tools")
	}
	root := t.TempDir()
	input := "../../storage/app/private/catalog-media"
	folders, err := filepath.Glob(filepath.Join(input, "*", "original"))
	if err != nil {
		t.Fatal(err)
	}
	synthetic := len(folders) < 1000
	if synthetic {
		t.Logf("Only %d local originals, using 1000 generated test images", len(folders))
		folders = sharedCatalogFixtures(t, 1000)
	}
	source := catalogimport.CentralSource{MediaRoot: filepath.Join(root, "central"), Archive: media.SharedArchive{Root: filepath.Join(root, "archive")}}
	central := tests.New(t)
	ctx := central.Context()
	tax := catalogID(t, central, "catalog_tax_classes", "name", "IVA 22% · IT")
	items := make([]catalogimport.CentralProduct, 1000)
	for i, path := range folders[:1000] {
		folder := filepath.Dir(path)
		key := filepath.Base(folder)
		if err = os.CopyFS(filepath.Join(source.MediaRoot, key), os.DirFS(folder)); err != nil {
			t.Fatal(err)
		}
		metadata := db.Values{"folder_id": 1, "name": key, "storage_key": key, "content_type": "image/jpeg", "width": 1, "height": 1, "byte_size": 1, "created_at": time.Now()}
		if synthetic {
			stat, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			metadata["content_type"], metadata["width"], metadata["height"], metadata["byte_size"] = "image/png", 32, 32, stat.Size()
		}
		file, e := db.Table("media_files").InsertGetID(ctx, metadata)
		if e != nil {
			t.Fatal(e)
		}
		code := fmt.Sprintf("LAB%04d", i)
		id, e := db.Table("catalog_products").InsertGetID(ctx, db.Values{"name": code, "model": code, "slug": fmt.Sprintf("lab-%04d", i), "status": "published", "tax_class_id": tax, "media_id": file, "price_cents": 1299, "stock": i, "created_at": time.Now(), "updated_at": time.Now()})
		if e != nil {
			t.Fatal(e)
		}
		items[i], e = source.Export(ctx, id)
		if e != nil {
			t.Fatal(i, e)
		}
	}
	before := diskBytes(t, root)
	for n := 1; n <= 3; n++ {
		shop := labShop(t, n)
		handler := catalogimport.SharedImages(http.NotFoundHandler(), source.Archive, func(context.Context) context.Context { return shop.Context() })
		probe := func(url, etag string) *httptest.ResponseRecorder {
			req := httptest.NewRequest("GET", url, nil)
			if etag != "" {
				req.Header.Set("If-None-Match", etag)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			return w
		}
		first := *items[0].Item.ImageKey
		if w := probe(first, ""); w.Code != 404 {
			t.Fatal("cross-shop read", w.Code)
		}
		start := time.Now()
		for i, item := range items {
			_, created, e := item.Import(shop.Context())
			if e != nil || !created {
				t.Fatal(n, i, e)
			}
		}
		if _, created, e := items[0].Import(shop.Context()); e != nil || created {
			t.Fatal("retry", e)
		}
		count, e := db.Table("catalog_products").WhereEq("status", "draft").Where("image_key", "like", media.SharedPrefix+"%").Count(shop.Context())
		if e != nil || count != 1000 {
			t.Fatal(count, e)
		}
		shop.AssertDatabaseCount("media_files", 0)
		shop.AssertDatabaseCount("catalog_central_links", 1000)
		names, e := db.Select[string](shop.Context(), "SELECT current_database()")
		if e != nil {
			t.Fatal(e)
		}
		t.Log(n, names, count, time.Since(start))
		w := probe(first, "")
		if w.Code != 200 || w.Header().Get("ETag") == "" || probe(first, w.Header().Get("ETag")).Code != 304 {
			t.Fatal("cache", w.Code)
		}
		elapsed := make([]time.Duration, len(items))
		errors := 0
		for i, item := range items {
			path := strings.TrimSuffix(*item.Item.ImageKey, "original") + "card"
			at := time.Now()
			got := probe(path, "")
			elapsed[i] = time.Since(at)
			if got.Code != 200 || got.Body.Len() == 0 || !strings.HasPrefix(got.Header().Get("Content-Type"), "image/") {
				errors++
			}
		}
		slices.Sort(elapsed)
		t.Logf("shop=%d requests=%d errors=%d p50=%v p95=%v p99=%v max=%v", n, len(items), errors, elapsed[499], elapsed[949], elapsed[989], elapsed[999])
		if errors != 0 {
			t.Fatal("image failures")
		}
		if actual := diskBytes(t, root); actual != before {
			t.Fatalf("shop %d added %d bytes", n, actual-before)
		}
	}
	control := t.TempDir()
	for i := range 3 {
		dst := filepath.Join(control, strconv.Itoa(i))
		if data, err := exec.Command("cp", "-R", "--reflink=never", source.MediaRoot, dst).CombinedOutput(); err != nil {
			t.Fatal(err, string(data))
		}
	}
	copies := diskBytes(t, control)
	centralBytes := diskBytes(t, source.MediaRoot)
	bundles, err := filepath.Glob(filepath.Join(source.Archive.Root, "v1", "*", "*", "original"))
	if err != nil || len(bundles) == 0 || len(bundles) > 1000 || (synthetic && len(bundles) != 1000) || before >= centralBytes+copies {
		t.Fatal(len(bundles), before, copies, err)
	}
	t.Logf("bundles=%d source=%d shared_total=%d control_copies=%d saved=%d", len(bundles), centralBytes, before, copies, centralBytes+copies-before)
}

func sharedCatalogFixtures(t *testing.T, count int) []string {
	t.Helper()
	root := t.TempDir()
	paths := make([]string, count)
	for i := range paths {
		dir := filepath.Join(root, fmt.Sprintf("fixture%019d", i))
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		paths[i] = filepath.Join(dir, "original")
		img := image.NewRGBA(image.Rect(0, 0, 32, 32))
		img.SetRGBA(0, 0, color.RGBA{R: uint8(i), G: uint8(i >> 8), A: 255})
		f, err := os.Create(paths[i])
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, img)
		if closeErr := f.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	return paths
}

func diskBytes(t *testing.T, root string) int64 {
	t.Helper()
	data, err := exec.Command("du", "-s", "-B1", root).Output()
	if err != nil {
		t.Fatal(err)
	}
	size, err := strconv.ParseInt(strings.Fields(string(data))[0], 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return size
}

func TestCentralImportOptionsAndVisibility(t *testing.T) {
	central := tests.New(t)
	shop := labShop(t, 1)
	img := "https://example.test/variant.png"
	item := catalogimport.Product{Translation: catalog.Translation{Name: "Polo"}, Model: "POLO", Slug: "polo", MinimumQuantity: 1, Packs: 1, NamedAxes: []string{"Taglia"}, Gallery: &[]string{img}, Variants: []catalogimport.Variant{{SKU: "POLO-M", ValueNames: []string{"M"}, Price: "15.30", Stock: 7, Active: true, ImageKey: &img}}}
	p := catalogimport.CentralProduct{TaxClass: catalogimport.CentralTaxClass{Name: "IVA 22% · IT", BasisPoints: 2200}, ID: 99, Item: item, ManageStock: true}
	id, _, err := p.Import(central.Context())
	if err != nil {
		t.Fatal(err)
	}
	source := catalogimport.CentralSource{}
	if _, err = source.Export(central.Context(), id); err == nil {
		t.Fatal("draft exported")
	}
	tax := catalogID(t, central, "catalog_tax_classes", "name", "IVA 22% · IT")
	if _, err = db.Table("catalog_products").WhereEq("id", id).Update(central.Context(), db.Values{"status": "published", "tax_class_id": tax}); err != nil {
		t.Fatal(err)
	}
	offer, err := source.Export(central.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Table("catalog_options").Insert(shop.Context(), db.Values{"name": "Locale"}); err != nil {
		t.Fatal(err)
	}
	local, _, err := offer.Import(shop.Context())
	if err != nil {
		t.Fatal(err)
	}
	shop.AssertDatabaseHas("catalog_variants", db.Values{"product_id": local, "sku": "POLO-M", "price_cents": 1530, "stock": 7, "image_key": img})
	shop.AssertDatabaseHas("catalog_product_images", db.Values{"product_id": local, "image_key": img})
	shop.AssertDatabaseHas("catalog_product_options", db.Values{"product_id": local, "option_id": catalogID(t, shop, "catalog_options", "name", "Taglia")})
	shop.AssertDatabaseCount("catalog_variant_values", 1)
	if _, err = db.Exec(central.Context(), `UPDATE catalog_options SET localized_text='{"fr":{"name":"Taille"}}' WHERE name='Taglia'`); err != nil {
		t.Fatal(err)
	}
	offer, err = source.Export(central.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	offer.Item.Translations = map[string]catalog.Translation{"fr": {Name: "Chemise"}, "es": {Name: "Camisa"}}
	var conflicts []string
	opt := catalogimport.SyncOptions{Translations: true, TranslationLocale: "fr", Conflicts: &conflicts}
	if err = offer.Sync(shop.Context(), opt); err != nil {
		t.Fatal(err)
	}
	name, err := db.Table("catalog_options").WhereEq("name", "Taglia").SelectRaw("localized_text->'fr'->>'name'").First[string](shop.Context())
	if err != nil || name != "Taille" {
		t.Fatalf("option %q %v", name, err)
	}
	shop.AssertDatabaseMissing("catalog_products_translations", db.Values{"entity_id": local, "locale": "es"})
	if err = catalog.SaveTranslation(shop.Context(), local, "fr", &catalog.Translation{Name: "Locale"}); err != nil {
		t.Fatal(err)
	}
	if err = offer.Sync(shop.Context(), opt); err != nil || len(conflicts) != 1 {
		t.Fatalf("expected conflict %v %v", conflicts, err)
	}
	shop.AssertDatabaseHas("catalog_products_translations", db.Values{"entity_id": local, "locale": "fr", "name": "Locale"})
	opt.RestoreTranslations = true
	if err = offer.Sync(shop.Context(), opt); err != nil {
		t.Fatal(err)
	}
	shop.AssertDatabaseHas("catalog_products_translations", db.Values{"entity_id": local, "locale": "fr", "name": "Chemise"})
	offer.Item.Variants[0].Price = "17.00"
	offer.Item.Variants[0].Stock = 12
	replacement := "https://example.test/other.png"
	offer.Item.Variants[0].ImageKey = &replacement
	if err = offer.Sync(shop.Context(), catalogimport.SyncOptions{Images: true, Stock: true, Prices: true}); err != nil {
		t.Fatal(err)
	}
	shop.AssertDatabaseHas("catalog_variants", db.Values{"product_id": local, "sku": "POLO-M", "price_cents": 1700, "stock": 12, "image_key": replacement})
	offer.Item.Variants[0].ValueNames = []string{"L"}
	if err = offer.Sync(shop.Context(), catalogimport.SyncOptions{Images: true}); err == nil {
		t.Fatal("different combination accepted")
	}
	if _, err = db.Table("catalog_products").WhereEq("id", id).Delete(central.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err = source.Export(central.Context(), id); err == nil {
		t.Fatal("deleted product exported")
	}
	shop.AssertDatabaseHas("catalog_variants", db.Values{"product_id": local, "sku": "POLO-M", "image_key": replacement})
}

func labShop(t *testing.T, n int) *laraveltest.Client {
	t.Helper()
	if os.Getenv("SHARED_LAB") != "1" {
		t.Skip("requires isolated PostgreSQL")
	}
	u, err := url.Parse(os.Getenv("DATABASE_URL"))
	if err != nil || u.Path != "/rp_shared_lab" {
		t.Fatal("expected isolated rp_shared_lab")
	}
	u.Path = fmt.Sprintf("/rp_shared_lab_shop%d", n)
	return tests.New(t, laraveltest.Env(map[string]string{"DATABASE_URL": u.String()}))
}

func TestCentralImportPersonalization(t *testing.T) {
	shop := tests.New(t)
	ctx := shop.Context()
	url := func(name string) string { return media.SharedPrefix + strings.Repeat(name, 64) + "/original" }
	a, b, c, d := url("a"), url("b"), url("c"), url("d")
	p := catalogimport.CentralProduct{TaxClass: catalogimport.CentralTaxClass{Name: "IVA 22% · IT", BasisPoints: 2200}, ID: 38, ManageStock: true, Item: catalogimport.Product{Translation: catalog.Translation{Name: "Tazza"}, Model: "TAZZA", Slug: "tazza", Price: "9.00", Stock: 45, Packs: 1, MinimumQuantity: 1, ImageKey: &a, Gallery: &[]string{b, c}}}
	id, _, err := p.Import(ctx)
	if err != nil {
		t.Fatal(err)
	}
	file, err := db.Table("media_files").InsertGetID(ctx, db.Values{"folder_id": 1, "name": "local", "storage_key": "local", "content_type": "image/png", "width": 1, "height": 1, "byte_size": 1, "created_at": time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	local := db.Table("catalog_products").WhereEq("id", id)
	if _, err = local.Update(ctx, db.Values{"name": "Personalizzata", "media_id": file, "image_key": nil, "price_cents": 1299}); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Table("catalog_product_images").WhereEq("product_id", id).WhereEq("position", 1).Update(ctx, db.Values{"image_key": "/local.png"}); err != nil {
		t.Fatal(err)
	}
	p.Item.ImageKey = &b
	p.Item.Gallery = &[]string{a, d}
	p.Item.Stock = 18
	if err = p.Sync(ctx, catalogimport.SyncOptions{Images: true, Stock: true}); err != nil {
		t.Fatal(err)
	}
	shop.AssertDatabaseHas("catalog_products", db.Values{"id": id, "media_id": file, "price_cents": 1299, "name": "Personalizzata", "stock": 18, "stock_revision": 1})
	shop.AssertDatabaseHas("catalog_product_images", db.Values{"product_id": id, "image_key": "/local.png"})
	shop.AssertDatabaseHas("catalog_product_images", db.Values{"product_id": id, "image_key": d})
	if err = p.Sync(ctx, catalogimport.SyncOptions{Images: true, Restore: true, Prices: true}); err != nil {
		t.Fatal(err)
	}
	shop.AssertDatabaseHas("catalog_products", db.Values{"id": id, "image_key": b, "price_cents": 900, "media_id": nil})
	shop.AssertDatabaseHas("catalog_product_images", db.Values{"product_id": id, "image_key": a})
	if _, err = local.Delete(ctx); err != nil {
		t.Fatal(err)
	}
	shop.AssertDatabaseCount("catalog_central_links", 0)
	shop.AssertDatabaseCount("catalog_image_grants", 0)
	shop.AssertDatabaseHas("media_files", db.Values{"id": file})
}
