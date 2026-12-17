package models

import (
	"context"
	"errors"
	"strconv"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

type User struct {
	ID                 int64      `json:"id"`
	Name               string     `json:"name"`
	Email              string     `json:"email"`
	EmailVerifiedAt    *time.Time `json:"email_verified_at"`
	Password           string     `json:"-"`
	RememberToken      *string    `json:"-"`
	IsAdmin            bool       `json:"-" db:",default"`
	AdminRoleID        *int64     `json:"-"`
	AdminActive        bool       `json:"-" db:",default"`
	AdminAccessVersion int64      `json:"-" db:",default"`
	AdminLocale        string     `json:"-" db:",default"`
	AdminAvatarVersion *string    `json:"-"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

func (u User) AuthIdentifier() string {
	return strconv.FormatInt(u.ID, 10)
}

func (u User) AuthPassword() string {
	return u.Password
}

func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}
	return *u.RememberToken
}

func AccessAdmin(_ context.Context, user *User) error {
	return auth.Allow(user.CanAccessAdmin())
}

func (u *User) CanAccessAdmin() bool {
	return u != nil && u.IsAdmin && u.AdminActive && u.AdminRoleID != nil
}

func CurrentUser(ctx context.Context) *User {
	return auth.User[User](ctx)
}

type AdminUsers struct {
	auth.ModelUsers[User]
}

const OwnerRoleID int64 = 1

func (AdminUsers) Find(ctx context.Context, id string) (*User, error) {
	user, err := model.Query[User]().Where("is_admin", "=", true).Where("admin_active", "=", true).Find(ctx, id)
	return auth.Found(&user, err)
}

func (AdminUsers) FindForLogin(ctx context.Context, email string) (*User, error) {
	user, err := model.Query[User]().Where("email", "=", email).Where("is_admin", "=", true).Where("admin_active", "=", true).First(ctx)
	return auth.Found(&user, err)
}

func (u AdminUsers) FindByEmail(ctx context.Context, email string) (*User, error) {
	return u.FindForLogin(ctx, email)
}

var ErrAdminCredentialsChanged = errors.New("le credenziali dell’amministratore sono cambiate")

func (AdminUsers) UpdatePassword(ctx context.Context, user *User, hashed string) error {
	count, err := model.Query[User]().Where("id", "=", user.ID).
		Where("is_admin", "=", true).Where("admin_active", "=", true).
		Where("admin_access_version", "=", user.AdminAccessVersion).Where("password", "=", user.Password).
		Update(ctx, db.Values{"password": hashed, "admin_access_version": user.AdminAccessVersion + 1, "remember_token": nil})
	if err != nil {
		return err
	}
	if count != 1 {
		return ErrAdminCredentialsChanged
	}
	return nil
}
