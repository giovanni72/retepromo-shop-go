package feature_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/database/factories"
	"app/internal/shops"
	"app/services"
	"app/support/catalog"
	"app/tests"
)

func TestStandardHeaderMatchesSuggestionsVariantsAndCodes(t *testing.T) {
	shop := tests.New(t)
	ctx := shop.Context()
	services.From(ctx).AISearch = false
	fixture, err := os.ReadFile("../fixtures/header-search.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, string(fixture)); err != nil {
		t.Fatal(err)
	}
	shop.Get("/ai-search").AssertNotFound()
	for _, tc := range []struct {
		q      string
		total  int
		prefix string
	}{
		{"borracce", 288, "B"}, {"borraccia acciaio", 144, "BT-"}, {"acciaio borraccia", 144, "BT-"},
		{"boraccia acciaio", 144, "BT-"}, {"custodia per borraccia", 144, "CU-"}, {"borracce blu disponibili", 72, "BT-"}, {"borraccia termica 500ml", 144, "BT-"}, {"borraccia alluminio 750 ml", 144, "BS-"},
		{"magliette rosse", 144, "TS-"}, {"rosse magliette", 144, "TS-"}, {"magliete", 144, "TS-"}, {"tshirt", 144, "TS-"},
		{"t-shirt 180 g", 144, "TS-"}, {"penne", 144, "PN-"}, {"felpa Russell", 72, "FE-"}, {"shopper cotone naturale", 144, "SH-"},
		{"zaino porta pc", 144, "ZA-"}, {"powerbank", 144, "PB-"}, {"pen drive", 144, "US-"}, {"BT-1", 70, "BT-1"}, {"BT1", 70, "BT-1"},
		{"TS-3-802-806", 1, "TS-3"}, {"felpe blu XL disponibili", 0, ""}, {"felpe blu taglia L disponibili", 72, "FE-"},
		{"TS-3-801-806 disponibili", 0, ""}, {"TS-3-802-806 blu", 0, ""}, {"TS-3-802-806 taglia XL", 0, ""},
		{"TS3802806 rosso M disponibili", 1, "TS-3"}, {"BT1 blu", 70, "BT-1"},
		{"Abbigliamento XL", 288, ""}, {"felpa 2XL", 0, ""},
		{"abbigliamento rosso", 288, ""}, {"inesistentexyz", 0, ""},
	} {
		t.Run(tc.q, func(t *testing.T) {
			term := url.QueryEscape(tc.q)
			page := shop.Get("/search?header=true&q="+term).AssertOK().AssertPropMissing("aiSearch").AssertProp("products.total", tc.total)
			panel := shop.GetJSON("/search-suggestions?panel=true&q="+term).AssertOK().AssertJSONPath("total", tc.total).AssertJSONCount("products", min(tc.total, 5))
			if tc.total > 0 {
				model := page.Prop[string]("products.data.0.model")
				if !strings.HasPrefix(model, tc.prefix) {
					t.Errorf("got %s expected prefix %s", model, tc.prefix)
				}
				panel.AssertJSONPath("products.0.model", model)
				if tc.prefix == "BT-1" && model != "BT-1" {
					t.Errorf("exact reference ranked behind %s", model)
				}
			}
		})
	}
	shop.GetJSON("/search-suggestions?panel=true&q=magliete").AssertJSONPath("correction", "t-shirt").AssertJSONPath("categories.0.slug", "abbigliamento").AssertJSONPath("categories.0.total", 144).AssertJSONCount("products.0.colors", 4)
	page := shop.Get("/search?header=true&q=felpe+blu+taglia+L+disponibili").AssertProp("filters.size", "L").AssertProp("filters.available", true).AssertProp("filters.color", "blue")
	shop.Get(page.Prop[string]("products.next_page_url")).AssertProp("products.total", 72).AssertProp("filters.size", "L")
	shop.Get("/search?header=true&q=felpe+XL+disponibili").AssertProp("products.total", 144).AssertProp("products.data.0.color_count", 3).AssertProp("colors", []string{"white", "black", "red"})
	shop.GetJSON("/search-suggestions?panel=true&q=felpe+XL+disponibili").AssertJSONCount("products.0.colors", 3)
	shop.Get("/search?header=true&q=felpa+2XL").AssertProp("filters.size", "2XL")
	shop.Get("/products?size=impossible").AssertBadRequest()
}

