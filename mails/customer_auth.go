package mails

import (
	"context"
	"go.laravel.com/lang"

	"go.laravel.com/mail"
)

type CustomerVerification struct {
	Layout  Layout `json:"-"`
	URL     string
	English bool
}

func (m CustomerVerification) Build(ctx context.Context) mail.Message {
	locale := "it"
	if m.English {
		locale = "en"
	}
	ctx = mailContext(ctx, locale)
	subject := lang.Get(ctx, "Email · Verify your email address")
	return m.Layout.Action(ctx, locale, subject, lang.Get(ctx, "Verify your email address to finish creating your account."), lang.Get(ctx, "Verify email"), m.URL,
		lang.Get(ctx, "This link expires in 60 minutes.\nIf you didn’t create an account, you can ignore this email."))
}

type CustomerPasswordReset struct {
	Layout  Layout `json:"-"`
	URL     string
	English bool
}

func (m CustomerPasswordReset) Build(ctx context.Context) mail.Message {
	locale := "it"
	if m.English {
		locale = "en"
	}
	ctx = mailContext(ctx, locale)
	subject := lang.Get(ctx, "Reset your account password")
	return m.Layout.Action(ctx, locale, subject, lang.Get(ctx, "We received a request to reset the password for your account."), lang.Get(ctx, "Email · Reset password"), m.URL,
		lang.Get(ctx, "This link expires in 60 minutes and can be used once.\nIf you didn’t request a reset, you can ignore this email."))
}
