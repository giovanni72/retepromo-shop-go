package cart

import (
	"context"
	"database/sql"
	"errors"

	"go.laravel.com/db"

	"app/support/catalog"
)

var ErrMergeLimit = errors.New("merged cart exceeds limits")
var ErrMergeChanged = errors.New("guest cart changed before merge")

// Merge locks the account before the guest cart. A failed merge leaves both carts intact.
func Merge(ctx context.Context, customerID int64, guestToken string, guestRevision *int64) (bool, error) {
	return Mutate(ctx, func(ctx context.Context, change func(Cart) error) (bool, error) {
		guestOwner := Owner{GuestToken: guestToken}
		candidate, err := guestOwner.Find(ctx, false)
		if err != nil || candidate.ID == 0 {
			return false, err
		}
		target, err := (Owner{CustomerID: customerID}).Find(ctx, true)
		if err != nil {
			return false, err
		}
		source, err := guestOwner.carts(ctx).LockForUpdate().First[Cart](ctx)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && source.expired(ctx)) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if guestRevision != nil && source.Revision != *guestRevision {
			return false, ErrMergeChanged
		}
		sourceItems, err := Items.WhereEq("cart_id", source.ID).OrderBy("id").Get[Item](ctx)
		if err != nil {
			return false, err
		}
		merged, err := projectMergedItems(ctx, target.ID, sourceItems)
		if err != nil {
			return false, err
		}
		for _, item := range sourceItems {
			result := merged[item.ConfiguredKey()]
			if result.ID == 0 {
				if _, err := Items.WhereEq("id", item.ID).Update(ctx, db.Values{"cart_id": target.ID}); err != nil {
					return false, err
				}
			} else if _, err := Items.WhereEq("id", result.ID).Update(ctx, db.Values{"quantity": result.Quantity}); err != nil {
				return false, err
			}
		}
		if target.CouponID == nil && target.CouponCode == nil && (source.CouponID != nil || source.CouponCode != nil) {
			if _, err := Carts.WhereEq("id", target.ID).Update(ctx, db.Values{"coupon_id": source.CouponID, "coupon_code": source.CouponCode}); err != nil {
				return false, err
			}
		}
		if len(sourceItems) > 0 {
			if _, err := db.Exec(ctx, `INSERT INTO shop_checkout_drafts (cart_id, details)
				SELECT ?, details FROM shop_checkout_drafts WHERE cart_id = ? ON CONFLICT (cart_id) DO NOTHING`, target.ID, source.ID); err != nil {
				return false, err
			}
		}
		if _, err := db.Table("print_artworks").WhereEq("cart_id", source.ID).Update(ctx, db.Values{"cart_id": target.ID}); err != nil {
			return false, err
		}
		if _, err := Carts.WhereEq("id", source.ID).Delete(ctx); err != nil {
			return false, err
		}
		return len(sourceItems) != 0, change(target)
	})
}

func projectMergedItems(ctx context.Context, targetID int64, source []Item) (map[ConfiguredKey]Item, error) {
	target, err := Items.WhereEq("cart_id", targetID).Get[Item](ctx)
	if err != nil {
		return nil, err
	}
	combined := make(map[ConfiguredKey]Item, len(target)+len(source))
	targetGroups := map[string]bool{}
	for _, item := range target {
		combined[item.ConfiguredKey()] = item
		if item.ConfigurationID != "" {
			targetGroups[item.ConfigurationID] = true
		}
	}
	for _, item := range source {
		// Never combine independent runs or reassign their artwork on an ID collision.
		if targetGroups[item.ConfigurationID] {
			return nil, ErrMergeLimit
		}
		key := item.ConfiguredKey()
		result := combined[key]
		if result.ID == 0 && len(combined) >= ItemLimit {
			return nil, ErrMergeLimit
		}
		result.Quantity += item.Quantity
		if result.Quantity > catalog.MaxQuantity {
			return nil, ErrMergeLimit
		}
		combined[key] = result
	}
	return combined, nil
}
