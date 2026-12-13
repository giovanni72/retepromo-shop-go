package cart

import (
	"context"
	"reflect"
	"slices"

	"go.laravel.com/db"

	protocol "app/internal/configprotocol"
	"app/services"

	"app/support/customization"
	"app/support/shoplocale"
)

// PrintPlan is scoped to one operation. Only immutable module decisions are
// reused under the write locks. Merchandise, tax and coupons are priced again.
type PrintPlan struct {
	added    *addition
	ready    bool
	groups   map[string]*preparedGroup
	catalogs map[int64]protocol.Catalog
}

type preparedGroup struct {
	product    int64
	quantities map[int64]int
	run        protocol.Run
	charges    []printCharge
}

func PrepareCart(ctx context.Context, id int64, extra []Item) (PrintPlan, error) {
	var items []Item
	if id != 0 {
		var err error
		items, err = Items.WhereEq("cart_id", id).WhereRaw("configuration_id <> ''").OrderBy("id").Get[Item](db.Writer(ctx))
		if err != nil {
			return PrintPlan{}, err
		}
	}
	if len(extra) > 0 && slices.ContainsFunc(items, func(i Item) bool { return i.ConfigurationID == extra[0].ConfigurationID }) {
		// A retry is compared with the persisted lines and artwork under the cart lock.
		return PrintPlan{}, nil
	}
	return PreparePrints(ctx, append(items, extra...))
}

func PreparePrints(ctx context.Context, items []Item) (PrintPlan, error) {
	plan := PrintPlan{groups: map[string]*preparedGroup{}, catalogs: map[int64]protocol.Catalog{}}
	batches := map[int64][]*preparedGroup{}
	for _, item := range items {
		if item.ConfigurationID == "" {
			continue
		}
		group := plan.groups[item.ConfigurationID]
		if group == nil {
			group = &preparedGroup{product: item.ProductID, quantities: map[int64]int{}}
			plan.groups[item.ConfigurationID] = group
			if item.PrintChoices != nil && len(item.PrintChoices.V) > 0 {
				group.run.Choices = slices.Clone(item.PrintChoices.V)
				batches[item.ProductID] = append(batches[item.ProductID], group)
			}
		}
		group.quantities[item.VariantID] = item.Quantity
		group.run.Quantity += item.Quantity
	}
	if len(plan.groups) == 0 {
		return plan, nil
	}
	svc := services.From(ctx)
	if svc.ConfiguratorState(ctx) != customization.Ready {
		return plan, nil
	}
	plan.ready = true
	for id, groups := range batches {
		snapshot, err := customization.Snapshot(db.Writer(ctx), id)
		if err != nil {
			return PrintPlan{}, err
		}
		plan.catalogs[id] = snapshot
		input := protocol.Request{Operation: "select", Catalog: snapshot}
		for _, group := range groups {
			input.Runs = append(input.Runs, group.run)
		}
		result, err := svc.Configurator.Active().Evaluate(ctx, input)
		if err != nil || len(result.Selections) != len(groups) {
			plan.ready = false
			return plan, nil
		}
		for i, group := range groups {
			group.charges = selectedCharges(group.run.Choices, result.Selections[i])
		}
	}
	return plan, nil
}

func (p PrintPlan) matches(items []Item, previous map[string][]Line) bool {
	counts := map[string]int{}
	for _, item := range items {
		id := item.ConfigurationID
		if id == "" || len(previous[id]) > 0 {
			continue
		}
		group := p.groups[id]
		if !p.ready || group == nil || group.product != item.ProductID || group.quantities[item.VariantID] != item.Quantity || item.PrintChoices == nil || !slices.Equal(group.run.Choices, item.PrintChoices.V) {
			return false
		}
		counts[id]++
	}
	for id, group := range p.groups {
		if counts[id] != len(group.quantities) {
			return false
		}
	}
	return true
}

func (p PrintPlan) verify(ctx context.Context, lines []Line, runs []*printRun) error {
	current := map[int64]bool{}
	for _, run := range runs {
		first := lines[run.indices[0]]
		group := p.groups[first.ConfigurationID]
		if group == nil || group.run.Quantity != run.request.Quantity {
			continue
		}
		same, checked := current[group.product]
		if !checked {
			snapshot, err := customization.Snapshot(ctx, group.product)
			if err != nil {
				return err
			}
			same = reflect.DeepEqual(snapshot, p.catalogs[group.product])
			current[group.product] = same
			if same && p.added != nil && p.added.product == group.product {
				p.added.verified = true
			}
		}
		if !same {
			for _, i := range run.indices {
				lines[i].Issue = shoplocale.Text(ctx, "Il listino è cambiato. Ricalcola il preventivo e riprova.", "The price list changed. Refresh the quote and try again.")
			}
			continue
		}
		run.charges = group.charges
	}
	return nil
}

// Read both constraints with the cart locked, including superseded orders.
func (c Cart) ConfigurationLimits(ctx context.Context, group string) (int, bool, error) {
	row, err := Items.WhereEq("cart_id", c.ID).SelectRaw(`count(*) AS line_count,
 EXISTS(SELECT FROM shop_orders o WHERE o.cart_id=? AND (
    o.snapshot->'lines' @> jsonb_build_array(jsonb_build_object('configuration_id', ?::text))
    OR EXISTS (
        SELECT FROM shop_order_commercial_history h
        WHERE h.order_id=o.id AND h.previous->'lines' @> jsonb_build_array(jsonb_build_object('configuration_id', ?::text))
    ))) AS ordered`, c.ID, group, group).First[struct {
		LineCount int
		Ordered   bool
	}](ctx)
	return row.LineCount, row.Ordered, err
}
