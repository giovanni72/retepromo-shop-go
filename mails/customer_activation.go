package mails

import (
	"context"

	"go.laravel.com/mail"
)

type CustomerActivation struct {
	Layout Layout `json:"-"`
	URL    string
	Locale string
}

func (m CustomerActivation) Build(ctx context.Context) mail.Message {
	ctx = m.Layout.localizedContext(ctx, m.Locale)
	title := mailText(ctx, "Activate your account")
	intro := mailText(ctx, "Confirm your email address to activate your account.")
	expires := mailText(ctx, "The link is valid for 24 hours.")
	ignore := mailText(ctx, "If you did not sign up, you can ignore this email.")
	return m.Layout.Action(ctx, m.Locale, title, intro, title, m.URL, expires+"\n"+ignore)
}
