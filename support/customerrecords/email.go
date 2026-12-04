package customerrecords

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/models"
)

func ChangeEmail(ctx context.Context, customer *models.Customer, email string) error {
	now := date.Now(ctx)
	count, err := db.Table("customers").WhereEq("id", customer.ID).WhereEq("active", true).
		WhereEq("revision", customer.Revision).WhereEq("access_version", customer.AccessVersion).
		WhereEq("email", customer.Email).WhereEq("password", customer.Password).Update(ctx, db.Values{
		"email": email, "email_verified_at": nil, "email_verification_exempt": false,
		"revision": customer.Revision + 1, "access_version": customer.AccessVersion + 1,
		"remember_token": nil, "updated_at": now,
	})
	if err != nil {
		return err
	}
	if count != 1 {
		return models.ErrCustomerAccessChanged
	}
	customer.Email, customer.EmailVerifiedAt, customer.EmailVerificationExempt = email, nil, false
	customer.Revision++
	customer.AccessVersion++
	customer.RememberToken, customer.UpdatedAt = nil, now
	return nil
}
