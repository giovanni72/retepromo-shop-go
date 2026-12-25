package suppliers

import (
	"app/internal/supplierconnectors/gor"
	"app/internal/supplierconnectors/koala"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.laravel.com/db"
)

type stockCheck struct {
	Checked   int
	Unmatched bool
	Missing   []string `json:",omitempty"`
	Limited   []string `json:",omitempty"`
	Expired   []string `json:",omitempty"`
}

func (r Run) stockPlan(ctx context.Context, item Item, before, next State, index map[string]offer) (State, string, string, error) {
	active := map[string]bool{}
	for _, v := range item.Data.V.Variants {
		active[v.SKU] = !item.Missing && item.Data.V.Excluded == ""
	}
	check := &stockCheck{Checked: len(next.Variants), Unmatched: true}
	changed := false
	for _, sku := range slices.Sorted(maps.Keys(next.Variants)) {
		a := next.Variants[sku]
		x := index[sku]
		matches := strings.HasPrefix(sku, item.Model+"-")
		if src, ok := koala.Sources[r.Supplier]; ok {
			matches = active[sku] && strings.HasPrefix(sku, src.Prefix)
		} else if gor.Supported(r.Supplier) {
			matches = matches || active[sku] && strings.HasPrefix(sku, gor.Lookup(r.Supplier).Prefix)
		}
		if x.Invalid || !matches {
			check.Limited = append(check.Limited, sku)
			continue
		}
		if x.Stock == nil {
			check.Missing = append(check.Missing, sku)
			continue
		}
		check.Unmatched = false
		quantity := int(*x.Stock)
		if !active[sku] && quantity > 0 {
			check.Limited = append(check.Limited, sku)
			quantity = min(a.Stock, quantity)
		}
		if a.Stock != quantity {
			changed = true
			a.Stock = quantity
			next.Variants[sku] = a
		}
	}
	if !koala.Supported(r.Supplier) && r.Automatic && r.ProfileID != nil && len(check.Missing) > 0 {
		expired, err := r.persistentAbsences(ctx, item.ID, check.Missing)
		if err != nil {
			return before, "", "", err
		}
		if len(expired) > 0 {
			check.Expired = expired
		}
		for _, sku := range expired {
			a := next.Variants[sku]
			if a.Stock > 0 {
				a.Stock = 0
				next.Variants[sku] = a
				changed = true
			}
		}
	}
	next.StockCheck = check
	var notes []string
	for _, part := range []struct {
		label string
		items []string
	}{{"SKU assenti", check.Missing}, {"SKU esclusi o non validi", check.Limited}, {"Assenti da tre lotti", check.Expired}} {
		if len(part.items) > 0 {
			notes = append(notes, fmt.Sprintf("%s: %s", part.label, strings.Join(part.items, ", ")))
		}
	}
	msg := strings.Join(notes, " · ")
	if !changed {
		return next, "unchanged", msg, nil
	}
	next.Source = item.RunID
	return next, "ready", msg, nil
}

// Only completed runs of the same schedule can establish consecutive absences.
// A newer confirmed observation from any source breaks the streak.
func (r Run) persistentAbsences(ctx context.Context, itemID int64, missing []string) ([]string, error) {
	return db.Table("catalog_variants as v").WhereIn("v.sku", missing).WhereRaw(`
  (SELECT count(*) FROM (
    SELECT id,options,automatic FROM supplier_runs WHERE profile_id=? AND operation='stock' AND state='completed'
    AND id<? ORDER BY id DESC LIMIT 2
  ) prev JOIN supplier_changes c ON c.run_id=prev.id AND c.item_id=?
  WHERE prev.automatic AND prev.options=?::jsonb AND jsonb_exists(c.after_data->'StockCheck'->'Missing',v.sku)
  AND NOT EXISTS (SELECT FROM supplier_values s WHERE s.supplier=? AND s.sku=v.sku AND s.stock_run>=prev.id)
  )=2`, *r.ProfileID, r.ID, itemID, db.NewJSON(r.Options.V), r.Supplier).OrderBy("v.sku").Select("v.sku").Get[string](ctx)
}
