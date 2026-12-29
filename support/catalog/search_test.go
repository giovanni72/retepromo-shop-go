package catalog

import "testing"

func TestResolveProductSearch(t *testing.T) {
	for _, tc := range []struct {
		query, term, category, wantTerm, wantCategory string
	}{
		{"borracce blu disponibili", "", "Borracce", "borracce", ""},
		{"Borraccia con porta bicchiere", "bottle", "Borracce", "borraccia", ""},
		{"blue water bottles in stock", "", "", "bottles", ""},
		{"Porta bicchiere blu", "portabicchiere", "Borracce", "porta bicchiere", ""},
		{"Astucci per tazze", "astuccio", "Tazze", "astucci per tazze", ""},
		{"Penne in metallo", "", "Penne in metallo", "penne", "Penne in metallo"},
		{"custodia per borraccia", "custodia", "", "custodia", ""},
		{"penne blu disponibili", "", "", "penne", ""},
		{"portachiavi blu", "portachiavi", "", "portachiavi", ""},
		{"zaini per laptop", "laptop", "Zaini", "laptop", "Zaini"},
		{"biro blu", "penne", "", "penne", ""},
	} {
		t.Run(tc.query, func(t *testing.T) {
			term, category := ResolveProductSearch(tc.query, tc.term, tc.category)
			if term != tc.wantTerm || category != tc.wantCategory {
				t.Fatalf("got %q / %q, want %q / %q", term, category, tc.wantTerm, tc.wantCategory)
			}
		})
	}
}
