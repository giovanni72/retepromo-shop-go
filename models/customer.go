package models

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"
)

type CustomerType string

const (
	PrivateCustomer  CustomerType = "private"
	BusinessCustomer CustomerType = "business"
)

type Customer struct {
	PreferredLocale         string       `json:"-" db:"preferred_locale"`
	ID                      int64        `json:"id"`
	FirstName               string       `json:"first_name"`
	LastName                string       `json:"last_name"`
	Email                   string       `json:"email"`
	Phone                   *string      `json:"phone"`
	CustomerType            CustomerType `json:"customer_type" db:",default"`
	Active                  bool         `json:"-" db:",default"`
	Revision                int64        `json:"-" db:",default"`
	AccessVersion           int64        `json:"-" db:",default"`
	BillingRevisionFloor    int64        `json:"-" db:",default"`
	GroupID                 int64        `json:"-" db:",default"`
	EmailVerifiedAt         *time.Time   `json:"email_verified_at"`
	EmailVerificationExempt bool         `json:"-" db:",default"`
	Password                string       `json:"-"`
	RememberToken           *string      `json:"-"`
	CreatedAt               time.Time    `json:"created_at"`
	UpdatedAt               time.Time    `json:"updated_at"`
}

func (c Customer) AuthIdentifier() string {
	return strconv.FormatInt(c.ID, 10)
}

func (c Customer) AuthPassword() string {
	return c.Password
}

func (c Customer) AuthRememberToken() string {
	if c.RememberToken == nil {
		return ""
	}
	return *c.RememberToken
}

func (c Customer) HasVerifiedEmail() bool {
	return c.EmailVerifiedAt != nil
}

func (c Customer) EmailForVerification() string {
	return c.Email
}

func CurrentCustomer(ctx context.Context) *Customer {
	return auth.User[Customer](ctx)
}

func (c *Customer) MailAddress() mail.Address {
	return mail.Address{Name: strings.TrimSpace(c.FirstName + " " + c.LastName), Email: c.Email}
}

func (c *Customer) CanUseAccount() bool {
	return c != nil && (c.EmailVerifiedAt != nil || c.EmailVerificationExempt)
}

type CustomerAddress struct {
	ID         int64     `json:"id"`
	CustomerID int64     `json:"customer_id"`
	Customer   *Customer `json:"customer,omitzero" model:"belongs_to"`
}

// Keep the ownership constraint when projecting dynamic shipping fields.
func CustomerAddresses(customerID int64) *db.Query {
	return model.Query[CustomerAddress]().WhereBelongsTo(&Customer{ID: customerID}).Select()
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

func (u CustomerUsers) FindByEmail(ctx context.Context, email string) (*Customer, error) {
	return u.FindForLogin(ctx, email)
}

type passwordVersionKey struct{}

var ErrCustomerAccessChanged = errors.New("customer access changed")

func WithCustomerPasswordVersion(ctx context.Context, version int64) context.Context {
	return context.WithValue(ctx, passwordVersionKey{}, version)
}

func (CustomerUsers) UpdatePassword(ctx context.Context, customer *Customer, hashed string) error {
	if expected, ok := ctx.Value(passwordVersionKey{}).(int64); ok && expected != customer.AccessVersion {
		return ErrCustomerAccessChanged
	}
	count, err := db.Table("customers").WhereEq("id", customer.ID).WhereEq("active", true).
		WhereEq("access_version", customer.AccessVersion).WhereEq("password", customer.Password).Update(ctx, db.Values{
		"password": hashed, "remember_token": nil, "updated_at": date.Now(ctx),
		"access_version": customer.AccessVersion + 1, "revision": db.Raw("revision + 1"),
	})
	if err != nil {
		return err
	}
	if count != 1 {
		return ErrCustomerAccessChanged
	}
	customer.Password, customer.RememberToken = hashed, nil
	customer.AccessVersion++
	return nil
}

func (CustomerUsers) MarkEmailAsVerified(ctx context.Context, customer *Customer) error {
	now := date.Now(ctx)
	count, err := db.Table("customers").WhereEq("id", customer.ID).WhereEq("active", true).
		WhereEq("email", customer.Email).WhereEq("access_version", customer.AccessVersion).
		Update(ctx, db.Values{"email_verified_at": now, "updated_at": now})
	if err != nil {
		return err
	}
	if count != 1 {
		return auth.ErrInvalidVerificationLink
	}
	customer.EmailVerifiedAt, customer.UpdatedAt = &now, now
	return nil
}
