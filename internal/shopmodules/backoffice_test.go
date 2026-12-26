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
