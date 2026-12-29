package feature_test

import (
	"context"
	"slices"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/internal/shopmodules"
	"app/internal/shops"
	"app/services"
	"app/tests"
)

func catalogOperatorClient(shop *laraveltest.Client) *laraveltest.Client {
	return shop.WithContext(func(ctx context.Context) context.Context {
		return shops.WithCatalogOperator(ctx, shops.CatalogOperator{Name: "Operatore", Panel: "https://admin.example.test/admin", CanEdit: true})
	})
}

func TestCommercialConversation(t *testing.T) {
	shop := tests.New(t)
	body := map[string]any{"locale": "it", "message": "Consigliami dei gadget con logo"}
	shop.PostJSON(shops.ConversationPath, body).AssertStatus(404)
	shop.PostJSON("/assistant/recommendations", map[string]any{"conversation": body}).AssertStatus(404)
	shop = catalogOperatorClient(shop)
	forged := map[string]any{"locale": "it", "message": "Gadget", "catalogue": []string{"Fake"}}
	shop.PostJSON(shops.ConversationPath, forged).AssertStatus(422)
	shop.PostJSON("/assistant/recommendations", map[string]any{"conversation": forged}).AssertStatus(422)
	shop.PostJSON("/assistant/recommendations", map[string]any{"conversation": body, "families": "A|B|C|D|E"}).AssertStatus(422)
	shop.PostJSON("/assistant/recommendations", map[string]any{"conversation": body, "color": "not-a-color"}).AssertStatus(422)
	shop.PostJSON("/assistant/recommendations", map[string]any{"conversation": body, "omit": []string{"not a slug"}}).AssertStatus(422)
	shop.PostJSON("/assistant/recommendations", map[string]any{"conversation": body, "omit": slices.Repeat([]string{"valid"}, 19)}).AssertStatus(422)
	shop.PostJSON(shops.ConversationPath, map[string]string{"locale": "it"}).AssertStatus(422)
	shop.PostJSON(shops.ConversationPath, map[string]string{"locale": "zzzz", "message": "ciao"}).AssertStatus(422)
	body["history"] = []shopmodules.Exchange{{Customer: "per la fiera"}}
	shop.PostJSON(shops.ConversationPath, body).AssertStatus(422)
	body["history"] = []shopmodules.Exchange{{Customer: "per la fiera", Answer: "Quanti pezzi?"}}
	body["model"] = "non-ammesso"
	body["scope"] = "@catalog"
	data := shop.PostJSON(shops.ConversationPath, body).AssertOK().JSON[struct {
		Conversation shopmodules.ConversationInput `json:"conversation"`
		Model        string                        `json:"model"`
		Scope        string                        `json:"scope"`
	}]()
	if data.Model != "" || data.Scope != "" || len(data.Conversation.History) != 1 || data.Conversation.History[0].Customer != "per la fiera" {
		t.Fatal(data)
	}
}

func TestCommercialProposals(t *testing.T) {
	shop, admin := configuredClients(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	id := createPrintProduct(t, shop, admin, 21)
	ctx := shop.Context()
	shop = catalogOperatorClient(shop)
	cat, err := db.Table("catalog_categories").InsertGetID(ctx, db.Values{"name": "Maglie", "slug": "maglie", "active": true})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Table("catalog_product_categories").Insert(ctx, db.Values{"category_id": cat, "product_id": id}); err != nil {
		t.Fatal(err)
	}
	ask := func(text string) []catalogueHit {
		t.Helper()
		request := map[string]any{"conversation": shopmodules.ConversationInput{Locale: "it", Message: text}, "country": "IT", "families": "Borracce"}
		return shop.PostJSON("/assistant/recommendations", request).AssertOK().JSON[struct {
			Items []catalogueHit `json:"items"`
		}]().Items
	}
	hits := ask("10 maglie neutre, budget totale 100 euro")
	if len(hits) != 1 || hits[0].Estimate.Gross != 10000 || hits[0].Estimate.SKU != "MAGLIA-L" || hits[0].Estimate.VariantLabel != "L · Blu" {
		t.Fatal(hits)
	}
	checkRemoQuote(t, shop, hits[0])
	other := shop.PostJSON("/assistant/recommendations", map[string]any{
		"conversation": shopmodules.ConversationInput{Locale: "it", Message: "10 maglie per una fiera, 12 euro ciascuna e 100 euro in tutto"},
		"omit":         []string{hits[0].Slug}, "country": "IT",
	}).AssertOK().JSON[struct {
		Items    []catalogueHit   `json:"items"`
		Limits   map[string]int64 `json:"limits"`
		Occasion string           `json:"occasion"`
	}]()
	if len(other.Items) != 0 || other.Occasion != "event" || other.Limits["unit"] != 1200 || other.Limits["total"] != 10000 {
		t.Fatal(other)
	}
	if medium := ask("10 maglie taglia M"); len(medium) != 1 || medium[0].Estimate.SKU != "MAGLIA-M" || medium[0].Estimate.Gross != 12000 {
		t.Fatal("wrong size or price", medium)
	}
	for _, q := range []string{"10 maglie a 9,99 euro ciascuna", "22 maglie", "10 maglie con logo", "11 maglie", "10 maglie spedizione inclusa", "Maglie entro 120 euro"} {
		if got := ask(q); len(got) != 0 {
			t.Errorf("%s: %+v", q, got)
		}
	}
	gift, err := db.Table("catalog_categories").InsertGetID(ctx, db.Values{"name": "Shopper", "slug": "shopper", "active": true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO catalog_products(name,model,slug,tax_class_id,price_cents,stock,status,created_at,updated_at)
 SELECT 'Shopper in cotone','GIFT-1','shopper-cotone',tax_class_id,80,40,'published',now(),now() FROM catalog_products WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	if err := db.Table("catalog_product_categories").Insert(ctx, db.Values{"category_id": gift, "product_id": catalogID(t, shop, "catalog_products", "slug", "shopper-cotone")}); err != nil {
		t.Fatal(err)
	}
	if got := ask("Gadget per una fiera, 20 pezzi entro 1 euro al pezzo"); len(got) != 1 || got[0].Estimate.SKU != "GIFT-1" {
		t.Fatal("missing verified alternative", got)
	}
	if got := ask("Gadget per una fiera, 20 pezzi entro 1 euro al pezzo. Niente shopper."); len(got) > 0 {
		t.Fatal("excluded gift", got)
	}
	if _, err := db.Table("catalog_products").WhereEq("id", id).Update(ctx, db.Values{"status": "draft"}); err != nil {
		t.Fatal(err)
	}
	if got := ask("10 maglie"); len(got) > 0 {
		t.Fatal("draft product returned")
	}
}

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
