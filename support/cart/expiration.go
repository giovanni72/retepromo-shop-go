package cart

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
)

const guestLifetime = 30 * 24 * time.Hour

func (o Owner) ForAddition(ctx context.Context, sessionID string) (Cart, error) {
	current, err := o.Find(ctx, true)
	if err != nil || current.ID != 0 || o.CustomerID != 0 {
		return current, err
	}
	// Parallel first additions by the same browser must use the same cart.
	seed := sha256.Sum256([]byte("guest-cart:" + sessionID + ":" + o.GuestToken))
	owner := Owner{GuestToken: hex.EncodeToString(seed[:])}
	now := date.Now(ctx)
	if _, err := Carts.InsertOrIgnore(ctx, db.Values{"guest_token": owner.GuestToken, "updated_at": now, "expires_at": now.Add(guestLifetime)}); err != nil {
		return Cart{}, err
	}
	return owner.carts(ctx).LockForUpdate().First[Cart](ctx)
}

func PruneExpired(ctx context.Context) error {
	const batchSize = 100
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	now := date.Now(ctx)
	for range 20 {
		result, err := db.Exec(ctx, `DELETE FROM shop_carts WHERE id IN (
			SELECT id FROM shop_carts
			WHERE customer_id IS NULL AND expires_at <= ?
			ORDER BY expires_at, id LIMIT ? FOR UPDATE SKIP LOCKED
		)`, now, batchSize)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil || count < batchSize {
			return err
		}
	}
	return nil
}
