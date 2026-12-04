package koalaimport

import (
	"strings"
	"testing"

	"app/support/koalasource"
)

func TestKoalaCategoryTreeValidatesTheEntireSnapshot(t *testing.T) {
	node := func(id int64, parent *int64) koalasource.Category {
		return koalasource.Category{ID: id, ParentID: parent, SelectedName: "Tè &amp; caffè",
			Italian: koalasource.Translation{Name: "Tè &amp; caffè", Description: "&lt;p&gt;Descrizione&lt;/p&gt;"}}
	}
	rows, err := orderCategories([]koalasource.Category{node(1, new(int64(9))), node(2, nil), node(9, nil)})
	if err != nil || len(rows) != 3 || rows[0].ID != 2 || rows[1].ID != 9 || rows[2].ID != 1 ||
		rows[0].Name != "Tè & caffè" || rows[0].Description != "Descrizione" {
		t.Fatalf("ordine o testi errati: %+v, %v", rows, err)
	}
	for _, invalid := range [][]koalasource.Category{
		{node(1, new(int64(8)))}, {node(1, nil), node(1, nil)},
		{node(1, new(int64(2))), node(2, new(int64(1)))}, {node(0, nil)},
	} {
		if _, err := orderCategories(invalid); err == nil {
			t.Errorf("albero non valido accettato: %+v", invalid)
		}
	}
	chain := []koalasource.Category{node(1, nil)}
	for i := int64(2); i <= categoryDepth+1; i++ {
		chain = append(chain, node(i, new(i-1)))
	}
	if _, err := orderCategories(chain); err == nil || !strings.Contains(err.Error(), "16 livelli") {
		t.Fatalf("profondità non rilevata: %v", err)
	}
}
