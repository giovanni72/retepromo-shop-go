package mails

import (
	"context"
	"go.laravel.com/lang"

	"go.laravel.com/mail"
)

type CustomerActivation struct {
	Layout Layout `json:"-"`
	URL    string
	Locale string
}

func (m CustomerActivation) Build(ctx context.Context) mail.Message {
	ctx = mailContext(ctx, m.Locale)
	title := lang.Get(ctx, "Activate your account")
	intro := lang.Get(ctx, "Confirm your email address to activate your account.")
	expires := lang.Get(ctx, "The link is valid for 24 hours.")
	ignore := lang.Get(ctx, "If you did not sign up, you can ignore this email.")
	return m.Layout.Action(ctx, m.Locale, title, intro, title, m.URL, expires+"\n"+ignore)
}
