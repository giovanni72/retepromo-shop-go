package mails

import (
	"context"

	"go.laravel.com/mail"
)

type CustomerVerification struct {
	Layout  Layout `json:"-"`
	URL     string
	Locale  string `json:",omitempty"`
	English bool
}

func (m CustomerVerification) Build(ctx context.Context) mail.Message {
	locale := mailLocale(m.Locale)
	if m.Locale == "" && m.English {
		locale = "en"
	}
	ctx = m.Layout.localizedContext(ctx, locale)
	subject := mailText(ctx, "Email · Verify your email address")
	return m.Layout.Action(ctx, locale, subject, mailText(ctx, "Verify your email address to finish creating your account."), mailText(ctx, "Verify email"), m.URL,
		mailText(ctx, "This link expires in 60 minutes.\nIf you didn’t create an account, you can ignore this email."))
}

type CustomerPasswordReset struct {
	Layout  Layout `json:"-"`
	URL     string
	Locale  string `json:",omitempty"`
	English bool
}

func (m CustomerPasswordReset) Build(ctx context.Context) mail.Message {
	locale := mailLocale(m.Locale)
	if m.Locale == "" && m.English {
		locale = "en"
	}
	ctx = m.Layout.localizedContext(ctx, locale)
	subject := mailText(ctx, "Reset your account password")
	return m.Layout.Action(ctx, locale, subject, mailText(ctx, "We received a request to reset the password for your account."), mailText(ctx, "Email · Reset password"), m.URL,
		mailText(ctx, "This link expires in 60 minutes and can be used once.\nIf you didn’t request a reset, you can ignore this email."))
}
