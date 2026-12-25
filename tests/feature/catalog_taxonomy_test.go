package feature_test

import (
	"fmt"
	"net/url"
	"strconv"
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

func TestCategoryMovesGuardTheTreeAndPreserveNavigation(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	const refs = "/admin/catalog/references"
	admin.PostJSON(refs+"/categories", map[string]any{"name": "Principale"}).AssertRedirect(refs)
	root := catalogID(t, admin, "catalog_categories", "slug", "principale")
	admin.PostJSON(refs+"/categories", map[string]any{"name": "Secondaria", "parent_id": root}).AssertRedirect(refs)
	child := catalogID(t, admin, "catalog_categories", "slug", "secondaria")
	admin.PostJSON(refs+"/brands", map[string]any{"name": "Marchio demo", "logo_key": "/test-brand.png"}).AssertRedirect(refs)
	admin.Get(refs).AssertInertia("Admin/Catalog/References").AssertProp("entries.categories.1.parent_id", root).
		AssertProp("entries.brands.0.logo_key", "/test-brand.png")
	url := fmt.Sprintf("%s/categories/%d", refs, root)
	admin.PutJSON(url, map[string]any{"name": "Principale", "active": true, "parent_id": child}).AssertUnprocessable()
	admin.DeleteJSON(url, nil).AssertUnprocessable()
	shop.Get("/products").AssertProp("categories.1.slug", "secondaria").AssertProp("categories.1.depth", 1)
	shop.Get("/").AssertProp("catalogNavigation.categories.1.parent_slug", "principale").
		AssertProp("catalogNavigation.brands.0.slug", "marchio-demo")
	admin.PutJSON(url, map[string]any{"name": "Principale", "active": false}).AssertRedirect(refs)
	shop.Get("/products").AssertProp("categories", []any{})
	shop.Get("/").AssertProp("catalogNavigation.categories", []any{})
	shop.Get("/catalog/secondaria").AssertOK().AssertProp("selectedCategory.slug", "secondaria")
}

func TestStoreCatalogNavigationUsesLocalizedTreeAndBrandDirectoryOrder(t *testing.T) {
	disk := laraveltest.FakeDisk(media.Disk)
	shop := tests.New(t, disk)
	admin := tests.AdminOnSharedDatabase(t, shop, disk)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const refs = "/admin/catalog/references"
	addCategory := func(slug, name, english string, parent *int64, sort int) int64 {
		t.Helper()
		admin.PostJSON(refs+"/categories", map[string]any{"slug": slug, "name": name, "english": map[string]string{"name": english},
			"parent_id": parent, "sort_order": sort}).AssertRedirect(refs)
		return catalogID(t, admin, "catalog_categories", "slug", slug)
	}
	addCategory("antipasti", "Antipasti", "Appetisers", nil, 1)
	root := addCategory("bevande", "Bevande", "Drinks", nil, 0)
	branch := addCategory("collezione", "Collezione", "Collection", &root, 0)
	subbranch := addCategory("accessori", "Accessori", "Accessories", &branch, 0)
	addCategory("bicchieri", "Bicchieri", "", &subbranch, 0)
	admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, nil,
		webtest.FakeImage("image", "sole.png", 48, 32)).AssertStatus(201)
	logo := catalogID(t, admin, "media_files", "name", "sole.png")
	admin.PostJSON(refs+"/brands", map[string]any{"name": "Sole", "english": map[string]string{"name": "A Sun"},
		"logo_key": fmt.Sprintf("media:%d", logo)}).AssertRedirect(refs)
	admin.PostJSON(refs+"/brands", map[string]any{"name": "Zebra"}).AssertRedirect(refs)
	admin.PostJSON(refs+"/brands", map[string]any{"name": "A nascosto", "active": false}).AssertRedirect(refs)
	if _, err := db.Exec(admin.Context(), `INSERT INTO catalog_brands(name,slug)
		SELECT 'Brand ' || lpad(n::text,3,'0'), 'brand-' || n::text FROM generate_series(1,99) n`); err != nil {
		t.Fatal(err)
	}
	shop.Get("/").AssertProp("catalogNavigation.categories.0.name", "Bevande").
		AssertProp("catalogNavigation.categories.3.name", "Bicchieri")
	shop.Get("/en").AssertProp("catalogNavigation.categories.0.name", "Drinks").
		AssertProp("catalogNavigation.categories.1.name", "Collection").
		AssertProp("catalogNavigation.categories.2.name", "Accessories").
		AssertProp("catalogNavigation.categories.3.parent_slug", "accessori").
		AssertProp("catalogNavigation.categories.3.name", "Bicchieri").
		AssertProp("catalogNavigation.categories.3.depth", 3).
		AssertProp("catalogNavigation.categories.4.name", "Appetisers").
		AssertProp("catalogNavigation.brands.0.name", "A Sun").
		AssertProp("catalogNavigation.brands.0.logo_photo.width", 48).
		AssertProp("catalogNavigation.brands.99.slug", "brand-99").
		AssertPropMissing("catalogNavigation.brands.100").
		AssertProp("catalogNavigation.more_brands", true)
	shop.Get("/en/brands?page=2").AssertProp("brands.total", 101).AssertProp("brands.data.0.slug", "zebra")
	shop.Get("/en/catalog/accessori").AssertProp("selectedCategory.name", "Accessories")
	shop.Get("/en/brands/sole").AssertProp("selectedBrand.name", "A Sun")
}

