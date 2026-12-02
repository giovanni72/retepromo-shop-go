package models

import (
	"context"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/model"
)

type User struct {
	ID              int64      `json:"id"`
	Name            string     `json:"name"`
	Email           string     `json:"email"`
	EmailVerifiedAt *time.Time `json:"email_verified_at"`
	Password        string     `json:"-"`
	RememberToken   *string    `json:"-"`
	IsAdmin         bool       `json:"-" db:",default"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

func AccessAdmin(user *User) error {
	return auth.Allow(user.IsAdmin)
}

func CurrentUser(ctx context.Context) *User {
	return auth.User[User](ctx)
}

type AdminUsers struct {
	auth.ModelUsers[User]
}

func (AdminUsers) FindForLogin(ctx context.Context, email string) (*User, error) {
	user, err := model.Query[User]().Where("email", "=", email).Where("is_admin", "=", true).First(ctx)
	return auth.Found(&user, err)
}
