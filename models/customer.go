package models

import (
	"context"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/mail"
	"go.laravel.com/model"
)

type CustomerType string

const (
	PrivateCustomer  CustomerType = "private"
	BusinessCustomer CustomerType = "business"
)

type Customer struct {
	ID              int64        `json:"id"`
	FirstName       string       `json:"first_name"`
	LastName        string       `json:"last_name"`
	Email           string       `json:"email"`
	Phone           *string      `json:"phone"`
	CustomerType    CustomerType `json:"customer_type" db:",default"`
	Active          bool         `json:"-" db:",default"`
	Revision        int64        `json:"-" db:",default"`
	GroupID         int64        `json:"-" db:",default"`
	EmailVerifiedAt *time.Time   `json:"email_verified_at"`
	Password        string       `json:"-"`
	RememberToken   *string      `json:"-"`
	CreatedAt       time.Time    `json:"created_at"`
	UpdatedAt       time.Time    `json:"updated_at"`
}

func CurrentCustomer(ctx context.Context) *Customer {
	return auth.User[Customer](ctx)
}

func (c *Customer) MailAddress() mail.Address {
	return mail.Address{Name: strings.TrimSpace(c.FirstName + " " + c.LastName), Email: c.Email}
}

type CustomerUsers struct {
	auth.ModelUsers[Customer]
}

func (CustomerUsers) Find(ctx context.Context, id string) (*Customer, error) {
	customer, err := model.Query[Customer]().WhereEq("active", true).Find(ctx, id)
	return auth.Found(&customer, err)
}

func (CustomerUsers) FindForLogin(ctx context.Context, email string) (*Customer, error) {
	customer, err := model.Query[Customer]().WhereEq("active", true).WhereEq("email", email).First(ctx)
	return auth.Found(&customer, err)
}
