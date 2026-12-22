package mails

import (
	"context"
	"go.laravel.com/lang"

	"go.laravel.com/mail"
)

type SMTPTestMessage struct {
	Subject string
	Text    string
	HTML    string
	Inline  map[string]mail.Attachment `json:",omitempty"`
}

func TestMessage(ctx context.Context, sample mail.Message, locale, notice string) SMTPTestMessage {
	ctx = mailContext(ctx, locale)
	return SMTPTestMessage{Subject: lang.Get(ctx, "[Test] ") + sample.Subject, Text: notice + "\n\n" + sample.Text, HTML: sample.HTML, Inline: sample.Inline}
}

func (m SMTPTestMessage) Build(ctx context.Context) mail.Message {
	return mail.Message{Subject: m.Subject, Text: m.Text, HTML: m.HTML, Inline: m.Inline}
}
