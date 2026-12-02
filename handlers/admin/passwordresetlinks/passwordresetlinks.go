package passwordresetlinks

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/mail"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/mails"
	"app/models"
)

type RequestLink struct {
	Email string `json:"email" transform:"lowercase"`
}

func (f *RequestLink) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Email,
		rule.Required.Message("Inserisci l’indirizzo email."),
		rule.Email.Message("Inserisci un indirizzo email valido."),
	))
}

func Create(r *web.Request) *web.Response {
	return inertia.Render("Admin/ForgotPassword")
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[RequestLink]()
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
