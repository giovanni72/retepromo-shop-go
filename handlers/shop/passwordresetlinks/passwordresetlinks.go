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
)

func Create(r *web.Request) *web.Response {
	return inertia.Render("Shop/Auth/ForgotPassword")
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[authforms.RequestLink]()
	if err != nil {
		return web.Fail(err)
	}

	if err := auth.SendResetLinkWith(r, form.Email, queueResetEmail); err != nil {
		r.Report(err)
	}

	return web.RedirectRoute("password.request").With("status",
		"Se l’indirizzo è associato a un account, riceverai un’email per reimpostare la password.")
}

func queueResetEmail(ctx context.Context, user *models.Customer, link string) error {
	return mail.To(user).Queue(ctx, mails.CustomerPasswordReset{URL: link})
}
