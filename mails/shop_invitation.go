package mails

import (
	"context"
	"go.laravel.com/mail"
)

type ShopInvitation struct {
	Layout            Layout
	Name, URL, Locale string
	Handover          bool
}

func (m ShopInvitation) Build(ctx context.Context) mail.Message {
	subject, intro, button := "Il tuo negozio è pronto per essere configurato!", "Abbiamo creato il negozio "+m.Name+". Scegli le credenziali e completa la configurazione iniziale.", "Configura il tuo negozio"
	extra := "Il link è personale, monouso e valido per 24 ore. Se è scaduto, chiedi un nuovo invito."
	if m.Handover {
		subject, intro, button = "Il tuo negozio è pronto!", "Abbiamo configurato il negozio "+m.Name+". Scegli la tua password personale per accedere al pannello di amministrazione.", "Imposta la password e accedi"
	}
	if m.Locale == "en" {
		extra = "This personal link can be used once within 24 hours. If it expires, request another invitation."
		subject, intro, button = "Your store is ready for setup!", "We created your store "+m.Name+". Choose your credentials and complete the initial configuration.", "Set up your store"
		if m.Handover {
			subject, intro, button = "Your store is ready!", "We set up your store "+m.Name+". Choose a personal password to access the admin panel.", "Set your password and sign in"
		}
	}
	return m.Layout.Action(m.Locale, subject, intro, button, m.URL, extra)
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
