package customerregistration

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/models"
	"app/support/checkout"
	"app/support/shoplocale"
)

var confirmations = db.Table("customer_email_confirmations")
var ErrInvalidConfirmation = errors.New("customer activation link expired or invalid")

const ConfirmationPath = "/register/activation/"
const resendCooldown = time.Minute

func issue(ctx context.Context, customer models.Customer, origin string) error {
	var random [32]byte
	rand.Read(random[:])
	token := hex.EncodeToString(random[:])
	digest := confirmationDigest(token)
	now := date.Now(ctx)
	if _, err := confirmations.Upsert(ctx, []db.Values{{"customer_id": customer.ID, "email": customer.Email,
		"digest": digest, "expires_at": now.Add(24 * time.Hour), "last_sent_at": now}},
		[]string{"customer_id"}, []string{"email", "digest", "expires_at", "last_sent_at"}); err != nil {
		return err
	}
	if err := checkout.SupersedeConfirmation(ctx, customer.ID); err != nil {
		return err
	}
	return checkout.QueueConfirmation(ctx, customer, origin+shoplocale.For(ctx).Path(shoplocale.Current(ctx), ConfirmationPath+token), digest)
}

func ValidConfirmation(ctx context.Context, token string) (bool, error) {
	if !validToken(token) {
		return false, nil
	}
	return db.Table("customer_email_confirmations AS pending").
		Join("customers AS c", "c.id", "=", "pending.customer_id").
		WhereEq("pending.digest", confirmationDigest(token)).WhereEq("c.active", false).
		WhereColumn("pending.email", "=", "c.email").Where("pending.expires_at", ">", date.Now(ctx)).Exists(ctx)
}

func Confirm(ctx context.Context, token string) error {
	if !validToken(token) {
		return ErrInvalidConfirmation
	}
	digest := confirmationDigest(token)
	return db.Transaction(ctx, func(ctx context.Context) error {
		id, err := confirmations.WhereEq("digest", digest).Value[int64](ctx, "customer_id")
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInvalidConfirmation
		}
		if err != nil {
			return err
		}
		customer, err := customers.LockForUpdate().Find[models.Customer](ctx, id)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && customer.Active) {
			return ErrInvalidConfirmation
		}
		if err != nil {
			return err
		}
		now := date.Now(ctx)
		consumed, err := confirmations.WhereEq("customer_id", id).WhereEq("digest", digest).
			WhereEq("email", customer.Email).Where("expires_at", ">", now).Delete(ctx)
		if err != nil {
			return err
		}
		if consumed != 1 {
			return ErrInvalidConfirmation
		}
		if _, err := customers.WhereEq("id", id).Update(ctx, db.Values{
			"active": true, "email_verified_at": now, "updated_at": now, "revision": customer.Revision + 1,
		}); err != nil {
			return err
		}
		return checkout.SupersedeConfirmation(ctx, id)
	})
}

func Resend(ctx context.Context, email string) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		origin, err := confirmationOrigin(ctx)
		if err != nil {
			return err
		}
		customer, err := customers.WhereEq("email", email).WhereEq("active", false).LockForUpdate().First[models.Customer](ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		eligible, err := confirmations.WhereEq("customer_id", customer.ID).WhereEq("email", email).
			Where("last_sent_at", "<=", date.Now(ctx).Add(-resendCooldown)).Exists(ctx)
		if err != nil || !eligible {
			return err
		}
		return issue(ctx, customer, origin)
	})
}

// AccountChanged runs under the same customer lock as confirmation and resend.
func AccountChanged(ctx context.Context, customerID int64, email string, activating bool) error {
	row := confirmations.WhereEq("customer_id", customerID)
	if activating {
		if _, err := row.Delete(ctx); err != nil {
			return err
		}
	} else if email != "" {
		now := date.Now(ctx)
		if _, err := row.Update(ctx, db.Values{"email": email, "expires_at": now, "last_sent_at": now.Add(-resendCooldown)}); err != nil {
			return err
		}
	}
	return checkout.SupersedeConfirmation(ctx, customerID)
}

func Pending(ctx context.Context, customerID int64) (bool, error) {
	return confirmations.WhereEq("customer_id", customerID).Exists(ctx)
}

func confirmationDigest(token string) string {
	digest := sha256.Sum256([]byte(token))
	return hex.EncodeToString(digest[:])
}

func validToken(token string) bool {
	if len(token) != 64 {
		return false
	}
	var decoded [32]byte
	_, err := hex.Decode(decoded[:], []byte(token))
	return err == nil
}
