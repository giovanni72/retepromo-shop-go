package feature_test

import (
	"slices"
	"testing"

	"go.laravel.com/db"

	"app/internal/shopmodules"
	"app/services"
	"app/tests"
)

func TestAIStoreVocabulary(t *testing.T) {
	shop := tests.New(t)
	ctx := shop.Context()
	services.From(ctx).AISearch = true
	tax := catalogID(t, shop, "catalog_tax_classes", "name", "IVA 22% · IT")
	for i, statement := range []string{
		`INSERT INTO catalog_products(name,model,slug,tax_class_id,price_cents,stock,status,created_at,updated_at)
 SELECT CASE n WHEN 200 THEN 'Borraccia stellare' WHEN 201 THEN 'Segretissima borraccia' ELSE 'Catalogo' END,'TEST-'||n,'prova-'||n,?,100,1,CASE WHEN n=201 THEN 'draft' ELSE 'published' END,now(),now() FROM generate_series(1,400) n`,
		`INSERT INTO catalog_products_translations(entity_id,locale,name) SELECT id,'en','Stellar flask' FROM catalog_products WHERE model='TEST-200'`,
		`INSERT INTO catalog_brands(name,slug) SELECT CASE WHEN n=1100 THEN 'Blue Moon' ELSE 'Marca '||n END,'marca-'||n FROM generate_series(1,1100) n`,
	} {
		var params []any
		if i == 0 {
			params = []any{tax}
		}
		if _, err := db.Exec(ctx, statement, params...); err != nil {
			t.Fatal(err)
		}
	}
	get := func(q, locale string) shopmodules.SearchInput {
		return shop.PostJSON("/ai-search", map[string]string{"q": q, "locale": locale}).AssertOK().JSON[struct {
			Input shopmodules.SearchInput `json:"input"`
		}]().Input
	}
	in := get("Cerco borracce Blue Moon", "it")
	if !slices.Contains(in.Terms, "borraccia") || slices.Contains(in.Terms, "segretissima") || !slices.Contains(in.Brands, "Blue Moon") {
		t.Fatal(in)
	}
	if in = get("flask", "en"); !slices.Contains(in.Terms, "flask") || slices.Contains(in.Terms, "borraccia") {
		t.Fatal(in)
	}
	if in = get("biro", "it"); !slices.Contains(in.Terms, "borraccia") || slices.Contains(in.Terms, "segretissima") || slices.Contains(in.Terms, "biro") {
		t.Fatal("a miss should include older public families only", in)
	}
	if in = get("biro", "en"); !slices.Contains(in.Terms, "stellar") || slices.Contains(in.Terms, "borraccia") {
		t.Fatal("expected public families in the selected language", in)
	}
	if _, err := db.Exec(ctx, "UPDATE catalog_products SET status='draft' WHERE model='TEST-200'"); err != nil {
		t.Fatal(err)
	}
	if in = get("flask", "en"); slices.Contains(in.Terms, "flask") {
		t.Fatal(in)
	}
}

func TestAIStoreSearchQuota(t *testing.T) {
	shop := tests.New(t)
	services.From(shop.Context()).AISearch = true
	data := map[string]any{"q": "magliette", "locale": "it"}
	for _, ip := range []string{"192.0.2.1", "2001:db8:20:1::1"} {
		for range 12 {
			shop.WithIP(ip).PostJSON("/ai-search", data).AssertOK()
		}
		shop.NewBrowser().WithIP(ip).PostJSON("/ai-search", data).AssertStatus(429)
	}
	shop.WithIP("192.0.2.2").PostJSON("/ai-search", data).AssertOK()
	shop.WithIP("2001:db8:20:1::2").PostJSON("/ai-search", data).AssertStatus(429)
	shop.WithIP("2001:db8:20:2::1").PostJSON("/ai-search", data).AssertOK()
}
