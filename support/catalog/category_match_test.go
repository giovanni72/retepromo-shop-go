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
		{"T-shirt donna", "Taglie XS S M L XL", nil},
		{"T-shirt donna", "Manica corta. Taglie XS, S, M, L, XL", []int64{2}},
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
		{ID: 54, Name: "Prima infanzia", Path: "Abbigliamento / Abbigliamento bambino / Prima infanzia"},
		{ID: 57, Name: "Maglieria donna", Path: "Felpe e maglieria / Felpe e maglieria donna / Maglieria donna"},
		{ID: 58, Name: "Gilet e smanicati donna", Path: "Capispalla donna / Gilet e smanicati donna"},
	})
	for name, want := range map[string][]int64{
		"Penna in metallo": {8}, "Polo donna": {20}, "Polo": nil, "Polo unisex": {20, 26},
		"T-shirt uomo manica corta":       {50},
		"Baby long sleeve T":              {54},
		"Baby bodysuit":                   {54},
		"Tazza baby blue":                 nil,
		"Ladies' V-neck knitted cardigan": {57},
		"Maglione donna scollo a V":       {57},
		"Adult pullover":                  nil,
		"Ladie’s nano bodywarmer":         {58},
	} {
		if got, _ := m.Match(name, ""); !slices.Equal(got, want) {
			t.Errorf("%s matched %v, want %v", name, got, want)
		}
	}
}

func TestCategoryMatchingUsesLocalPathsAndExamplesOnly(t *testing.T) {
	first := catalog.NewCategoryMatcher([]catalog.CategoryLeaf{
		{ID: 31, Name: "Maniche corte", Path: "Per lei / Magliette / Maniche corte"},
		{ID: 32, Name: "Manica corta", Path: "Per lui / Magliette / Manica corta"},
		{ID: 33, Name: "Metallo", Path: "Scrittura / Penne / Metallo"},
		{ID: 34, Name: "Orizzonte", Path: "Idee / Orizzonte"},
		{ID: 35, Name: "Diari", Path: "Viaggio / Diari"},
		{ID: 36, Name: "Diari", Path: "Scuola / Diari"},
		{ID: 37, Name: "Edizione rossa", Path: "Serie / Edizione rossa"},
	})
	for name, want := range map[string]int64{
		"Maglietta donna manica corta": 31, "Maglietta uomo manica corta": 32, "Penna in metallo": 33,
		"Diari da viaggio": 35, "Diari scuola": 36,
	} {
		if got, _ := first.Match(name, ""); !slices.Equal(got, []int64{want}) {
			t.Errorf("%s matched %v", name, got)
		}
	}
	second := catalog.NewCategoryMatcher([]catalog.CategoryLeaf{{ID: 34, Name: "Diversa", Path: "Diversa"}})
	first.Learn("Penna Alpha in metallo", "", 34)
	first.Learn("Penna Beta in metallo", "", 34)
	if got, _ := first.Match("Penna Gamma in metallo", ""); !slices.Equal(got, []int64{34}) {
		t.Fatal("local examples take precedence", got)
	}
	first.Learn("Lampada rossa", "", 37)
	for _, name := range []string{"Diari", "Lampada blu", "Vaso in metallo"} {
		if got, _ := first.Match(name, ""); len(got) != 0 {
			t.Fatal(name, got)
		}
	}
	first.Learn("Tavoletta grafica rossa", "", 34)
	if got, _ := first.Match("Tavoletta grafica blu", ""); !slices.Equal(got, []int64{34}) {
		t.Fatal(got)
	}
	if got, _ := second.Match("Tavoletta grafica blu", ""); len(got) != 0 {
		t.Fatal("cross-shop example", got)
	}
	first.Learn("Tavoletta grafica bianca", "", 33)
	if got, _ := first.Match("Tavoletta grafica verde", ""); len(got) != 0 {
		t.Fatal("conflicting examples", got)
	}
}

