package products

import (
	"slices"
	"testing"

	"app/internal/shopmodules"
	"app/support/storefront"
)

func TestCustomerLimits(t *testing.T) {
	for _, c := range []struct {
		message                         string
		qty                             int
		unit, total                     int64
		printed, net, shipping, accepts bool
	}{
		{"1.000 penne, massimo 0,25 € al pezzo con il logo", 1000, 25, 0, true, false, false, true},
		{"Vorrei 20 tazze stampate, budget 10,99 euro", 20, 0, 1099, true, false, false, false},
		{"20 pezzi neutri, massimo € 10,00 in tutto IVA esclusa", 20, 0, 1000, false, true, false, true},
		{"Per 20 persone, budget 0,60 € ciascuna", 20, 60, 0, false, false, false, false},
		{"Per 20 clienti 1 euro l’uno e 12 euro in tutto", 20, 100, 1200, false, false, false, false},
		{"20 pezzi senza logo, spedizione inclusa", 20, 0, 0, false, false, true, false},
		{"20 pezzi a 0 euro", 20, 0, 0, false, false, false, false},
		{"50 borracce da 500 ml, stampa a 2 colori", 50, 0, 0, true, false, false, true},
	} {
		b := shoppingNeeds(shopmodules.ConversationInput{Locale: "it", Message: c.message})
		if b.Quantity != c.qty || b.Unit != c.unit || b.Total != c.total || b.Printed != c.printed || b.Net != c.net || b.Shipping != c.shipping || b.accepts(1000, 1220, c.qty) != c.accepts {
			t.Errorf("%s: %+v", c.message, b)
		}
	}
}

func TestAccessoryIsNotTheRequestedProduct(t *testing.T) {
	holder := storefront.Card{Name: "BORRACCE - PORTABICCHIERE", Summary: "lanyard con supporto"}
	if !accessoryOnly("Borracce", holder) || accessoryOnly("Lanyard", holder) || accessoryOnly("Borracce", storefront.Card{Name: "Borraccia", Summary: "Borraccia con porta bicchiere"}) {
		t.Fatal("incorrect accessory detection")
	}
}

func TestEventAlternatives(t *testing.T) {
	available := []string{"Borracce", "Matite", "Shopper in TNT", "Shopper in carta", "Supporti per smartphone"}
	if got := eventAlternatives(available, "Borracce|Shopper in carta"); !slices.Equal(got, []string{"Matite", "Supporti per smartphone", "Shopper in TNT"}) {
		t.Fatal(got)
	}
	in := shopmodules.ConversationInput{Locale: "it", Message: "Gadget per una fiera, niente penne. 500 pezzi, massimo 2 euro l’uno."}
	b := shoppingNeeds(in)
	if b.Occasion != "event" || !b.Gifts || !slices.Contains(b.Excluded, "penn") {
		t.Fatal(b)
	}
}

func TestAdjustProposalPreferences(t *testing.T) {
	in := shopmodules.ConversationInput{Locale: "it", History: []shopmodules.Exchange{
		{Customer: "500 gadget con logo per una fiera, 2 euro l’uno e 700 euro in tutto IVA esclusa", Answer: "Vuoi confrontare le proposte?"},
	}, Message: "Per l'ufficio, 300 pezzi. Rimuovi il budget"}
	b := shoppingNeeds(in)
	if b.Quantity != 300 || !b.Printed || b.Occasion != "office" || b.budget() || b.Net || len(b.Excluded) != 0 {
		t.Fatal(b)
	}
	in.Message = "Per i dipendenti, massimo 1,50\u00a0€ al pezzo"
	b = shoppingNeeds(in)
	if b.Occasion != "team" || b.Quantity != 500 || !b.Printed || b.Unit != 150 || !b.Net || !b.HasTotal || b.Total != 70000 {
		t.Fatal(b)
	}
}