func TestCategoryDirectoryPaginatesMatchesAndIncludesAncestors(t *testing.T) {
	admin := tests.NewAdmin(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const path = "/admin/catalog/categories"
	form := url.Values{"name": {"Radice"}, "active": {"false"}, "name_en": {"Root"}}
	admin.WithoutRedirects().Post(path+"/new", form).AssertStatus(302)
	root := catalogID(t, admin, "catalog_categories", "slug", "radice")
	admin.AssertDatabaseHas("catalog_categories", db.Values{"id": root, "active": false})
	admin.AssertDatabaseHas("catalog_categories_translations", db.Values{"entity_id": root, "name": "Root"})
	form = url.Values{"name": {"Ramo"}, "parent_id": {strconv.FormatInt(root, 10)}}
	admin.WithoutRedirects().Post(path+"/new", form).AssertStatus(302)
	branch := catalogID(t, admin, "catalog_categories", "slug", "ramo")
	for i := 1; i <= 21; i++ {
		values := db.Values{"parent_id": branch, "name": fmt.Sprintf("Foglia %02d", i), "slug": fmt.Sprintf("foglia-%02d", i)}
		if _, err := db.Table("catalog_categories").InsertGetID(admin.Context(), values); err != nil {
			t.Fatal(err)
		}
	}
	first := admin.Get(path+"?q=FOGLIA&status=active").AssertInertia("Admin/Catalog/Taxonomy").
		AssertProp("rows.total", 21).AssertProp("rows.data.0.id", root).AssertProp("rows.data.0.context", true).
		AssertProp("rows.data.1.id", branch).AssertProp("rows.data.1.context", true).
		AssertProp("rows.data.21.slug", "foglia-20").AssertProp("rows.data.21.context", false)
	next, err := url.Parse(first.Prop[string]("rows.next_page_url"))
	if err != nil {
		t.Fatal(err)
	}
	admin.Get(next.RequestURI()).AssertProp("rows.current_page", 2).AssertProp("filters.q", "FOGLIA").
		AssertProp("rows.data.0.id", root).AssertProp("rows.data.2.slug", "foglia-21")
	admin.Get(path + "?page=800&q=FOGLIA&status=active").AssertRedirect(path + "?page=2&q=FOGLIA&status=active")
	admin.Get(path+"?q=inesistente").AssertProp("rows.total", 0).AssertProp("rows.data", []any{})
	admin.Get(path + "?status=unknown").AssertStatus(400)
	admin.Get(path+"/new").AssertProp("parents.1.name", "Radice / Ramo")

	edit := fmt.Sprintf("%s/%d", path, root)
	admin.Get(edit).AssertProp("entry.english.name", "Root").AssertProp("parents", []any{})
	admin.Post(edit, url.Values{"name": {"Radice rinominata"}, "parent_id": {strconv.FormatInt(branch, 10)}}).
		AssertUnprocessable().AssertProp("entry.name", "Radice rinominata").
		AssertProp("issues.parent_id.0", "La categoria superiore non può essere la stessa categoria o una sua discendente.")
	admin.Post(edit, url.Values{"_method": {"DELETE"}, "confirm": {"true"}}).AssertUnprocessable().
		AssertProp("issues.confirm.0", "La voce è usata da prodotti o da sottocategorie.")
	admin.AssertDatabaseHas("catalog_categories", db.Values{"id": root, "name": "Radice", "parent_id": nil})
}

func TestBrandDirectoryStagesLogoAndGuardsWrites(t *testing.T) {
	admin := tests.NewAdmin(t, laraveltest.FakeDisk(media.Disk))
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	const path = "/admin/catalog/brands"
	admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, nil,
		webtest.FakeImage("image", "logo-marchio.png", 80, 60)).AssertStatus(201)
	image := catalogID(t, admin, "media_files", "name", "logo-marchio.png")
	key := fmt.Sprintf("media:%d", image)
	form := url.Values{
		"name": {"Alba"}, "slug": {"alba"}, "name_en": {"Sunrise"}, "description_en": {"Outdoor supplies"},
		"editor_action": {"image-search"}, "image_search": {"logo-marchio"},
	}
	admin.Post(path+"/new", form).AssertOK().AssertProp("imageCandidates.0.id", image).AssertProp("entry.english.name", "Sunrise")
	form.Set("editor_action", fmt.Sprintf("image-main:%d", image))
	admin.Post(path+"/new", form).AssertOK().AssertProp("entry.logo_key", key).AssertProp("entry.name", "Alba")
	admin.AssertDatabaseCount("catalog_brands", 0)
	form.Del("editor_action")
	form.Set("logo_key", key)
	admin.WithoutRedirects().Post(path+"/new?q=alba", form).AssertStatus(302)
	id := catalogID(t, admin, "catalog_brands", "name", "Alba")
	edit := fmt.Sprintf("%s/%d", path, id)
	admin.Get(path+"?q=ALBA&status=active").AssertProp("rows.total", 1).AssertProp("rows.data.0.logo_key", key)
	admin.Get(edit).AssertProp("entry.english.name", "Sunrise").AssertProp("entry.logo_key", key)
	admin.AssertDatabaseHas("catalog_brands", db.Values{"id": id, "logo_media_id": image})

	admin.PostJSON("/admin/settings/roles", map[string]any{"name": "Lettura marchi", "permissions": []string{"brands.read"}}).
		AssertRedirect("/admin/settings/roles")
	roleID := catalogID(t, admin, "admin_roles", "name", "Lettura marchi")
	reader := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &roleID
	}))
	operator := admin.NewBrowser().ActingAs(&reader)
	operator.Get(edit).AssertOK().AssertProp("canWrite", false).AssertProp("canBrowse", false)
	operator.Get("/admin/catalog/categories").AssertForbidden()
	operator.Get(path + "/new").AssertForbidden()
	operator.Post(edit, form).AssertForbidden()
	operator.Post(edit, url.Values{"_method": {"DELETE"}, "confirm": {"true"}}).AssertForbidden()

	form.Set("editor_action", "image-clear")
	admin.Post(edit, form).AssertOK().AssertProp("entry.logo_key", nil)
	admin.AssertDatabaseHas("catalog_brands", db.Values{"id": id, "logo_media_id": image})
	form.Del("editor_action")
	form.Set("logo_key", "")
	form.Set("active", "false")
	admin.Post(edit+"?q=alba", form).AssertRedirect(edit + "?q=alba")
	admin.AssertDatabaseHas("catalog_brands", db.Values{"id": id, "logo_media_id": nil, "active": false})
	admin.Post(edit+"?q=alba", url.Values{"_method": {"DELETE"}}).AssertUnprocessable()
	admin.Post(edit+"?q=alba", url.Values{"_method": {"DELETE"}, "confirm": {"true"}}).AssertRedirect(path + "?q=alba")
	admin.Get(edit).AssertNotFound()
}