func TestHeaderSynonymsCombineDifferentSupplierNames(t *testing.T) {
	shop := tests.New(t)
	if _, err := db.Exec(shop.Context(), `INSERT INTO catalog_products(name,model,slug,tax_class_id,status) VALUES
	('T-shirt leggera','TS1','leggera',1,'published'),
	('Maglietta basic','TS2','basic',1,'published'),
	('Tshirt sportiva','TS3','sportiva',1,'published')`); err != nil {
		t.Fatal(err)
	}
	for _, term := range []string{"magliette", "maglietta", "t-shirt", "tshirt", "magliete"} {
		shop.Get("/search?header=true&q="+term).AssertProp("products.total", 3)
		shop.GetJSON("/search-suggestions?panel=true&q="+term).AssertJSONPath("total", 3)
	}
	shop.Get("/products?q=maglietta").AssertProp("products.total", 1)
}

func TestHeaderCategoriesIncludeNestedProductsOnlyOnce(t *testing.T) {
	shop := tests.New(t)
	if _, err := db.Exec(shop.Context(), `
INSERT INTO catalog_categories(id,name,slug,parent_id) VALUES (701,'Mare','mare',null),(702,'Spiaggia','spiaggia',701);
INSERT INTO catalog_products(id,name,model,slug,tax_class_id,status) VALUES
(701,'Telo A','A','telo-a',1,'published'),(702,'Telo B','B','telo-b',1,'published'),
(703,'Telo C','C','telo-c',1,'published'),(704,'Telo D','D','telo-d',1,'draft');
INSERT INTO catalog_product_categories(product_id,category_id) VALUES
(701,701),(702,702),(703,701),(703,702),(704,701);`); err != nil {
		t.Fatal(err)
	}
	shop.Get("/catalog/mare?q=telo").AssertProp("products.total", 3)
	shop.GetJSON("/search-suggestions?panel=true&q=telo").AssertOK().AssertJSONPath("total", 3).
		AssertJSONPath("categories.0.slug", "mare").AssertJSONPath("categories.0.total", 3).
		AssertJSONPath("categories.1.slug", "spiaggia").AssertJSONPath("categories.1.total", 2)
	shop.GetJSON("/search-suggestions?panel=true&q=telo+spiaggia").AssertOK().AssertJSONCount("categories", 1).AssertJSONPath("categories.0.slug", "spiaggia")
}

func TestHeaderExactModelPrecedesSynonymsAndMeasuresHaveBoundaries(t *testing.T) {
	shop := tests.New(t)
	if _, err := db.Exec(shop.Context(), `INSERT INTO catalog_products(name,model,slug,tax_class_id,status) VALUES
	('Telo 40 × 60 cm','MAGLIETTE','telo',1,'published'),
	('Telo 140x60cm','GRANDE','grande',1,'published'),
	('T-shirt','TS','maglia',1,'published'),
	('Borraccia 0,5 l','PICCOLA','piccola',1,'published'),
	('Borraccia 5 l','GRANDE5','grande5',1,'published')`); err != nil {
		t.Fatal(err)
	}
	for _, term := range []string{"magliette", "telo 40x60cm", "40 x 60 cm telo"} {
		shop.Get("/search?header=true&q="+url.QueryEscape(term)).AssertProp("products.data.0.model", "MAGLIETTE").AssertProp("products.total", 1)
	}
	shop.Get("/search?header=true&q=borraccia+5+l").AssertProp("products.total", 1).AssertProp("products.data.0.model", "GRANDE5")
	shop.Get("/search?header=true&q=borraccia+0.5l").AssertProp("products.total", 1).AssertProp("products.data.0.model", "PICCOLA")
}

const dictionaryURL = "/admin/settings/search"

