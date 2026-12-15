package feature_test

import (
	"fmt"
	"go.laravel.com/laraveltest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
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
		t.Skip("requires local catalog media and isolated PostgreSQL")
	}
	root := t.TempDir()
	input := "../../storage/app/private/catalog-media"
	folders, err := filepath.Glob(filepath.Join(input, "*", "original"))
	if err != nil || len(folders) < 1000 {
		t.Fatal(len(folders), err)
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
		file, e := db.Table("media_files").InsertGetID(ctx, db.Values{"folder_id": 1, "name": key, "storage_key": key, "content_type": "image/jpeg", "width": 1, "height": 1, "byte_size": 1, "created_at": time.Now()})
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
	if err != nil || len(bundles) == 0 || len(bundles) > 1000 || before >= centralBytes+copies {
		t.Fatal(len(bundles), before, copies, err)
	}
	t.Logf("bundles=%d source=%d shared_total=%d control_copies=%d saved=%d", len(bundles), centralBytes, before, copies, centralBytes+copies-before)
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
	p := catalogimport.CentralProduct{ID: 99, Item: item, ManageStock: true}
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
