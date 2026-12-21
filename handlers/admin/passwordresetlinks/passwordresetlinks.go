package passwordresetlinks

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/mail"
	"go.laravel.com/web"

	"app/handlers/authforms"
	"app/mails"
	"app/models"
	"app/support/adminaccess"
)

func Create(r *web.Request) *web.Response {
	return authforms.Page(r, "Admin/ForgotPassword", inertia.Props{"oldEmail": authforms.OldText(r, "email")})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[authforms.RequestLink]()
	if err != nil {
		return web.Fail(err)
	}

	err = db.Transaction(r, func(ctx context.Context) error {
		// Keep link issuance and credential changes in order for this account.
		_, err := adminaccess.Users.WhereEq("email", form.Email).
			WhereEq("is_admin", true).WhereEq("admin_active", true).
			LockForUpdate().First[models.User](ctx)
		if db.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		return auth.SendResetLinkWith(r.WithContext(ctx), form.Email, queueResetEmail)
	})
	if err != nil {
		r.Report(err)
	}

	return web.RedirectRoute("password.request").With("status", adminaccess.Text(r,
		"Se l’indirizzo è associato a un amministratore, riceverai un’email per reimpostare la password.",
		"If the address belongs to an administrator, you will receive a password reset email."))
}

func queueResetEmail(ctx context.Context, user *models.User, link string) error {
	layout, err := mails.LoadLayout(ctx)
	if err != nil {
		return err
	}
	message := mails.AdminPasswordReset{Layout: layout, URL: link, English: user.AdminLocale == "en"}
	return mail.To(mail.Address{Name: user.Name, Email: user.Email}).Queue(ctx, message)
}
