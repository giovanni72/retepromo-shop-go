package products

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.laravel.com/db"

	"app/support/catalog"
)

// Only a single spelling one edit away can replace an unknown brand.
// A short or ambiguous name needs the operator's input.
func resolveBrand(ctx context.Context, name string) (int64, string, error) {
	name = strings.TrimSpace(name)
	type brand struct {
		ID   int64
		Name string
	}
	exact, err := db.Select[brand](ctx, "SELECT id,name FROM catalog_brands WHERE lower(name)=lower(?) LIMIT 2", name)
	if err != nil {
		return 0, "", err
	}
	if len(exact) == 1 {
		return exact[0].ID, "", nil
	}
	size := utf8.RuneCountInString(name)
	if len(exact) > 1 || size < 5 || size > 120 {
		return 0, "", errFilter
	}
	candidates, err := db.Select[brand](ctx, "SELECT id,name FROM catalog_brands WHERE char_length(name) BETWEEN ? AND ? ORDER BY name,id LIMIT 2001", size-1, size+1)
	if err != nil {
		return 0, "", err
	}
	if len(candidates) > 2000 {
		return 0, "", errFilter
	}
	var found brand
	for _, candidate := range candidates {
		if !brandTypo(strings.ToLower(name), strings.ToLower(candidate.Name)) {
			continue
		}
		if found.ID != 0 {
			return 0, "", errFilter
		}
		found = candidate
	}
	if found.ID == 0 {
		return 0, "", errFilter
	}
	return found.ID, fmt.Sprintf("Ho interpretato «%s» come «%s».", name, found.Name), nil
}

func brandTypo(a, b string) bool {
	x, y := []rune(a), []rune(b)
	if len(x) > len(y) {
		x, y = y, x
	}
	if len(x) < 4 || len(y)-len(x) > 1 {
		return false
	}
	i := 0
	for i < len(x) && x[i] == y[i] {
		i++
	}
	if len(x) != len(y) {
		return slices.Equal(x[i:], y[i+1:])
	}
	if i == len(x) {
		return false
	}
	return slices.Equal(x[i+1:], y[i+1:]) || (i+1 < len(x) && x[i] == y[i+1] && x[i+1] == y[i] && slices.Equal(x[i+2:], y[i+2:]))
}

func (m *message) explainCategories(ctx context.Context, f filters) error {
	if f.CategoryID > 0 {
		m.Answer = "Hai già selezionato una categoria. Togli quel filtro per cercare gli articoli senza categoria."
		return nil
	}
	f.MissingCategory = false
	all, err := filteredProducts(ctx, f)
	if err != nil {
		return err
	}
	counts, err := all.SelectRaw("count(*) AS total").SelectRaw("count(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM catalog_product_categories c WHERE c.product_id=p.id)) AS missing").First[struct{ Total, Missing int64 }](ctx)
	if err != nil {
		return err
	}
	if counts.Total == 0 {
		m.Answer = "Nessun prodotto corrisponde ai filtri scelti."
		return nil
	}
	if counts.Missing == 0 {
		m.Answer = fmt.Sprintf("Tutti i prodotti trovati hanno già una categoria (%d).", counts.Total)
		return nil
	}
	f.MissingCategory = true
	m.Filters = f.link()
	m.Answer = fmt.Sprintf("Prodotti senza categoria · %d su %d", counts.Missing, counts.Total)
	leaves, err := catalog.ActiveCategoryLeaves(ctx)
	if err != nil {
		return err
	}
	if len(leaves) == 0 {
		m.Answer += "\nMancano categorie finali attive. Crea o attiva prima una categoria."
		return nil
	}
	missing, err := filteredProducts(ctx, f)
	if err != nil {
		return err
	}
	book, _, err := currentInstructions(ctx)
	if err != nil {
		return err
	}
	rows, next, err := categoryReviewRows(ctx, missing, 0, leaves, book, nil)
	if err != nil {
		return err
	}
	if next > 0 {
		m.Answer += fmt.Sprintf("\nVerifica dei primi %d prodotti. Restringi i filtri per esaminare gli altri.", len(rows))
	}
	unresolved := 0
	groups := map[string]int{}
	var ids []string
	for _, row := range rows {
		if len(row.Categories) != 0 {
			continue
		}
		unresolved++
		groups[row.Reason]++
		if row.Manual {
			continue
		}
		ids = append(ids, strconv.FormatInt(row.ID, 10))
	}
	if len(groups) > 0 {
		m.Answer += "\nDa verificare con i dati attuali"
		reasons := make([]string, 0, len(groups))
		for reason := range groups {
			reasons = append(reasons, reason)
		}
		slices.Sort(reasons)
		slices.SortStableFunc(reasons, func(a, b string) int { return groups[b] - groups[a] })
		for _, reason := range reasons {
			m.Answer += fmt.Sprintf("\n• %s · %d", reason, groups[reason])
		}
		m.AIProducts = strings.Join(ids, ",")
	}
	if ready := len(rows) - unresolved; ready > 0 {
		m.Answer += fmt.Sprintf("\nCon una proposta ora disponibile da confermare · %d", ready)
	}
	return nil
}
