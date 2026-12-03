package verification

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/mail"
	"go.laravel.com/web"

	"app/mails"
	"app/models"
)

func Create(r *web.Request) *web.Response {
	if models.CurrentCustomer(r).EmailVerifiedAt != nil {
		return web.RedirectRoute("dashboard")
	}
	return inertia.Render("Shop/Auth/VerifyEmail", inertia.Props{"email": models.CurrentCustomer(r).Email})
}

func Store(r *web.Request) *web.Response {
	if _, err := auth.VerifyEmail[models.Customer](r); err != nil {
		return web.Fail(err)
	}
	return auth.RedirectIntendedRoute("dashboard")
}

func Resend(r *web.Request) *web.Response {
	customer := models.CurrentCustomer(r)
	if customer.EmailVerifiedAt != nil {
		return web.RedirectRoute("dashboard")
	}
	if err := SendLink(r, customer); err != nil {
		return web.Fail(err)
	}
	return web.RedirectRoute("verification.notice").With("status", "Ti abbiamo inviato un nuovo link di verifica.")
}

func SendLink(r *web.Request, customer *models.Customer) error {
	return auth.SendVerificationLinkWith(r, customer, func(ctx context.Context, customer *models.Customer, link string) error {
		return mail.To(customer).Queue(ctx, mails.CustomerVerification{URL: link})
	})
}