func TestBriefUsesOnlyCustomerMessages(t *testing.T) {
	in := shopmodules.ConversationInput{Locale: "it", History: []shopmodules.Exchange{{Customer: "300 tazze con logo a 4 € l’una", Answer: "Valutiamo anche 100 penne a 1 euro?"}}, Message: "Anzi, 96 pezzi a 3 euro, senza stampa"}
	b := shoppingNeeds(in)
	names := []string{"Tazze", "Penne in plastica", "Borracce"}
	if b.Printed || b.Quantity != 96 || b.Unit != 300 || !slices.Equal(requestedFamilies(in, names), []string{"Tazze"}) {
		t.Fatal(b)
	}
	in.Message = "Nuovo progetto, una fiera. Niente penne."
	b = shoppingNeeds(in)
	if b.Quantity != 0 || b.Printed || b.budget() || !slices.Contains(b.Excluded, "penn") || len(requestedFamilies(in, names)) != 0 {
		t.Fatal(b)
	}
}

func TestCustomerVariant(t *testing.T) {
	in := shopmodules.ConversationInput{Locale: "it", Message: "Cerco 50 polo rosse taglia 42 con logo in blu"}
	first := shoppingNeeds(in)
	if first.Color != "red" || first.Size != "42" || first.Quantity != 50 {
		t.Fatal(first)
	}
	in.History = []shopmodules.Exchange{{Customer: in.Message, Answer: "Meglio verdi?"}}
	in.Message = "Le preferisco nere"
	if got := shoppingNeeds(in); got.Color != "black" || got.Size != "42" {
		t.Fatal(got)
	}
	in.Message = "Qualsiasi colore"
	if got := shoppingNeeds(in); got.Color != "" {
		t.Fatal(got)
	}
}

func TestCustomerSpecificFamilyAndTechnique(t *testing.T) {
	in := shopmodules.ConversationInput{Locale: "it", Message: "100 polo uomo manica corta taglia M con ricamo lato cuore"}
	known := []string{"Polo uomo manica lunga", "Polo donna manica corta", "Polo uomo manica corta"}
	if selected := requestedFamilies(in, known); !slices.Equal(selected, known[2:]) {
		t.Fatal(selected)
	}
	b := shoppingNeeds(in)
	if !b.Printed || b.Technique != "ricamo" || b.Position != "lato cuore" || b.Size != "m" || b.Quantity != 100 {
		t.Fatal(b)
	}
}

func TestBudgetQuestions(t *testing.T) {
	for _, question := range []string{
		"Ho un budget complessivo di 500 euro. Vorrei regalare delle borracce personalizzate ai miei clienti. Quante ne posso acquistare?",
		"Con 500 euro quante tazze stampate posso acquistare?",
		"Quante borracce neutre posso ordinare con 500 €?",
		"Ho 500 € per il team. Vorrei delle polo.",
		"Quantità massima per un budget di 500 €",
		"How many mugs can I get with €500?",
	} {
		got := shoppingNeeds(shopmodules.ConversationInput{Locale: "it", Message: question})
		if !got.Maximize || got.Total != 50000 || got.HasUnit || got.Quantity != 0 {
			t.Errorf("%s %+v", question, got)
		}
	}
	in := shopmodules.ConversationInput{Locale: "it", History: []shopmodules.Exchange{{Customer: "Budget di 500 euro per 120 borracce con logo", Answer: "Ecco le alternative."}}, Message: "Quante ne posso avere?"}
	b := shoppingNeeds(in)
	if b.Quantity != 0 || !b.Maximize || b.Total != 50000 || !b.Printed {
		t.Error(b)
	}
	in.History = append(in.History, shopmodules.Exchange{Customer: in.Message, Answer: "155 pezzi."})
	in.Message = "Verifica 100 pezzi"
	if b = shoppingNeeds(in); b.Quantity != 100 || b.Maximize || b.Total != 50000 {
		t.Error(b)
	}
	in.Message = "Rimuovi il budget"
	if b = shoppingNeeds(in); b.budget() || b.WantsMaximum || b.Maximize {
		t.Error(b)
	}
}
