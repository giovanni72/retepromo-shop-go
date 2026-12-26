package shopmodules

import "testing"

func TestAdminProductPlanRespectsExplicitStatus(t *testing.T) {
	p := ProductPlan{Tool: "search_products", Status: "published", Query: "borsa"}
	for q, status := range map[string]string{"Cerca borse": "", "Borse non pubblicate": "draft", "Borse attive": "published", "Bozze senza foto": "draft"} {
		if p.Grounded(q).Status != status {
			t.Fatal(q)
		}
	}
	if got := p.Grounded("Mostrami i prodotti senza immagine"); got != (ProductPlan{Tool: "search_products", MissingImage: true}) {
		t.Fatal(got)
	}
	if (AIInput{Model: Qwen4, Admin: &AdminPrompt{Question: "ciao"}, Product: "test"}).Valid() {
		t.Fatal("mixed inference modes")
	}
}

func TestCategoryQuestions(t *testing.T) {
	for _, q := range []string{"Perché questi non li hai abbinati?", "Come mai non hai assegnato questi prodotti alle categorie?", "E gli altri?"} {
		got := (ProductPlan{Tool: "help", Query: "questi"}).Grounded(q)
		if got != (ProductPlan{Tool: "explain_categories"}) || !CategoryFollowUp(q) {
			t.Fatal(q, got)
		}
	}
	got := (ProductPlan{Tool: "search_products", Brand: "Russell", MissingCategory: true, Query: "Russel", PriceOp: "invalid", Type: "t-shirt"}).Grounded("come mai alcuni prodotti russel sono rimasti senza categoria?")
	if got != (ProductPlan{Tool: "explain_categories", Brand: "russel"}) {
		t.Fatal(got)
	}
}