func TestStoreCatalogNavigationShowsAPhotoForChildlessSubcategories(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const refs = "/admin/catalog/references"
	addCategory := func(slug string, parent *int64) int64 {
		t.Helper()
		admin.PostJSON(refs+"/categories", map[string]any{"slug": slug, "name": slug, "parent_id": parent}).AssertRedirect(refs)
		return catalogID(t, admin, "catalog_categories", "slug", slug)
	}
	gadget := addCategory("gadget", nil)
	pens := addCategory("penne", &gadget)
	addCategory("borracce", &gadget)
	clothing := addCategory("abbigliamento", nil)
	men := addCategory("uomo", &clothing)
	addCategory("felpe", &men)
	tax := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	for slug, category := range map[string]int64{"penna-blu": pens, "felpa-uomo": men} {
		item := catalogProductData(slug, slug)
		item["status"], item["tax_class_id"], item["category_id"], item["image_key"] = "published", tax, category, "/"+slug+".jpg"
		admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	}
	photos := shop.Get("/").Prop[map[string]map[string]any]("catalogNavigation.category_photos")
	if len(photos) != 1 || photos["penne"]["image"] != "/penna-blu.jpg" {
		t.Fatalf("foto di categoria inattese: %v", photos)
	}
}

func TestNavigationChoosesLowestVisiblePhotoAcrossPrimaryAndLinkedCategories(t *testing.T) {
	shop := tests.New(t)
	ctx := shop.Context()
	tax := catalogID(t, shop, "catalog_tax_classes", "name", "IVA 22% · IT")
	for _, statement := range []string{
		`INSERT INTO catalog_categories(id,name,slug) VALUES(901,'Ufficio','ufficio')`,
		`INSERT INTO catalog_categories(id,name,slug,parent_id) VALUES(902,'Penne','penne',901),(903,'Matite','matite',901)`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(ctx, `INSERT INTO catalog_products(id,name,model,slug,status,tax_class_id,image_key)
		VALUES (901,'Bozza','F1','bozza','draft',?,'/bozza.jpg'),
		       (902,'Vuoto','F2','vuoto','published',?,''),
		       (903,'Set','F3','set','published',?,'/set.jpg'),
		       (904,'Penna','F4','penna','published',?,'/penna.jpg')`, tax, tax, tax, tax); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO catalog_product_categories(product_id,category_id) VALUES(901,902),(902,902),(903,903),(904,902),(903,902),(904,903)`); err != nil {
		t.Fatal(err)
	}
	shop.Get("/").AssertProp("catalogNavigation.category_photos.penne.image", "/set.jpg").
		AssertProp("catalogNavigation.category_photos.matite.image", "/set.jpg")
	if _, err := db.Exec(ctx, "UPDATE catalog_products SET status='draft' WHERE id=903"); err != nil {
		t.Fatal(err)
	}
	shop.Get("/").AssertProp("catalogNavigation.category_photos.penne.image", "/penna.jpg").
		AssertProp("catalogNavigation.category_photos.matite.image", "/penna.jpg")
}
