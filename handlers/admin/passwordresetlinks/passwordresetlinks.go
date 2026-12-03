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
	return inertia.Render("Admin/ForgotPassword")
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
		"Se l’indirizzo è associato a un amministratore, riceverai un’email per reimpostare la password.")
}

func queueResetEmail(ctx context.Context, user *models.User, link string) error {
	return mail.To(mail.Address{Name: user.Name, Email: user.Email}).Queue(ctx, mails.AdminPasswordReset{URL: link})
}
