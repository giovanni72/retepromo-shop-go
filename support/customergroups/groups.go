package customergroups

import (
	"context"

	"go.laravel.com/db"
)

var Groups = db.Table("customer_groups")
var Tiers = db.Table("customer_group_quantity_tiers")
var Configuration = db.Table("shop_checkout_settings").WhereEq("id", 1)

type Settings struct {
	DefaultID int64  `db:"default_customer_group_id"`
	GuestID   *int64 `db:"guest_group_id"`
	Revision  int64  `db:"customer_group_revision"`
}

type Group struct {
	ID                         int64  `json:"id"`
	NameIT                     string `json:"name_it"`
	NameEN                     string `json:"name_en"`
	QuantityDiscountsEnabled   bool   `json:"quantity_discounts_enabled"`
	QuantityDiscountsForGuests bool   `json:"quantity_discounts_for_guests"`
	Tiers                      []Tier `json:"tiers" db:"-"`
}

type Tier struct {
	GroupID         int64 `json:"group_id"`
	MinimumQuantity int64 `json:"minimum_quantity"`
	BasisPoints     int64 `json:"basis_points"`
}

func Schedule(ctx context.Context, customerID *int64) (Group, error) {
	groupIDs := Configuration.Select("guest_group_id")
	if customerID != nil {
		groupIDs = db.Table("customers").WhereEq("id", *customerID).Select("group_id")
	}
	type row struct {
		Tier
		NameIT string
		NameEN string
	}
	rows, err := db.Table("customer_group_quantity_tiers AS t").Join("customer_groups AS g", "g.id", "=", "t.group_id").
		Select("t.group_id", "t.minimum_quantity", "t.basis_points", "g.name_it", "g.name_en").
		WhereIn("g.id", groupIDs).WhereEq("g.quantity_discounts_enabled", true).OrderByDesc("t.minimum_quantity").Get[row](ctx)
	if err != nil || len(rows) == 0 {
		return Group{}, err
	}
	group := Group{ID: rows[0].GroupID, NameIT: rows[0].NameIT, NameEN: rows[0].NameEN, QuantityDiscountsEnabled: true,
		Tiers: make([]Tier, 0, len(rows))}
	for _, row := range rows {
		group.Tiers = append(group.Tiers, row.Tier)
	}
	return group, nil
}

func (group Group) TierFor(quantity int64) Tier {
	for _, tier := range group.Tiers {
		if quantity >= tier.MinimumQuantity {
			return tier
		}
	}
	return Tier{}
}

func (tier Tier) Unit(cents int64) int64 {
	return (cents*(10000-tier.BasisPoints) + 5000) / 10000
}