func TestSearchDictionaryManagementAndTenantOverrides(t *testing.T) {
	tenant := tests.New(t)
	svc := services.From(tenant.Context())
	svc.Managed = true
	canceled, cancel := context.WithCancel(tenant.Context())
	cancel()
	if _, offline := svc.SharedSearchAliases(canceled); offline {
		t.Fatal("canceled request marked the central dictionary offline")
	}
	change := func(entries ...catalog.SearchAlias) map[string]any {
		return map[string]any{"revision": 0, "entries": entries}
	}
	t.Run("publish", func(t *testing.T) {
		central := tests.NewAdmin(t)
		central.Get(dictionaryURL).AssertRedirect("/admin/login")
		ordinary := central.Create(factories.User)
		central.ActingAs(&ordinary).PutJSON(dictionaryURL, map[string]any{}).AssertForbidden()
		owner := central.Create(factories.User.State(factories.Admin))
		admin := central.ActingAs(&owner)
		services.From(central.Context()).Network = &shops.Network{}
		admin.Get(dictionaryURL).AssertInertia("Admin/Settings/Search").AssertProp("revision", 0).AssertProp("central", true)
		admin.Get(dictionaryURL + "?store=outsider").AssertNotFound()
		alias := catalog.SearchAlias{Alias: " Biro ", Term: "Penna"}
		admin.PutJSON(dictionaryURL, change(alias, alias)).AssertUnprocessable()
		admin.PutJSON(dictionaryURL, change(alias, catalog.SearchAlias{Alias: "penna", Term: "biro"})).AssertUnprocessable()
		admin.PutJSON(dictionaryURL, change(catalog.SearchAlias{Alias: "%_.*", Term: "tazza"})).AssertUnprocessable()
		admin.PutJSON(dictionaryURL, change(alias)).AssertRedirect(dictionaryURL)
		admin.PutJSON(dictionaryURL, change(alias)).AssertUnprocessable()
		admin.Get(dictionaryURL).AssertProp("entries.0.alias", "biro").AssertProp("revision", 1)
		central.AssertDatabaseHas("operation_events", db.Values{"resource": "store_search_dictionary", "administrator_id": owner.ID})
		source := &services.CentralCatalog{Context: func(context.Context) context.Context { return central.Context() }}
		svc.Central = source
		for _, handler := range []http.Handler{source.PublicFeed(), svc.CatalogHandler(func(context.Context) context.Context { return tenant.Context() })} {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest("POST", "/", strings.NewReader(`{"Action":"search_aliases"}`)))
			var list []catalog.SearchAlias
			if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &list) != nil || len(list) != 1 || list[0].Alias != "biro" {
				t.Fatalf("invalid search dictionary %d %v", rec.Code, list)
			}
		}
		if _, err := db.Exec(tenant.Context(), `INSERT INTO catalog_products(name,model,slug,tax_class_id,status) VALUES ('Penna','P','penna',1,'published'),('Tazza','T','tazza',1,'published'),('Privato','BIRO','private',1,'draft')`); err != nil {
			t.Fatal(err)
		}
		tenant.Get("/search?header=true&q=biro").AssertProp("products.data.0.model", "P")
		admin.Get(dictionaryURL).AssertProp("entries.0.term", "penna")
	})
	svc.Central = nil
	local := tests.AdminOnSharedDatabase(t, tenant)
	localOwner := local.Create(factories.User.State(factories.Admin))
	local = local.ActingAs(&localOwner)
	local.Get(dictionaryURL + "?store=outsider").AssertNotFound()
	local.PutJSON(dictionaryURL, change(catalog.SearchAlias{Alias: "biro", Term: "tazza"})).AssertRedirect(dictionaryURL)
	tenant.Get("/search?header=true&q=biro").AssertProp("products.data.0.model", "T")
}