func TestCategoryMatchingClassicAdultTeeKeepsSpecificCutsAndLocalPaths(t *testing.T) {
	leaves := []catalog.CategoryLeaf{
		{ID: 1, Name: "Manica corta", Path: "Per lui / Magliette / Manica corta"},
		{ID: 2, Name: "Manica corta", Path: "Per lei / Magliette / Manica corta"},
		{ID: 3, Name: "Manica corta", Path: "Bambino / Magliette / Manica corta"},
		{ID: 4, Name: "Manica lunga", Path: "Uomo / T-shirt / Manica lunga"},
		{ID: 5, Name: "Manica tre quarti", Path: "Donna / T-shirt / Manica tre quarti"},
	}
	m := catalog.NewCategoryMatcher(leaves)
	for _, tc := range []struct {
		name, desc string
		want       []int64
	}{
		{"ADULTS' CLASSIC T-SHIRT JEZT180", "T-shirt manica corta girocollo", []int64{1}},
		{"T-shirt vestibilità classica", "manica lunga", []int64{4}},
		{"T-shirt donna classica sciancrata", "manica corta", []int64{2}},
		{"T-shirt taglio femminile", "manica corta", []int64{2}},
		{"Ladies' 3/4 sleeve tee", "", []int64{5}},
		{"Girls' classic short sleeve tee", "", []int64{3}},
		{"Maglietta adulta unisex", "Manica corta", []int64{1, 2}},
		{"Maglietta classic slim", "Manica corta", nil},
		{"T-shirt regular fit sciancrata", "Manica corta", nil},
		{"T-shirt classic", "", nil},
		{"Maglietta classica", "Manica corta e manica lunga", nil},
		{"Polo classica adulti", "Manica corta", nil},
	} {
		got, why := m.Match(tc.name, tc.desc)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s matched %v (%s), want %v", tc.name, got, why, tc.want)
		}
	}
	generic := catalog.NewCategoryMatcher(append(leaves, catalog.CategoryLeaf{ID: 6, Name: "T-shirt manica corta", Path: "Magliette / T-shirt manica corta"}))
	if got, _ := generic.Match("Adult classic tee", "manica corta"); !slices.Equal(got, []int64{6}) {
		t.Fatal(got)
	}
}

func TestCategoryMatchingGarmentPreferenceRequiresEquivalentCuts(t *testing.T) {
	men := catalog.CategoryLeaf{ID: 1, Name: "Polo uomo manica corta", Path: "Abbigliamento / Abbigliamento uomo / Polo uomo manica corta"}
	women := catalog.CategoryLeaf{ID: 2, Name: "Polo donna manica corta", Path: "Abbigliamento / Abbigliamento donna / Polo donna manica corta"}
	matcher := catalog.NewCategoryMatcher([]catalog.CategoryLeaf{men, women})
	const title = "Polo manica corta"
	if ids, reason := matcher.Match(title, ""); len(ids) != 0 || reason != catalog.CheckGarmentAudience {
		t.Fatal(ids, reason)
	}
	if id := matcher.MenswearFallback(title, ""); id != men.ID {
		t.Fatal(id)
	}
	for _, details := range []string{"donna", "bambino", "unisex", "baby", "women", "junior", "manica lunga", "uomo e donna", "per neonata", "neonate", "child", "infants", "toddler"} {
		if id := matcher.MenswearFallback(title, details); id != 0 {
			t.Error(details, id)
		}
	}
	other := women
	other.Path = "Sport / Polo donna manica corta"
	for _, leaves := range [][]catalog.CategoryLeaf{
		{men}, {men, other}, {men, women, {ID: 3, Name: "Polo manica corta", Path: "Sport / Polo manica corta"}},
		{men, women, {ID: 3, Name: "Polo unisex manica corta", Path: "Abbigliamento / Polo unisex manica corta"}},
		{men, women, {ID: 3, Name: women.Name, Path: other.Path}},
	} {
		if id := catalog.NewCategoryMatcher(leaves).MenswearFallback(title, ""); id != 0 {
			t.Fatal(leaves, id)
		}
	}
}
