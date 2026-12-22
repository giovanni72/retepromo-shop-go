package mails

import (
	"context"
	"fmt"
	"go.laravel.com/lang"
	"go.laravel.com/mail"
)

type ShopInvitation struct {
	Layout            Layout
	Name, URL, Locale string
	Handover          bool
}

func (m ShopInvitation) Build(ctx context.Context) mail.Message {
	ctx = mailContext(ctx, m.Locale)
	subject := lang.Get(ctx, "Your store is ready for setup!")
	intro := fmt.Sprintf(lang.Get(ctx, "We created your store %s. Choose your credentials and complete the initial configuration."), m.Name)
	button := lang.Get(ctx, "Set up your store")
	extra := lang.Get(ctx, "This personal link can be used once within 24 hours. If it expires, request another invitation.")
	if m.Handover {
		subject = lang.Get(ctx, "Your store is ready!")
		intro = fmt.Sprintf(lang.Get(ctx, "We set up your store %s. Choose a personal password to access the admin panel."), m.Name)
		button = lang.Get(ctx, "Set your password and sign in")
	}
	return m.Layout.Action(ctx, m.Locale, subject, intro, button, m.URL, extra)
}

func (s SMTPStore) SendShopInvitation(ctx context.Context, email, name, link string, handover bool) error {
	revision, err := s.TestRevision(ctx)
	if err != nil {
		return err
	}
	layout, err := LoadLayout(ctx)
	if err != nil {
		return err
	}
	return mail.To(mail.Addr(email)).Send(WithSMTPRevision(ctx, revision), ShopInvitation{Layout: layout, Name: name, URL: link, Locale: "it", Handover: handover})
}
