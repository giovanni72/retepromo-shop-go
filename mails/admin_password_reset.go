package mails

import (
	"context"
	"go.laravel.com/lang"

	"go.laravel.com/mail"
)

type AdminPasswordReset struct {
	Layout  Layout `json:"-"`
	URL     string
	English bool
}

func (m AdminPasswordReset) Build(ctx context.Context) mail.Message {
	locale := "it"
	if m.English {
		locale = "en"
	}
	ctx = mailContext(ctx, locale)
	subject := lang.Get(ctx, "Reset your administrator password")
	return m.Layout.Action(ctx, locale, subject, lang.Get(ctx, "We received a request to reset the password for your administrator account."), lang.Get(ctx, "Email · Reset password"), m.URL,
		lang.Get(ctx, "The link is valid for 60 minutes and can be used once.\nYou can ignore this email if you did not request a reset."))
}
