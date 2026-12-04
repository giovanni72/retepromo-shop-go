package customerregistration

import (
	"context"
	"errors"
	"net/netip"
	"net/url"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/mails"
	"app/models"
	"app/services"
	"app/support/customergroups"
)

type Mode string

const (
	Session      Mode = "session"
	Immediate    Mode = "immediate"
	Confirmation Mode = "confirmation"
)

type Settings struct {
	Mode     Mode  `json:"mode"`
	Revision int64 `json:"revision"`
}

var SettingsTable = db.Table("customer_registration_settings")
var customers = db.Table("customers")

var ErrConfirmationUnavailable = errors.New("customer activation email unavailable")

func LoadSettings(ctx context.Context) (Settings, error) {
	return SettingsTable.Find[Settings](ctx, 1)
}

func Register(ctx context.Context, customer *models.Customer) (Mode, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (Mode, error) {
		settings, err := SettingsTable.SharedLock().Find[Settings](ctx, 1)
		if err != nil {
			return "", err
		}
		var origin string
		if settings.Mode == Confirmation {
			origin, err = confirmationOrigin(ctx)
			if err != nil {
				return "", err
			}
		}
		customer.Active = settings.Mode != Confirmation
		customer.EmailVerificationExempt = settings.Mode == Immediate
		customer.GroupID, err = customergroups.Configuration.SharedLock().Value[int64](ctx, "default_customer_group_id")
		if err != nil {
			return "", err
		}
		now := date.Now(ctx)
		customer.CreatedAt, customer.UpdatedAt = now, now
		customer.ID, err = customers.InsertGetID(ctx, db.Values{"email": customer.Email, "password": customer.Password,
			"first_name": customer.FirstName, "last_name": customer.LastName, "phone": customer.Phone,
			"customer_type": customer.CustomerType, "active": customer.Active, "email_verification_exempt": customer.EmailVerificationExempt, "group_id": customer.GroupID,
			"created_at": customer.CreatedAt, "updated_at": customer.UpdatedAt})
		if err != nil {
			return "", err
		}
		if settings.Mode == Confirmation {
			if err := issue(ctx, *customer, origin); err != nil {
				return "", err
			}
		}
		return settings.Mode, nil
	})
}

func CheckConfirmationMail(ctx context.Context) error {
	_, err := confirmationOrigin(ctx)
	return err
}

func confirmationOrigin(ctx context.Context) (string, error) {
	origin, err := url.Parse(config.From(ctx).App.URL)
	if err != nil || origin.Hostname() == "" || origin.User != nil || origin.RawQuery != "" ||
		origin.Fragment != "" || (origin.Path != "" && origin.Path != "/") {
		return "", ErrConfirmationUnavailable
	}
	host := origin.Hostname()
	ip, _ := netip.ParseAddr(host)
	if origin.Scheme != "https" && !(origin.Scheme == "http" && (host == "localhost" || ip.IsLoopback())) {
		return "", ErrConfirmationUnavailable
	}
	if !mails.ManagedMailer(ctx) {
		return "", ErrConfirmationUnavailable
	}
	if _, err := services.From(ctx).SMTP.TestRevision(ctx); err != nil {
		return "", errors.Join(ErrConfirmationUnavailable, err)
	}
	return (&url.URL{Scheme: origin.Scheme, Host: origin.Host}).String(), nil
}
