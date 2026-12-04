package mails

import (
	"html"
	"strings"

	"go.laravel.com/mail"
)

type SMTPTestMessage struct {
	Subject string
	Text    string
	HTML    string
}

func TestMessage(sample mail.Message, locale string) SMTPTestMessage {
	prefix := "[Prova] "
	intro := "Questo messaggio contiene dati dimostrativi."
	if locale == "en" {
		prefix = "[Test] "
		intro = "This message contains sample data."
	}
	body := strings.Replace(sample.HTML, "<body>", "<body><p>"+html.EscapeString(intro)+"</p>", 1)
	return SMTPTestMessage{Subject: prefix + sample.Subject, Text: intro + "\n\n" + sample.Text, HTML: body}
}

func (m SMTPTestMessage) Build() mail.Message {
	return mail.Message{Subject: m.Subject, Text: m.Text, HTML: m.HTML}
}
