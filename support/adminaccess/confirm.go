package adminaccess

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
)

func ConfirmOwner(ctx context.Context, actor *models.User, password string) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		fresh, err := lockAccount(ctx, actor)
		if err != nil {
			return err
		}
		if err := auth.Allow(*fresh.AdminRoleID == models.OwnerRoleID); err != nil {
			return err
		}
		if !hash.Check(password, fresh.Password) {
			var invalid validation.Errors
			invalid.Add("password", lang.Get(ctx, "Incorrect password."))
			return &web.InputError{Fields: invalid}
		}
		return nil
	})
}

func SessionBinding(r *web.Request, user *models.User) string {
	id := r.Session().ID()
	if id == "" || user == nil {
		return ""
	}
	sum := sha256.Sum256(fmt.Appendf(nil, "admin-owner-v1:%d:%d:%s", user.ID, user.AdminAccessVersion, id))
	return hex.EncodeToString(sum[:])
}
