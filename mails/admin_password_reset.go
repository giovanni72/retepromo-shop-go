package mails

import "go.laravel.com/mail"

type AdminPasswordReset struct {
	URL string
}

func (m AdminPasswordReset) Build() mail.Message {
	return mail.Message{
		Subject: "Reimposta la password di amministrazione",
		View:    "mails.admin-password-reset",
		Data:    m,
	}
}
