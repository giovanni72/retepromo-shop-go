package catalog

import "testing"

func TestPrintMatcherUsesLocalDescriptions(t *testing.T) {
	demo := NewPrintMatcher(map[int64]string{17: "T-shirt", 3: "Polo e Felpe", 4: "Canotte", 8: "Pile , Softshell, Giubbotti e Kway", 9: "Camicie, Camici e Casacca", 10: "Pantaloni", 15: "Smanicati e Gilet", 18: "Solo Ricamo (es teli, berretti)", 19: "Calendario da parete", 20: "Calendario da tavolo", 21: "Penne e Matite Plastica", 22: "Penne Alluminio", 23: "Shoppers TNT", 24: "Shoppers Cotone/Poliestere", 25: "Borrace e Tazze", 26: "Borsoni/Zaini/Tracolle/Astucci", 27: "Oggettistica Generica", 28: "Scatole regalo"})
	for _, tc := range []struct {
		name, details, category string
		want                    int64
	}{
		{"Modello 11", "Portacellulare T-shirt", "", 0}, {"Pantaloni da lavoro", "Tasca porta cellulare", "", 10}, {"Campionatura", "3 T-shirt colorate", "", 0},
		{"LADIES PERFORMANCE VEST", "Canotta girocollo", "Gilet e smanicati donna", 4},
		{"MEN'S SMART SOFTSHELL GILET", "", "Softshell uomo", 15},
		{"CLASSIC SET-IN SWEAT", "", "", 3}, {"CLASSIC HOODED SWEAT JACKET", "Felpa con zip", "", 3},
		{"LADIES POLO SHIRT", "", "", 3}, {"POLO", "Cotone", "", 3}, {"FLEECE JACKET", "", "", 8},
		{"BABY T", "100% cotone. Maglietta a maniche corte.", "Prima infanzia", 17}, {"LADIES' PURE ORGANIC TEE", "", "", 17},
		{"modello Aurora", "", "Camicie uomo manica lunga", 9}, {"JOG PANTS", "", "", 10},
		{"Calendario", "da parete", "", 19}, {"Calendario", "", "", 0}, {"Matita", "Plastica", "", 21},
		{"Penna", "Fusto in ABS", "", 21}, {"penna in alluminio", "", "", 22}, {"Penna", "Metallo", "", 0}, {"penna alluminio e plastica", "", "", 0},
		{"Shopper", "Tessuto non tessuto", "", 23}, {"Shopper", "Poliestere", "", 24}, {"Shopper", "carta", "", 0},
		{"Borraccia termica", "", "", 25}, {"Tappo per borraccia", "", "", 0}, {"Zaino sportivo", "", "", 26},
		{"berretti", "", "", 0}, {"scatole regalo 15x22", "", "", 28}, {"articolo senza indizi", "", "", 0},
	} {
		if got, reason := demo.Match(PrintItem{tc.name, tc.details, tc.category}); got != tc.want {
			t.Errorf("%s %s got %d (%s), want %d", tc.name, tc.details, got, reason, tc.want)
		}
	}
	shirt := PrintItem{Name: "Kids hoodie"}
	central := NewPrintMatcher(map[int64]string{3: "Polo", 4: "Felpe"})
	central.Learn(shirt, 3)
	if got, _ := central.Match(shirt); got != 4 {
		t.Fatalf("central overruled by a single example: %d", got)
	}
	if got, _ := demo.Match(shirt); got != 3 {
		t.Fatalf("demo influenced by other catalogue: %d", got)
	}
}

func TestPrintMatcherLearnsLocalNamesConservatively(t *testing.T) {
	m := NewPrintMatcher(map[int64]string{11: "Linea Aurora", 12: "Linea Sole"})
	one, two, other := PrintItem{Name: "Polo rossa"}, PrintItem{Name: "Polo blu"}, PrintItem{Name: "Polo modello 2"}
	m.Learn(one, 11)
	if id, _ := m.Match(other); id != 0 {
		t.Fatal(id)
	}
	m.Learn(two, 11)
	if id, _ := m.Match(other); id != 11 {
		t.Fatal(id)
	}
	m.Learn(two, 12)
	if id, _ := m.Match(other); id != 0 {
		t.Fatal(id)
	}
	for _, labels := range []map[int64]string{{1: "Polo", 2: "Polo"}, {1: "Polo donna", 2: "Polo uomo"}} {
		if id, _ := NewPrintMatcher(labels).Match(other); id != 0 {
			t.Fatal(id)
		}
	}
}

func TestPrintExamplesCannotBypassCodeRestrictions(t *testing.T) {
	m := NewPrintMatcher(map[int64]string{8: "Polo donna", 9: "Penne Alluminio"})
	for _, item := range []string{"Polo donna", "Polo manica corta donna"} {
		m.Learn(PrintItem{Name: item}, 8)
	}
	if id, _ := m.Match(PrintItem{Name: "Polo uomo"}); id != 0 {
		t.Fatal(id)
	}
	if id, _ := m.Match(PrintItem{Name: "Polo donna"}); id != 8 {
		t.Fatal(id)
	}
}