func TestHeaderSearchMissStatsCountOnlyExplicitEmptySearches(t *testing.T) {
	shop := tests.New(t)
	shop.GetJSON("/search-suggestions?panel=true&q=assente").AssertOK()
	shop.Get("/search/assente").AssertOK()
	for _, term := range []string{"Assente", "ASSENTE", "test@invalid.example", "333 123 4567", "３３３ １２３ ４５６７"} {
		shop.Get("/search?header=true&q="+url.QueryEscape(term)).AssertProp("products.total", 0)
	}
	shop.Get("/search/ASSENTE").AssertOK()
	shop.AssertDatabaseCount("store_search_misses", 1).AssertDatabaseHas("store_search_misses", db.Values{"term": "assente", "hits": 2})
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin.ActingAs(&owner).Get(dictionaryURL).AssertProp("misses.0.term", "assente").AssertProp("misses.0.hits", 2)
	shop.Travel(31 * 24 * time.Hour).Get("/search?header=true&q=altro").AssertOK()
	shop.AssertDatabaseCount("store_search_misses", 1).AssertDatabaseHas("store_search_misses", db.Values{"term": "altro"})
}

func TestHeaderFallsBackWhenWordsBelongToTheProduct(t *testing.T) {
	shop := tests.New(t)
	if _, err := db.Exec(shop.Context(), `
INSERT INTO catalog_categories(id,name,slug) VALUES (901,'Estate','estate'),(902,'Sport','sport');
INSERT INTO catalog_brands(id,name,slug) VALUES (901,'Natura','natura');
INSERT INTO catalog_products(id,name,model,slug,brand_id,tax_class_id,status) VALUES
(901,'Penna rossa','PE','pe',NULL,1,'published'),
(902,'Borraccia estate','BO','bo',NULL,1,'published'),
(903,'Telo mare','TE','te',NULL,1,'published'),
(904,'Shopper natura','SH','sh',NULL,1,'published'),
(905,'Borraccia termica','JE180','je',NULL,1,'published'),
(906,'Tappetino mouse ergonomico','TM','tm',NULL,1,'published'),
(907,'Zaino trekking','ZT 9','zt',NULL,1,'published'),
(908,'Flessometro 3 m','FL','fl',NULL,1,'published'),
(909,'Scatola 10 x 20 x 30 cm','SC','sc',NULL,1,'published'),
(910,'Scatola 10 x 20 x 40 cm','SD','sd',NULL,1,'published'),
(911,'Racchetta','RA','ra',NULL,1,'published'),
(912,'Lampada tavolo','LA','la',NULL,1,'published'),
(913,'Penna Natura','PN','pn',901,1,'published');
INSERT INTO catalog_product_categories(product_id,category_id) VALUES (903,901),(911,902);
INSERT INTO catalog_options(id,name,kind) VALUES (901,'Taglia','list');
INSERT INTO catalog_option_values(id,option_id,name) VALUES (901,901,'L');
INSERT INTO catalog_product_options(product_id,option_id,position) VALUES (912,901,1);
INSERT INTO catalog_variants(product_id,sku,value_ids,price_cents,stock,active) VALUES (912,'LUX-77','[901]',100,5,true);`); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ q, model string }{
		{"penna rossa", "PE"}, {"borraccia estate", "BO"}, {"shopper natura", "SH"}, {"penna natura", "PN"},
		{"borraccia ter", "JE180"}, {"tappetino mou", "TM"}, {"tappetino mouse erg", "TM"},
		{"borraccia termica JE180", "JE180"}, {"borraccia JE180", "JE180"}, {"zaino trekking ZT 9", "ZT 9"}, {"lampada LUX-77", "LA"},
		{"flessometro 3 m", "FL"}, {"flessometro 3m", "FL"},
		{"scatola 10 x 20 x 30 cm", "SC"}, {"scatola 10x20x30", "SC"}, {"scatola 10×20×30cm", "SC"},
		{"sport", "RA"},
	} {
		t.Run(tc.q, func(t *testing.T) {
			term := url.QueryEscape(tc.q)
			shop.Get("/search?header=true&q="+term).AssertOK().AssertProp("products.total", 1).AssertProp("products.data.0.model", tc.model)
			shop.GetJSON("/search-suggestions?panel=true&q="+term).AssertJSONPath("total", 1).AssertJSONPath("products.0.model", tc.model)
		})
	}
	shop.Get("/search?header=true&q=zaino+sport").AssertProp("products.total", 0)
}
