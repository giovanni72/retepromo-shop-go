package feature_test

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/internal/shopmodules"
	"app/services"
	"app/support/catalog"
	"app/support/catalogimport"
	"app/support/media"
	"app/tests"
)

func TestCentralImportColorsAndIndependentSync(t *testing.T) {
	root := os.Getenv("CENTRAL_TEST_ROOT")
	if root == "" {
		t.Skip("run scripts/test-central-module.sh")
	}
	central := tests.New(t)
	shop := labShop(t, 4)
	admin := tests.AdminOnSharedDatabase(t, shop, laraveltest.Env(map[string]string{"MANAGED_SHOP": "tenant", "SHOP_ALLOWED_MODULES": shopmodules.CentralCatalog, shopmodules.RootEnv: root}))
	source := catalogimport.CentralSource{MediaRoot: t.TempDir(), Archive: media.SharedArchive{Root: t.TempDir()}}
	services.From(admin.Context()).Central = &services.CentralCatalog{Context: func(context.Context) context.Context { return central.Context() }, Source: source}
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	ctx := central.Context()
	now := date.Now(ctx)
	add := func(ctx context.Context, table string, data db.Values) int64 {
		t.Helper()
		id, err := db.Table(table).InsertGetID(ctx, data)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	update := func(ctx context.Context, table string, id int64, data db.Values) {
		t.Helper()
		if _, err := db.Table(table).WhereEq("id", id).Update(ctx, data); err != nil {
			t.Fatal(err)
		}
	}
	brand := add(ctx, "catalog_brands", db.Values{"name": "Fruit", "slug": "fruit"})
	add(shop.Context(), "catalog_brands", db.Values{"name": "Altro", "slug": "altro"})
	if _, err := catalog.SaveBrandColors(shop.Context(), nil, []catalog.BrandColor{{Name: "Locale", HexCodes: []string{"#112233"}}}); err != nil {
		t.Fatal(err)
	}
	product := catalogimport.CentralProduct{ID: 99, TaxClass: catalogimport.CentralTaxClass{Name: "IVA 22% · IT", BasisPoints: 2200}, Item: catalogimport.Product{Translation: catalog.Translation{Name: "Polo"}, Model: "POLO", Slug: "polo", MinimumQuantity: 1, Packs: 1, NamedAxes: []string{"Colore"}}}
	for _, name := range []string{"Bianco", "Navy", "Lime", "Denim", "Inattivo"} {
		product.Item.Variants = append(product.Item.Variants, catalogimport.Variant{SKU: strings.ToUpper(name), ValueNames: []string{name}, Price: "12.30", Stock: 7, Active: name != "Inattivo"})
	}
	id, _, err := product.Import(ctx)
	if err != nil {
		t.Fatal(err)
	}
	update(ctx, "catalog_products", id, db.Values{"brand_id": brand, "status": "published"})
	save := func(brandID *int64, name, code string, hex ...string) {
		t.Helper()
		if _, e := catalog.SaveBrandColors(ctx, brandID, []catalog.BrandColor{{Name: name, Code: code, HexCodes: hex}}); e != nil {
			t.Fatal(e)
		}
	}
	save(nil, "Navy", "general", "#000080")
	save(&brand, "Navy", "brand", "#1f2a44", "#c0c0c0")
	save(nil, "Bianco", "white", "#ffffff")
	save(nil, "Inattivo", "off", "#ff0000")
	if err = os.Mkdir(filepath.Join(source.MediaRoot, "fabric"), 0700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(source.MediaRoot, "fabric", "original"))
	if err != nil {
		t.Fatal(err)
	}
	if err = png.Encode(f, image.NewRGBA(image.Rect(0, 0, 10, 10))); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	fileID := add(ctx, "media_files", db.Values{"folder_id": 1, "name": "fabric", "storage_key": "fabric", "content_type": "image/png", "width": 10, "height": 10, "byte_size": 100, "created_at": now})
	update(ctx, "catalog_brands", brand, db.Values{"logo_media_id": fileID})
	add(ctx, "catalog_brand_colors", db.Values{"value_id": catalogID(t, central, "catalog_option_values", "name", "Denim"), "code": "texture", "media_id": fileID, "created_at": now, "updated_at": now})
	if err := db.Table("catalog_products_translations").Insert(ctx, db.Values{"entity_id": id, "locale": "fr", "name": "Maillot"}); err != nil {
		t.Fatal(err)
	}
	admin.PostJSON(centralPath, map[string]any{"action": "import", "id": id}).AssertOK().AssertJSONPath("created", true).AssertJSONPath("missing_colors.0", "Lime")
	local := catalogID(t, admin, "catalog_products", "model", "POLO")
	localBrand := catalogID(t, admin, "catalog_brands", "slug", "fruit")
	admin.AssertDatabaseCount("catalog_brand_colors", 4)
	admin.AssertDatabaseHas("catalog_brand_colors", db.Values{"brand_id": localBrand, "code": "brand", "from_central": true})
	admin.AssertDatabaseHas("catalog_brand_colors", db.Values{"brand_id": nil, "code": "white", "from_central": true})
	admin.AssertDatabaseMissing("catalog_brand_colors", db.Values{"code": "off"})
	texture := catalogID(t, admin, "catalog_brand_colors", "code", "texture")
	key, err := db.Table("catalog_brand_colors").WhereEq("id", texture).Value[string](admin.Context(), "image_key")
	if err != nil || media.SharedHash(key) == "" || !strings.HasSuffix(key, "/thumbnail") {
		t.Fatal(key, err)
	}
	admin.AssertDatabaseHas("catalog_image_grants", db.Values{"color_id": texture, "digest": media.SharedHash(key)})
	logoGrant := db.Values{"brand_id": localBrand, "digest": media.SharedHash(key)}
	admin.AssertDatabaseHas("catalog_image_grants", logoGrant)
	editBrand := fmt.Sprintf("/admin/catalog/brands/%d", localBrand)
	form := url.Values{"name": {"Fruit"}, "slug": {"fruit"}, "logo_key": {strings.TrimSuffix(key, "/thumbnail") + "/original"}}
	admin.WithoutRedirects().Post(editBrand, form).AssertStatus(302)
	admin.AssertDatabaseHas("catalog_image_grants", logoGrant)
	form.Set("logo_key", "")
	admin.WithoutRedirects().Post(editBrand, form).AssertStatus(302)
	admin.AssertDatabaseMissing("catalog_image_grants", logoGrant)
	admin.AssertDatabaseHas("catalog_image_grants", db.Values{"color_id": texture, "digest": media.SharedHash(key)})
	update(admin.Context(), "catalog_products", local, db.Values{"status": "published"})
	shop.Get("/products").AssertProp("products.data.0.colors.0.swatch.code", "white")
	shop.Get("/products/polo").AssertProp("axes.0.values.3.swatch.hex_codes.1", "#c0c0c0")
	white := catalogID(t, admin, "catalog_brand_colors", "code", "white")
	update(admin.Context(), "catalog_brand_colors", white, db.Values{"edited_at": now, "code": "my-white"})
	save(nil, "Bianco", "changed", "#fafafa")
	save(nil, "Lime", "lime", "#00ff00")
	save(&brand, "Navy", "new-blue", "#001122")
	sync := map[string]any{"action": "sync", "id": id, "colors": true}
	admin.PostJSON(centralPath, sync).AssertOK()
	admin.PostJSON(centralPath, sync).AssertOK()
	admin.AssertDatabaseCount("catalog_brand_colors", 5)
	admin.AssertDatabaseHas("catalog_brand_colors", db.Values{"code": "my-white"})
	admin.AssertDatabaseHas("catalog_brand_colors", db.Values{"code": "new-blue", "brand_id": localBrand})
	admin.AssertDatabaseHas("catalog_brand_colors", db.Values{"code": "lime"})
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": local, "revision": 0, "status": "published"})
	admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": "NAVY", "revision": 0, "stock": 7, "price_cents": 1230})
	shop.Get("/products?color=green").AssertProp("products.total", 1)
	update(admin.Context(), "catalog_brand_colors", white, db.Values{"active": false})
	admin.PostJSON(centralPath, sync).AssertOK().AssertJSONPath("missing_colors.0", "Bianco")
	admin.AssertDatabaseHas("catalog_brand_colors", db.Values{"id": white, "active": false})
	denim := catalogID(t, admin, "catalog_option_values", "name", "Denim")
	admin.Get("/admin/catalog/colors?q=Denim").AssertProp("values.data.0.color.media", key)
	editColor := fmt.Sprintf("/admin/catalog/colors/%d", denim)
	admin.PutJSON(editColor, map[string]any{"image": key, "hex_codes": []string{}, "active": true, "code": "fabric"}).AssertRedirect("/admin/catalog/colors")
	admin.AssertDatabaseHas("catalog_brand_colors", db.Values{"id": texture, "image_key": key, "code": "fabric"})
	admin.AssertDatabaseHas("catalog_image_grants", db.Values{"color_id": texture})
	admin.PutJSON(editColor, map[string]any{"hex_codes": []string{"#111122"}, "active": true, "code": "edited"}).AssertRedirect("/admin/catalog/colors")
	admin.AssertDatabaseMissing("catalog_image_grants", db.Values{"color_id": texture})
	admin.PostJSON(centralPath, sync).AssertOK()
	admin.AssertDatabaseHas("catalog_brand_colors", db.Values{"id": texture, "code": "edited", "image_key": nil})
	option := catalogID(t, admin, "catalog_options", "name", "Colore")
	update(admin.Context(), "catalog_options", option, db.Values{"kind": "list"})
	admin.PostJSON(centralPath, sync).AssertOK().AssertJSONPath("missing_colors.1", "Denim")
	admin.AssertDatabaseHas("catalog_options", db.Values{"id": option, "kind": "list"})

	translations := db.Table("catalog_products_translations").WhereEq("locale", "fr")
	admin.AssertDatabaseHas("catalog_products_translations", db.Values{"entity_id": local, "locale": "fr", "name": "Maillot"})
	if _, err := translations.WhereEq("entity_id", id).Update(ctx, db.Values{"name": "Polo bleu"}); err != nil {
		t.Fatal(err)
	}
	updateTexts := map[string]any{"action": "sync", "id": id, "translations": true}
	admin.PostJSON(centralPath, updateTexts).AssertOK()
	admin.AssertDatabaseHas("catalog_products_translations", db.Values{"entity_id": local, "locale": "fr", "name": "Polo bleu"})
	if _, err := translations.WhereEq("entity_id", local).Update(admin.Context(), db.Values{"name": "Local"}); err != nil {
		t.Fatal(err)
	}
	admin.PostJSON(centralPath, updateTexts).AssertOK()
	admin.AssertDatabaseHas("catalog_products_translations", db.Values{"entity_id": local, "locale": "fr", "name": "Local"})
}
