package models

import (
	"context"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/mail"
)

type Customer struct {
	ID              int64      `json:"id"`
	FirstName       string     `json:"first_name"`
	LastName        string     `json:"last_name"`
	Email           string     `json:"email"`
	Phone           *string    `json:"phone"`
	EmailVerifiedAt *time.Time `json:"email_verified_at"`
	Password        string     `json:"-"`
	RememberToken   *string    `json:"-"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

func CurrentCustomer(ctx context.Context) *Customer {
	return auth.User[Customer](ctx)
}

func (c *Customer) MailAddress() mail.Address {
	return mail.Address{Name: c.FirstName + " " + c.LastName, Email: c.Email}
}
