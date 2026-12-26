package catalog_test

import (
	"slices"
	"testing"

	"app/support/catalog"
)

func TestCategoryMatchingUsesLocalLeavesAndExplicitEvidence(t *testing.T) {
	var leaves []catalog.CategoryLeaf
	for i, name := range []string{"T-shirt uomo manica corta", "T-shirt donna manica corta", "T-shirt bambino manica lunga", "Gilet e smanicati uomo", "Softshell uomo", "Felpe con cappuccio donna", "Felpe con zip lunga donna", "Zaini", "Zaini, borse e custodie porta PC", "Borracce", "Scatole e confezioni regalo", "Shopper e sacche in cotone", "Penne in plastica", "Borse termiche", "Penne in metallo", "Polo donna manica corta", "Articoli promozionali", "Articoli promozionali", "Cuffie antirumore"} {
		leaves = append(leaves, catalog.CategoryLeaf{ID: int64(i + 1), Name: name, Path: "Catalogo / " + name})
	}
	m := catalog.NewCategoryMatcher(leaves)
	for _, tc := range []struct {
		name, desc string
		want       []int64
	}{
		{"T-Shirt unisex", "100% cotone. Maniche corte", []int64{1, 2}},
		{"LADIES PURE ORGANIC TEE", "Manica corta", []int64{2}},
		{"T-shirt", "Manica corta", nil},
		{"T-shirt donna", "", nil},
		{"T-shirt uomo", "Manica lunga oppure manica corta", nil},
		{"KIDS LONG SLEEVE T-SHIRT", "", []int64{3}},
		{"MEN'S SMART SOFTSHELL GILET", "", []int64{4, 5}},
		{"LADIES HOODED SWEAT", "zip intera", []int64{6, 7}},
		{"Felpa donna con zip", "", nil},
		{"Zaino multitasche", "Capacità 20l", []int64{8}},
		{"Zaino", "Con scomparto per PC", []int64{9}},
		{"Zaino per notebook", "", nil},
		{"Borraccia in acciaio", "", []int64{10}},
		{"Tappo per borraccia", "", nil},
		{"Refill penna", "in metallo", nil},
		{"Scatola per borraccia", "", []int64{11}},
		{"Shopper", "60% cotone, 40% poliestere", []int64{12}},
		{"Penna ABS", "", []int64{13}},
		{"Borsa termica in TNT", "", []int64{14}},
		{"Penna a sfera in metallo", "", []int64{15}},
		{"Polo donna M/C", "", []int64{16}},
		{"Articoli promozionali", "", nil},
		{"Cuffie antirumore", "", []int64{19}},
		{"Sconosciuto", "", nil},
	} {
		t.Run(tc.name+tc.desc, func(t *testing.T) {
			got, reason := m.Match(tc.name, tc.desc)
			if !slices.Equal(got, tc.want) || reason == "" {
				t.Fatalf("got %v (%s), want %v", got, reason, tc.want)
			}
		})
	}
}

func TestCategoryMatchingAdaptsToShopTaxonomy(t *testing.T) {
	m := catalog.NewCategoryMatcher([]catalog.CategoryLeaf{
		{ID: 8, Name: "Penne", Path: "Scrittura / Penne"},
		{ID: 20, Name: "Polo", Path: "Donna / Polo"},
		{ID: 26, Name: "Polo", Path: "Uomo / Polo"},
		{ID: 50, Name: "T-shirt", Path: "T-shirt"},
	})
	for name, want := range map[string][]int64{
		"Penna in metallo": {8}, "Polo donna": {20}, "Polo": nil, "Polo unisex": {20, 26},
		"T-shirt uomo manica corta": {50},
	} {
		if got, _ := m.Match(name, ""); !slices.Equal(got, want) {
			t.Errorf("%s matched %v, want %v", name, got, want)
		}
	}
}
