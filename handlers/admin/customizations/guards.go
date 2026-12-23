package customizations

import (
	"context"
	"fmt"
	"strings"

	"app/support/catalog"
	"go.laravel.com/db"
	"go.laravel.com/lang"
)

// Capture the exact tier order used to label the editor, including inactive rows.
func tierVersion(tiers []entry) string {
	var version strings.Builder
	for _, t := range tiers {
		fmt.Fprintf(&version, "%d.%d.", t.ID, t.Revision)
	}
	return version.String()
}

func availableCombinations(ctx context.Context) ([]int64, error) {
	rows, err := db.Select[struct{ ID int64 }](ctx, `
 SELECT b.id FROM print_combinations b
 JOIN print_codes c ON c.id=b.code_id
 JOIN print_types t ON t.id=b.type_id
 JOIN print_positions p ON p.id=b.position_id
 WHERE b.active AND c.active AND t.active AND p.active
 AND NOT EXISTS (SELECT FROM print_tiers s WHERE s.active AND NOT EXISTS
 (SELECT FROM print_prices r WHERE r.combination_id=b.id AND r.tier_id=s.id))`)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	return ids, nil
}

type PriceGuard struct {
	TierVersion   string `json:"tier_version"`
	ConfirmedLoss int    `json:"confirmed_loss"`
}

// The caller holds the fiscal lock through both availability checks and the write.
func (g PriceGuard) protect(ctx context.Context, write func() error) error {
	tiers, err := Tiers.entries(ctx)
	if err != nil {
		return err
	}
	if g.TierVersion != tierVersion(tiers) {
		return catalog.Invalid("tier_version", lang.Get(ctx, "Reload the page and check the prices before saving."))
	}
	before, err := availableCombinations(ctx)
	if err != nil {
		return err
	}
	if err = write(); err != nil {
		return err
	}
	after, err := availableCombinations(ctx)
	if err != nil {
		return err
	}
	active := make(map[int64]bool, len(after))
	for _, id := range after {
		active[id] = true
	}
	lost := 0
	for _, id := range before {
		if !active[id] {
			lost++
		}
	}
	if lost != g.ConfirmedLoss {
		return catalog.Invalid("confirmed_loss", fmt.Sprintf(lang.Get(ctx, "Availability changed. Print operations that will become unavailable: %d. Reload the page and check the quantity tiers."), lost))
	}
	return nil
}
