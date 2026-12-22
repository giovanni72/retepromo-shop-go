package customization

import (
	p "app/internal/configprotocol"
	"app/support/shoplocale"
	"context"
	"go.laravel.com/db"
)

type Label struct {
	ID                  int64
	Technique, Position string
}

func Labels(ctx context.Context, ids []int64) (map[int64]Label, error) {
	code := shoplocale.Current(ctx)
	if len(ids) == 0 || code == "it" || code == "en" {
		return nil, nil
	}
	rows, err := db.Table("print_combinations AS b").Join("print_types AS t", "t.id", "=", "b.type_id").Join("print_positions AS pos", "pos.id", "=", "b.position_id").WhereIn("b.id", ids).SelectRaw("b.id, " + shoplocale.Column("t", "name", "t.name", code) + " AS technique, " + shoplocale.Column("pos", "name", "pos.name", code) + " AS position").Get[Label](ctx)
	if err != nil {
		return nil, err
	}
	out := map[int64]Label{}
	for _, v := range rows {
		out[v.ID] = v
	}
	return out, nil
}

// Apply display names after evaluation, outside the pricing revision.
func Translate(ctx context.Context, r *p.Result) error {
	var offers []*p.Offer
	for i := range r.Offers {
		offers = append(offers, &r.Offers[i])
	}
	for _, ex := range r.Examples {
		if ex.Cheapest != nil {
			offers = append(offers, ex.Cheapest)
		}
	}
	ids := make([]int64, len(offers))
	for i, o := range offers {
		ids[i] = o.ID
	}
	labels, err := Labels(ctx, ids)
	for _, o := range offers {
		if l, ok := labels[o.ID]; ok {
			o.Technique, o.Position = l.Technique, l.Position
		}
	}
	return err
}
