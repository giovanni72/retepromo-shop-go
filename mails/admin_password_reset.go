package mails

import (
	"context"

	"go.laravel.com/mail"
)

type AdminPasswordReset struct {
	Layout  Layout `json:"-"`
	URL     string
	Locale  string `json:",omitempty"`
	English bool
}

func (m AdminPasswordReset) Build(ctx context.Context) mail.Message {
	locale := mailLocale(m.Locale)
	if m.Locale == "" && m.English {
		locale = "en"
	}
	ctx = m.Layout.localizedContext(ctx, locale)
	subject := mailText(ctx, "Reset your administrator password")
	return m.Layout.Action(ctx, locale, subject, mailText(ctx, "We received a request to reset the password for your administrator account."), mailText(ctx, "Email · Reset password"), m.URL,
		mailText(ctx, "The link is valid for 60 minutes and can be used once.\nYou can ignore this email if you did not request a reset."))
}
