package adminaccess

import (
	"context"
	"fmt"

	"go.laravel.com/auth"
	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/support/operationlog"
)

var avatars = db.Table("admin_avatars")

func SignOut(r *web.Request, status string) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}
	inertia.ClearHistory(r)
	return web.RedirectRoute("login").With("status", status)
}

func UpdateProfile(ctx context.Context, actor *models.User, name, email, password string) (bool, error) {
	return operationlog.TransactionValue(ctx, func(ctx context.Context) (bool, error) {
		user, err := lockAccount(ctx, actor)
		if err != nil {
			return false, err
		}
		if user.Email == email && user.Name == name {
			return false, nil
		}
		values := db.Values{"name": name, "email": email}
		changedEmail := user.Email != email
		if changedEmail {
			if err := checkCurrentPassword(ctx, &user, password); err != nil {
				return false, err
			}
			values["email_verified_at"] = nil
			values["admin_access_version"] = user.AdminAccessVersion + 1
			values["remember_token"] = nil
		}
		if err := model.Update(ctx, &user, values); err != nil {
			return false, err
		}
		if changedEmail {
			return true, forgetReset(ctx, user.ID)
		}
		return false, nil
	})
}

func ChangePassword(ctx context.Context, actor *models.User, current, password string) error {
	if err := checkCurrentPassword(ctx, actor, current); err != nil {
		return err
	}
	hashed, err := hash.Make(ctx, password)
	if err != nil {
		return err
	}
	return operationlog.Transaction(ctx, func(ctx context.Context) error {
		user, err := lockAccount(ctx, actor)
		if err != nil {
			return err
		}
		if user.Password != actor.Password {
			return invalidPassword(ctx)
		}
		if err := (models.AdminUsers{}).UpdatePassword(ctx, &user, hashed); err != nil {
			return err
		}
		return forgetReset(ctx, user.ID)
	})
}

func UpdateLocale(ctx context.Context, actor *models.User, locale string) error {
	return operationlog.Transaction(ctx, func(ctx context.Context) error {
		user, err := lockAccount(ctx, actor)
		if err != nil {
			return err
		}
		if user.AdminLocale == locale {
			return nil
		}
		return model.Update(ctx, &user, db.Values{"admin_locale": locale})
	})
}

func Avatar(ctx context.Context, user *models.User, version string) ([]byte, error) {
	row, err := avatars.Join("users", "users.id", "=", "admin_avatars.user_id").
		WhereEq("user_id", user.ID).WhereEq("users.admin_avatar_version", version).
		WhereEq("users.admin_active", true).WhereEq("users.admin_access_version", user.AdminAccessVersion).
		Select("admin_avatars.png").First[struct {
		PNG []byte `db:"png"`
	}](ctx)
	return row.PNG, err
}

func UpdateAvatar(ctx context.Context, actor *models.User, png []byte, version *string) error {
	return operationlog.Transaction(ctx, func(ctx context.Context) error {
		user, err := lockAccount(ctx, actor)
		if err != nil {
			return err
		}
		if version == nil {
			if _, err := avatars.WhereEq("user_id", user.ID).Delete(ctx); err != nil {
				return err
			}
		} else if _, err := avatars.Upsert(ctx,
			[]db.Values{{"user_id": user.ID, "png": png}}, []string{"user_id"}, []string{"png"}); err != nil {
			return err
		}
		return model.Update(ctx, &user, db.Values{"admin_avatar_version": version})
	})
}

func checkCurrentPassword(ctx context.Context, user *models.User, password string) error {
	if !hash.Check(password, user.Password) {
		return invalidPassword(ctx)
	}
	return nil
}

func invalidPassword(ctx context.Context) error {
	var fields validation.Errors
	fields.Add("current_password", Text(ctx, "La password attuale non è corretta.", "The current password is incorrect."))
	return &web.InputError{Fields: fields}
}

func forgetReset(ctx context.Context, id int64) error {
	// Laravel Go v0.2.0 keys web password reset tokens by user ID.
	return cache.Forget(ctx, fmt.Sprintf("password_reset:web:%d", id))
}
