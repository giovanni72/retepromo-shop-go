package feature_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/internal/shopmodules"
	"app/models"
	"app/services"
	"app/support/catalog"
	"app/support/catalogimport"
	"app/tests"
)

const centralPath = "/admin/catalog/central"

func TestCentralImportUnavailableWithoutAssignment(t *testing.T) {
	shop := tests.NewAdmin(t, laraveltest.Env(map[string]string{"MANAGED_SHOP": "tenant", "SHOP_ALLOWED_MODULES": "product-configurator", shopmodules.RootEnv: os.Getenv("CENTRAL_TEST_ROOT")}))
	shop.Get(centralPath).AssertRedirect("/admin/login")
	owner := shop.Create(factories.User.State(factories.Admin))
	admin := shop.ActingAs(&owner)
	admin.Get(centralPath).AssertStatus(404)
	admin.PostJSON(centralPath, map[string]any{"id": 1, "action": "import"}).AssertStatus(404)
}

func TestCentralImportBusyCatalog(t *testing.T) {
	root := os.Getenv("CENTRAL_TEST_ROOT")
	if root == "" {
		t.Skip("run scripts/test-central-module.sh")
	}
	socket := filepath.Join(filepath.Dir(root), "busy.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	})}
	defer server.Close()
	go server.Serve(listener)

	admin := tests.NewAdmin(t, laraveltest.Env(map[string]string{"MANAGED_SHOP": "tenant", "SHOP_ALLOWED_MODULES": shopmodules.CentralCatalog, shopmodules.RootEnv: root}))
	services.From(admin.Context()).Central = services.RemoteCatalog(socket)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	admin.Get(centralPath).AssertStatus(503).AssertHeader("Retry-After", "1")
	admin.Get(centralPath+"/1/thumbnail").AssertStatus(503).AssertHeader("Retry-After", "1").AssertHeader("Cache-Control", "no-store")
	admin.PostJSON(centralPath, map[string]any{"id": 1, "action": "import"}).AssertStatus(503).AssertHeader("Retry-After", "1").
		AssertJSONPath("status", 503).AssertJSONPath("message", "Catalogo centrale occupato. Riprova tra poco.")
}

func TestCentralImportStandaloneModule(t *testing.T) {
	root := os.Getenv("CENTRAL_TEST_ROOT")
	if root == "" {
		t.Skip("run scripts/test-central-module.sh")
	}
	central := tests.New(t)
	tax := catalogID(t, central, "catalog_tax_classes", "name", "IVA 22% · IT")
	id, err := db.Table("catalog_products").InsertGetID(central.Context(), db.Values{"name": "Polo rossa", "model": "TEST-A", "slug": "test-a", "status": "published", "tax_class_id": tax, "price_cents": 1299, "stock": 12, "created_at": time.Now(), "updated_at": time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	ctx := central.Context()
	if _, err := db.Exec(ctx, `INSERT INTO catalog_categories(id,name,slug) VALUES(801,'Polo','polo'),(802,'Sport','sport'),(803,'Golf','golf')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO catalog_product_categories(product_id,category_id) VALUES(?,801),(?,802),(?,803)`, id, id, id); err != nil {
		t.Fatal(err)
	}
	brand, err := db.Table("catalog_brands").InsertGetID(ctx, db.Values{"name": "Polo Club", "slug": "polo-club", "description": "Abbigliamento", "logo_key": "https://example.test/logo.png"})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Table("catalog_brands_translations").Insert(ctx, db.Values{"entity_id": brand, "locale": "en", "name": "Polo Club", "description": "Clothing"}); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Table("catalog_products").WhereEq("id", id).Update(ctx, db.Values{"brand_id": brand}); err != nil {
		t.Fatal(err)
	}
	addProduct := func(model string, brandID any) int64 {
		t.Helper()
		next, e := db.Table("catalog_products").InsertGetID(ctx, db.Values{"name": "Polo blu", "model": model, "slug": strings.ToLower(model), "status": "published", "tax_class_id": tax, "brand_id": brandID, "price_cents": 900, "created_at": time.Now(), "updated_at": time.Now()})
		if e != nil {
			t.Fatal(e)
		}
		return next
	}
	noBrand := addProduct("TEST-B", nil)
	second := addProduct("TEST-C", brand)
	tenant := labShop(t, 2)
	admin := tests.AdminOnSharedDatabase(t, tenant, laraveltest.Env(map[string]string{"MANAGED_SHOP": "tenant", "SHOP_ALLOWED_MODULES": shopmodules.CentralCatalog, shopmodules.RootEnv: root}))
	svc := services.From(admin.Context())
	if svc.ModuleConfigurator != nil || svc.ModuleCentral == nil || !svc.ModulesReady(admin.Context()) {
		t.Fatal("standalone module not ready")
	}
	svc.Central = &services.CentralCatalog{Context: func(context.Context) context.Context { return central.Context() }}
	guest := admin.Create(factories.User)
	admin.ActingAs(&guest).Get(centralPath).AssertForbidden()
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	admin.Get(centralPath + "?status=imported").AssertOK().AssertPropMissing("items.0")
	admin.Get(centralPath+"?status=pending").AssertOK().AssertProp("items.0.id", id)
	admin.Get(centralPath + "?status=unknown").AssertStatus(400)
	admin.Get(centralPath+"?q=Polo").AssertOK().AssertInertia("Admin/Catalog/Central").AssertProp("items.0.model", "TEST-A").AssertProp("centralCatalogEnabled", true)
	admin.Get(fmt.Sprintf("%s?brand=%d&q=blu", centralPath, brand)).AssertOK().AssertProp("brands.0.name", "Polo Club").AssertProp("items.0.id", second).AssertProp("items.0.brand", "Polo Club").AssertProp("items.0.price_cents", 900).AssertProp("items.0.has_options", false)
	variable := catalogimport.CentralProduct{TaxClass: catalogimport.CentralTaxClass{Name: "IVA 22% · IT", BasisPoints: 2200}, ID: 99, Item: catalogimport.Product{
		Translation: catalog.Translation{Name: "Felpa"}, Model: "FELPA", Slug: "felpa", MinimumQuantity: 1, Packs: 1, NamedAxes: []string{"Taglia"},
		Variants: []catalogimport.Variant{
			{SKU: "FELPA-L", ValueNames: []string{"L"}, Price: "18.00", Active: true},
			{SKU: "FELPA-M", ValueNames: []string{"M"}, Price: "14.34", Active: true},
			{SKU: "FELPA-S", ValueNames: []string{"S"}, Price: "1.00", Active: false},
		},
	}}
	variableID, _, err := variable.Import(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Table("catalog_products").WhereEq("id", variableID).Update(ctx, db.Values{"status": "published", "tax_class_id": tax, "brand_id": brand, "price_cents": 0}); err != nil {
		t.Fatal(err)
	}
	admin.Get(fmt.Sprintf("%s?brand=%d&q=FELPA", centralPath, brand)).AssertOK().
		AssertProp("items.0.has_options", true).AssertProp("items.0.variants", 2).AssertProp("items.0.price_cents", 1434)
	rootMedia := t.TempDir()
	svc.Central.Source.MediaRoot = rootMedia
	if err = os.Mkdir(filepath.Join(rootMedia, "photo"), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(rootMedia, "photo", "thumbnail.png"), []byte("preview"), 0600); err != nil {
		t.Fatal(err)
	}
	fileID, err := db.Table("media_files").InsertGetID(ctx, db.Values{"folder_id": 1, "name": "photo", "storage_key": "photo", "content_type": "image/png", "width": 1, "height": 1, "byte_size": 7, "created_at": time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Table("catalog_products").WhereEq("id", noBrand).Update(ctx, db.Values{"media_id": fileID}); err != nil {
		t.Fatal(err)
	}
	thumb := fmt.Sprintf("%s/%d/thumbnail", centralPath, noBrand)
	admin.Get(centralPath+"?brand=-1").AssertProp("items.0.id", noBrand).AssertProp("items.0.thumbnail", thumb)
	admin.Get(thumb).AssertOK().AssertHeader("Content-Type", "image/png")
	admin.NewBrowser().ActingAs(&guest).Get(thumb).AssertForbidden()
	if _, err = db.Table("catalog_products").WhereEq("id", noBrand).Update(ctx, db.Values{"status": "draft"}); err != nil {
		t.Fatal(err)
	}
	admin.Get(thumb).AssertStatus(404)
	if err = db.Table("catalog_brands").Insert(admin.Context(), db.Values{"name": "Altro", "slug": "altro"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(admin.Context(), `INSERT INTO catalog_categories(id,name,slug) VALUES(801,'Altro','altro'),(911,'Polo','polo'),(912,'Sport','sport')`); err != nil {
		t.Fatal(err)
	}
	data := map[string]any{"id": id, "action": "import", "markup": 1001}
	admin.PostJSON(centralPath, data).AssertUnprocessable()
	data["markup"] = -101
	admin.PostJSON(centralPath, data).AssertUnprocessable()
	data["markup"] = 20
	const roles = "/admin/settings/roles"
	admin.PostJSON(roles, map[string]any{"name": "Solo prodotti", "permissions": []string{"products.import"}}).AssertRedirect(roles)
	roleID := catalogID(t, admin, "admin_roles", "name", "Solo prodotti")
	delegate := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &roleID
	}))
	operator := admin.NewBrowser().ActingAs(&delegate)
	operator.PostJSON(centralPath, data).AssertUnprocessable().AssertJSONPath("errors.id.0", catalogimport.ErrBrandPermission.Error())
	invalid := addProduct("invalid-model", brand)
	admin.PostJSON(centralPath, map[string]any{"id": invalid, "action": "import"}).AssertUnprocessable()
	admin.AssertDatabaseCount("catalog_central_brands", 0)
	admin.AssertDatabaseCount("catalog_brands", 1)
	admin.PostJSON(centralPath, data).AssertOK().AssertJSONPath("created", true)
	if _, err = db.Exec(admin.Context(), "INSERT INTO shop_resource_limits SELECT 'products',1,count(*),count(*),true,90 FROM catalog_products"); err != nil {
		t.Fatal(err)
	}
	admin.PostJSON(centralPath, data).AssertOK().AssertJSONPath("created", false)
	admin.PostJSON(centralPath, map[string]any{"id": second, "action": "import"}).AssertUnprocessable().AssertJSONPath("errors.id.0", "Limite prodotti del piano raggiunto. Elimina una scheda o richiedi più spazio per il catalogo.")
	if _, err = db.Exec(admin.Context(), "UPDATE shop_resource_limits SET capacity=NULL WHERE resource='products'"); err != nil {
		t.Fatal(err)
	}
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": "TEST-A", "price_cents": 1559, "status": "draft"})
	localBrand := catalogID(t, admin, "catalog_brands", "slug", "polo-club")
	admin.AssertDatabaseHas("catalog_brands", db.Values{"id": localBrand, "description": "Abbigliamento", "logo_key": "https://example.test/logo.png"})
	admin.AssertDatabaseHas("catalog_brands_translations", db.Values{"entity_id": localBrand, "description": "Clothing"})
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": "TEST-A", "brand_id": localBrand})
	if _, err = db.Table("catalog_brands").WhereEq("id", localBrand).Update(admin.Context(), db.Values{"name": "Nome locale"}); err != nil {
		t.Fatal(err)
	}
	operator.PostJSON(centralPath, map[string]any{"id": second, "action": "import"}).AssertOK()
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": "TEST-C", "brand_id": localBrand})
	admin.AssertDatabaseHas("catalog_brands", db.Values{"id": localBrand, "name": "Nome locale"})
	admin.AssertDatabaseCount("catalog_central_brands", 1)
	existing, err := db.Table("catalog_brands").InsertGetID(ctx, db.Values{"name": "ALTRO", "slug": "altro-centrale"})
	if err != nil {
		t.Fatal(err)
	}
	other := addProduct("TEST-D", existing)
	operator.PostJSON(centralPath, map[string]any{"id": other, "action": "import"}).AssertOK()
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": "TEST-D", "brand_id": catalogID(t, admin, "catalog_brands", "slug", "altro")})
	admin.AssertDatabaseCount("catalog_brands", 2)
	local := catalogID(t, admin, "catalog_products", "model", "TEST-A")
	admin.AssertDatabaseHas("catalog_product_categories", db.Values{"product_id": local, "category_id": 911})
	admin.AssertDatabaseHas("catalog_product_categories", db.Values{"product_id": local, "category_id": 912})
	admin.AssertDatabaseMissing("catalog_product_categories", db.Values{"product_id": local, "category_id": 801})
	admin.AssertDatabaseMissing("catalog_categories", db.Values{"slug": "golf"})
	admin.Get(centralPath).AssertProp("importStatus", "pending").AssertProp("items.0.id", variableID).AssertProp("items.0.local_id", 0)
	admin.Get(centralPath+"?status=imported").AssertProp("items.0.local_id", local)
	admin.PostJSON(centralPath, map[string]any{"id": variableID, "action": "import", "markup": -10}).AssertOK()
	admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": "FELPA-M", "price_cents": 1291})
	admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": "FELPA-L", "price_cents": 1620})
	data["action"] = "sync"
	data["prices"] = true
	data["markup"] = -20
	admin.PostJSON(centralPath, data).AssertOK()
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": "TEST-A", "price_cents": 1039})
	data["markup"] = 0
	admin.PostJSON(centralPath, data).AssertOK()
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": "TEST-A", "price_cents": 1299})
	admin.Get(centralPath).AssertProp("perPage", 100).AssertProp("pageSizes", []int{10, 25, 50, 100, 200, 500})
	admin.WithCookie("retepromo_admin_central_page_size", "20").Get(centralPath).AssertProp("perPage", 100)
	admin.Get(centralPath+"?per_page=20").AssertOK().AssertProp("perPage", 100)
	admin.Get(centralPath + "?per_page=501").AssertStatus(400)
	var cursor, firstPageID int64
	for i := 1; i <= 11; i++ {
		productID := addProduct(fmt.Sprintf("TEST-PAGE-%02d", i), brand)
		if i == 1 {
			firstPageID = productID
		}
		if i == 10 {
			cursor = productID
		}
	}
	filter := fmt.Sprintf("%s?brand=%d&q=TEST-PAGE", centralPath, brand)
	admin.Get(filter+"&per_page=10").AssertProp("perPage", 10).AssertProp("more", true).AssertProp("items.9.id", cursor)
	admin.Get(fmt.Sprintf("%s&after=%d", filter, cursor)).AssertProp("perPage", 10).AssertProp("more", false).AssertProp("items.0.model", "TEST-PAGE-11")
	admin.Get(filter+"&per_page=100").AssertProp("more", false).AssertProp("items.10.model", "TEST-PAGE-11")
	admin.Get(filter+"&per_page=200").AssertProp("perPage", 200)
	admin.Get(filter+"&per_page=500").AssertProp("perPage", 500)
	admin.Get(filter+"&per_page=20").AssertProp("perPage", 500).AssertPropCount("items", 11)
	admin.Get(filter+"&status=imported").AssertProp("perPage", 500)
	admin.PostJSON(centralPath, map[string]any{"id": firstPageID, "action": "import"}).AssertOK().AssertJSONPath("created", true)
	admin.Get(filter+"&per_page=10").AssertOK().AssertProp("importStatus", "pending").
		AssertProp("items.0.model", "TEST-PAGE-02").AssertProp("items.9.model", "TEST-PAGE-11").AssertProp("more", false)
	admin.Get(filter+"&status=imported").AssertOK().AssertProp("importStatus", "imported").
		AssertProp("items.0.id", firstPageID).AssertPropMissing("items.1").AssertProp("more", false)
	admin.Get(fmt.Sprintf("%s&status=imported&after=%d", filter, firstPageID)).AssertOK().AssertPropMissing("items.0").AssertProp("more", false)
	admin.Get(filter + "&per_page=999").AssertStatus(400)
	if _, err := db.Exec(admin.Context(), "UPDATE catalog_tax_settings SET price_mode='exclusive'"); err != nil {
		t.Fatal(err)
	}
	admin.Get(centralPath+"?status=imported&q=FELPA").AssertProp("centralMode", "inclusive").AssertProp("localMode", "exclusive").AssertProp("items.0.basis_points", 2200)
	admin.PostJSON(centralPath, map[string]any{"action": "sync", "id": variableID, "prices": true, "markup": -10}).AssertOK()
	admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": "FELPA-M", "price_cents": 1058})
	admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": "FELPA-L", "price_cents": 1328})
	svc.ModuleCentral = nil
	admin.PostJSON(centralPath, data).AssertStatus(404)
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": local, "model": "TEST-A"})
}

func TestCentralImportVariantPricesWithoutVAT(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	if _, err := db.Exec(ctx, "UPDATE catalog_tax_settings SET price_mode='exclusive'"); err != nil {
		t.Fatal(err)
	}
	product := catalogimport.CentralProduct{ID: 70, Currency: "EUR", PriceMode: "inclusive", TaxClass: catalogimport.CentralTaxClass{Name: "IVA 22% · IT", BasisPoints: 2200}, AxisKinds: []string{"color", "list"}, Item: catalogimport.Product{Translation: catalog.Translation{Name: "Cardigan"}, Model: "CMC-JE715F", Slug: "cardigan", Price: "0.00", MinimumQuantity: 1, Packs: 1, NamedAxes: []string{"Colore", "Taglia"}}}
	for i := range 18 {
		price := "22.85"
		if i >= 14 {
			price = "27.44"
		}
		product.Item.Variants = append(product.Item.Variants, catalogimport.Variant{SKU: fmt.Sprintf("CMC-%d", i), ValueNames: []string{fmt.Sprintf("Colore %d", i/6), fmt.Sprintf("Taglia %d", i%6)}, Price: price, Active: true})
	}
	id, created, err := product.Import(ctx)
	if err != nil || !created {
		t.Fatalf("importazione: %v", err)
	}
	for amount, want := range map[int64]int{1873: 14, 2249: 4} {
		count, err := db.Table("catalog_variants").WhereEq("product_id", id).WhereEq("price_cents", amount).Count(ctx)
		if err != nil || int(count) != want {
			t.Fatalf("%d centesimi: %d varianti, attese %d (%v)", amount, count, want, err)
		}
	}
	if product.Item.Variants[0].Price != "22.85" {
		t.Fatal("prezzo sorgente modificato")
	}
}

func TestCentralImportRequiresMatchingLocalTaxClass(t *testing.T) {
	root := os.Getenv("CENTRAL_TEST_ROOT")
	if root == "" {
		t.Skip("run scripts/test-central-module.sh")
	}
	central := tests.New(t)
	tenant := labShop(t, 3)
	admin := tests.AdminOnSharedDatabase(t, tenant, laraveltest.Env(map[string]string{"MANAGED_SHOP": "tenant", "SHOP_ALLOWED_MODULES": shopmodules.CentralCatalog, shopmodules.RootEnv: root}))
	services.From(admin.Context()).Central = &services.CentralCatalog{Context: func(context.Context) context.Context { return central.Context() }}
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	ctx := central.Context()
	local := admin.Context()
	const name = "IVA speciale"
	add := func(ctx context.Context, table string, values db.Values) int64 {
		t.Helper()
		id, err := db.Table(table).InsertGetID(ctx, values)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	update := func(table string, id int64, values db.Values) {
		t.Helper()
		if _, err := db.Table(table).WhereEq("id", id).Update(local, values); err != nil {
			t.Fatal(err)
		}
	}
	rate := add(ctx, "catalog_tax_rates", db.Values{"name": "Centrale", "basis_points": 750})
	class := add(ctx, "catalog_tax_classes", db.Values{"name": name, "rate_id": rate})
	brand := add(ctx, "catalog_brands", db.Values{"name": "Test IVA", "slug": "test-iva"})
	product := add(ctx, "catalog_products", db.Values{"model": "TEST-IVA", "name": "Test IVA", "slug": "test-iva", "brand_id": brand, "status": "published", "tax_class_id": class, "price_cents": 1200, "created_at": time.Now(), "updated_at": time.Now()})
	data := map[string]any{"action": "import", "id": product}
	blocked := func() {
		t.Helper()
		admin.PostJSON(centralPath, data).AssertUnprocessable().AssertJSONPath("errors.tax_class_id.0", "Prodotto non importato. In Impostazioni → Fiscalità verifica che ci sia una sola classe attiva «IVA speciale» con aliquota attiva del 7,50%. Configurala e riprova.")
		admin.AssertDatabaseMissing("catalog_products", db.Values{"model": "TEST-IVA"})
		admin.AssertDatabaseMissing("catalog_brands", db.Values{"slug": "test-iva"})
		admin.AssertDatabaseCount("catalog_central_links", 0)
	}
	blocked()
	localRate := add(local, "catalog_tax_rates", db.Values{"name": "Locale", "basis_points": 750})
	other := add(local, "catalog_tax_classes", db.Values{"name": "Altro nome", "rate_id": localRate})
	blocked()
	localClass := add(local, "catalog_tax_classes", db.Values{"name": name, "rate_id": localRate})
	if localClass == class {
		t.Fatal("expected independent tax class IDs")
	}
	update("catalog_tax_rates", localRate, db.Values{"basis_points": 751})
	blocked()
	update("catalog_tax_rates", localRate, db.Values{"basis_points": 750, "active": false})
	blocked()
	update("catalog_tax_rates", localRate, db.Values{"active": true})
	update("catalog_tax_classes", localClass, db.Values{"active": false})
	blocked()
	update("catalog_tax_classes", localClass, db.Values{"active": true})
	update("catalog_tax_classes", other, db.Values{"name": "IVA SPECIALE"})
	blocked()
	update("catalog_tax_classes", other, db.Values{"name": "Altro nome"})
	update("catalog_tax_settings", 1, db.Values{"currency": "USD", "price_mode": "exclusive"})
	admin.PostJSON(centralPath, data).AssertUnprocessable().AssertJSONPath("errors.currency.0", "La valuta del catalogo centrale (EUR) è diversa da quella del negozio (USD). Non è prevista la conversione valutaria.")
	update("catalog_tax_settings", 1, db.Values{"currency": "EUR"})
	admin.PostJSON(centralPath, data).AssertOK().AssertJSONPath("created", true)
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": "TEST-IVA", "status": "draft", "tax_class_id": localClass, "price_cents": 1116})
	id := catalogID(t, admin, "catalog_products", "model", "TEST-IVA")
	update("catalog_products", id, db.Values{"tax_class_id": nil})
	admin.PostJSON(centralPath, data).AssertOK().AssertJSONPath("created", false)
	syncPrices := map[string]any{"id": product, "action": "sync", "prices": true, "markup": 10}
	admin.PostJSON(centralPath, syncPrices).AssertUnprocessable().AssertJSONPath("errors.tax_class_id.0", "Prezzi non sincronizzati. Assegna al prodotto una classe IVA attiva con la stessa aliquota del centrale.")
	admin.PostJSON(centralPath, map[string]any{"id": product, "action": "sync", "stock": true}).AssertOK()
	update("catalog_tax_settings", 1, db.Values{"price_mode": "inclusive"})
	admin.PostJSON(centralPath, syncPrices).AssertOK()
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": id, "tax_class_id": nil, "price_cents": 1320})
	update("catalog_products", id, db.Values{"tax_class_id": localClass})
	if _, err := db.Exec(ctx, "UPDATE catalog_tax_settings SET price_mode='exclusive'"); err != nil {
		t.Fatal(err)
	}
	admin.PostJSON(centralPath, syncPrices).AssertOK()
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": id, "price_cents": 1419})
}

func TestCentralImportPageLimitAcrossNodes(t *testing.T) {
	central := tests.New(t)
	tax := catalogID(t, central, "catalog_tax_classes", "name", "IVA 22% · IT")
	if _, err := db.Exec(central.Context(), `INSERT INTO catalog_products (name,model,slug,status,tax_class_id,price_cents)
		SELECT 'Polo', 'TEST-' || i, 'test-' || i, 'published', ?, 1200 FROM generate_series(1,501) AS i`, tax); err != nil {
		t.Fatal(err)
	}
	source := &services.CentralCatalog{Context: func(context.Context) context.Context { return central.Context() }}
	dir, err := os.MkdirTemp("/tmp", "cat")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	socket := filepath.Join(dir, "catalog.sock")
	stop, err := source.ListenFeed(socket)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	shop := tests.New(t)
	svc := services.From(shop.Context())
	svc.Managed = true
	svc.ModuleCentral = new(shopmodules.CentralClient)
	svc.Central = &services.CentralCatalog{Upstream: services.RemoteCatalog(socket)}
	handler := svc.CatalogHandler(func(context.Context) context.Context { return shop.Context() })
	page := func(after int64) services.CentralOffers {
		t.Helper()
		rec := httptest.NewRecorder()
		body := fmt.Sprintf(`{"Action":"offers","Status":"pending","PerPage":500,"After":%d}`, after)
		handler.ServeHTTP(rec, httptest.NewRequest("POST", "/", strings.NewReader(body)))
		var offers services.CentralOffers
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &offers) != nil {
			t.Fatalf("catalog HTTP %d: %s", rec.Code, rec.Body.String())
		}
		return offers
	}
	first := page(0)
	if len(first.Items) != 500 || !first.More || first.Items[499].Model != "TEST-500" {
		t.Fatalf("first page: %d items, more=%t", len(first.Items), first.More)
	}
	last := page(first.Items[499].ID)
	if len(last.Items) != 1 || last.More || last.Items[0].Model != "TEST-501" {
		t.Fatalf("last page: %d items, more=%t", len(last.Items), last.More)
	}
	for _, endpoint := range []http.Handler{handler, source.PublicFeed()} {
		rec := httptest.NewRecorder()
		endpoint.ServeHTTP(rec, httptest.NewRequest("POST", "/", strings.NewReader(`{"Action":"offers","Status":"pending","PerPage":501}`)))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("page size 501: HTTP %d", rec.Code)
		}
	}
	t.Run("ImportFullPage", func(t *testing.T) {
		if os.Getenv("CENTRAL_TEST_FULL_PAGE") != "1" {
			t.Skip("run CENTRAL_TEST_FULL_PAGE=1 bash scripts/test-central-module.sh")
		}
		tenant := labShop(t, 5)
		admin := tests.AdminOnSharedDatabase(t, tenant, laraveltest.Env(map[string]string{
			"MANAGED_SHOP": "tenant", "SHOP_ALLOWED_MODULES": shopmodules.CentralCatalog, shopmodules.RootEnv: os.Getenv("CENTRAL_TEST_ROOT"),
		}))
		services.From(admin.Context()).Central = svc.Central
		owner := admin.Create(factories.User.State(factories.Admin))
		admin = admin.ActingAs(&owner)
		admin.Get(centralPath+"?per_page=500").AssertOK().AssertPropCount("items", 500).AssertProp("more", true)
		start := time.Now()
		for _, row := range first.Items {
			admin.PostJSON(centralPath, map[string]any{"action": "import", "id": row.ID}).AssertOK().AssertJSONPath("created", true)
		}
		t.Logf("500 sequential imports: %s", time.Since(start))
		count, err := db.Table("catalog_products").WhereEq("status", "draft").Count(admin.Context())
		if err != nil || count != 500 {
			t.Fatalf("drafts: %d, error: %v", count, err)
		}
		admin.Get(centralPath).AssertPropCount("items", 1).AssertProp("items.0.model", "TEST-501")
		admin.Get(centralPath+"?status=imported").AssertPropCount("items", 500).AssertProp("more", false)
	})
}

func TestCentralImportSearchMatchesLiteralNamesAndModels(t *testing.T) {
	central := tests.New(t)
	ctx := central.Context()
	tax := catalogID(t, central, "catalog_tax_classes", "name", "IVA 22% · IT")
	if _, err := db.Exec(ctx, `INSERT INTO catalog_products (name,model,slug,status,tax_class_id) VALUES
 ('Polo! 50%', 'ART_A', 'polo-a','published',?),
 ('Polo 500', 'ARTXA', 'polo-xa','published',?),
 ('Polo! 50%', 'ART_B', 'polo-b','draft',?)`, tax, tax, tax); err != nil {
		t.Fatal(err)
	}
	tenant := tests.New(t)
	svc := services.From(tenant.Context())
	svc.Managed = true
	svc.ModuleCentral = new(shopmodules.CentralClient)
	svc.Central = &services.CentralCatalog{Context: func(context.Context) context.Context { return ctx }}
	for _, search := range []string{"polo!", "50%", "art_"} {
		page, err := svc.Offers(tenant.Context(), search, "pending", 0, 0, 10)
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Items) != 1 || page.Items[0].Model != "ART_A" {
			t.Errorf("%q: %#v", search, page.Items)
		}
	}
}
