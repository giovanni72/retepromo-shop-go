package passwordresetlinks

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/mail"
	"go.laravel.com/web"

	"app/handlers/authforms"
	"app/mails"
	"app/models"
	"app/support/customerrecords"
	"app/support/shoplocale"
)

func Create(r *web.Request) *web.Response {
	return authforms.Page(r, "Shop/Auth/ForgotPassword", inertia.Props{"oldEmail": authforms.OldText(r, "email")})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[authforms.RequestLink]()
	if err != nil {
		return web.Fail(err)
	}

	if err := auth.SendResetLinkWith(r, form.Email, queueResetEmail); err != nil {
		r.Report(err)
	}

	return shoplocale.Redirect(r, "password.request").With("status",
		shoplocale.Text(r, "Se l’indirizzo è associato a un account, riceverai un’email per reimpostare la password.",
			"If the address is associated with an account, you’ll receive an email to reset your password."))
}

func queueResetEmail(ctx context.Context, user *models.Customer, link string) error {
	link, err := customerrecords.ScopeSelfReset(ctx, user, link)
	if err != nil {
		return err
	}
	layout, err := mails.LoadLayout(ctx)
	if err != nil {
		return err
	}
	return mail.To(user).Queue(ctx, mails.CustomerPasswordReset{Layout: layout, URL: link, English: shoplocale.Current(ctx) == "en"})
}
