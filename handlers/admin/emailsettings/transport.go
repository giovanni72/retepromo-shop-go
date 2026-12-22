package emailsettings

import (
	"context"
	"errors"
	"fmt"
	netmail "net/mail"
	"net/netip"
	"regexp"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/mails"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/checkout"
	"app/support/operationlog"
)

func UpdateTransport(r *web.Request) *web.Response {
	if !mails.ManagedMailer(r) {
		return web.Abort(403)
	}
	var input struct {
		Revision       *int64 `json:"revision"`
		Enabled        bool   `json:"enabled"`
		Host           string `json:"host"`
		Port           int    `json:"port"`
		Security       string `json:"security"`
		Username       string `json:"username"`
		Password       string `json:"password"`
		ClearPassword  bool   `json:"clear_password"`
		TimeoutSeconds int    `json:"timeout_seconds"`
		SenderEmail    string `json:"sender_email"`
		SenderName     string `json:"sender_name"`
		ReplyTo        string `json:"reply_to"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	input.Host = strings.ToLower(strings.TrimSuffix(input.Host, "."))
	var invalid validation.Errors
	if input.Revision == nil || *input.Revision < 0 {
		invalid.Add("revision", lang.Get(r, "Reload the SMTP settings."))
	}
	if (input.Enabled || input.Host != "") && !smtpHost(input.Host) {
		invalid.Add("host", lang.Get(r, "Enter the name or IP address of the SMTP server."))
	}
	if input.Port < 1 || input.Port > 65535 {
		invalid.Add("port", lang.Get(r, "Enter a port from 1 to 65535."))
	}
	switch input.Security {
	case "tls", "starttls":
	case "local":
		if input.Host != "127.0.0.1" && input.Host != "::1" {
			invalid.Add("host", lang.Get(r, "For the local connection use 127.0.0.1 or ::1."))
		}
		if input.Username != "" || input.Password != "" {
			invalid.Add("username", lang.Get(r, "The local connection does not use credentials."))
		}
	default:
		invalid.Add("security", lang.Get(r, "Choose a connection mode."))
	}
	if input.TimeoutSeconds < 3 || input.TimeoutSeconds > 25 {
		invalid.Add("timeout_seconds", lang.Get(r, "Enter a time from 3 to 25 seconds."))
	}
	if (input.Enabled || input.SenderEmail != "") && !mailboxAddress(input.SenderEmail) {
		invalid.Add("sender_email", lang.Get(r, "Enter the sender's address."))
	}
	if input.ReplyTo != "" && !mailboxAddress(input.ReplyTo) {
		invalid.Add("reply_to", lang.Get(r, "Enter a valid address for answers."))
	}
	catalog.CheckText(&invalid, "username", input.Username, 254, false, false)
	catalog.CheckText(&invalid, "sender_name", input.SenderName, 120, false, false)
	if len(input.Password) > 1024 || strings.ContainsAny(input.Password, "\x00\r\n") || (input.ClearPassword && input.Password != "") {
		invalid.Add("password", lang.Get(r, "Choose whether to enter a new password or remove the saved password."))
	}
	if input.Password != "" && input.Username == "" {
		invalid.Add("username", lang.Get(r, "Enter the username for the SMTP password."))
	}
	if len(invalid) != 0 {
		return web.InvalidErrors(invalid)
	}
	settings := mails.SMTPSettings{Revision: *input.Revision, Enabled: input.Enabled, Host: input.Host, Port: input.Port,
		Security: input.Security, Username: input.Username, TimeoutSeconds: input.TimeoutSeconds,
		SenderEmail: input.SenderEmail, SenderName: input.SenderName, ReplyTo: input.ReplyTo}
	store := services.From(r).SMTP
	err := operationlog.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.EmailWrite); err != nil {
			return err
		}
		return store.Save(ctx, settings, input.Password, input.ClearPassword)
	})
	switch {
	case errors.Is(err, mails.ErrSMTPRevision):
		return web.Invalid("revision", lang.Get(r, "SMTP settings have changed. Charge and try again."))
	case errors.Is(err, mails.ErrSMTPCredential):
		return web.Invalid("password", lang.Get(r, "Enter the SMTP password or remove the credentials."))
	case errors.Is(err, mails.ErrSMTPKey):
		return web.Invalid("password", lang.Get(r, "Check the private application key or enter a new SMTP password."))
	case err != nil:
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Configuration SMTP updated."))
	return web.RedirectRoute("settings.email", "view", "transport")
}

func CheckTransport(r *web.Request) *web.Response {
	if !mails.ManagedMailer(r) {
		return web.Abort(403)
	}
	if err := services.From(r).SMTP.Check(r); err != nil {
		return web.Invalid("connection", mails.SMTPCheckError(err))
	}
	inertia.Flash(r, "toast", lang.Get(r, "Verified SMTP connection."))
	return web.RedirectRoute("settings.email", "view", "transport")
}

func SendTest(r *web.Request) *web.Response {
	if !mails.ManagedMailer(r) {
		return web.Abort(403)
	}
	var input struct {
		Key       string `json:"key"`
		Recipient string `json:"recipient"`
		Template  string `json:"template"`
		Locale    string `json:"locale"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	var invalid validation.Errors
	if !mailboxAddress(input.Recipient) {
		invalid.Add("recipient", lang.Get(r, "Enter a valid email address."))
	}
	if !validTemplate(input.Template) {
		invalid.Add("template", lang.Get(r, "Choose a test model."))
	}
	if input.Locale != "it" && input.Locale != "en" {
		invalid.Add("locale", lang.Get(r, "Choose Italian or English."))
	}
	if !smtpTestKey.MatchString(input.Key) {
		invalid.Add("key", lang.Get(r, "Reload the page and try again."))
	}
	if len(invalid) != 0 {
		return web.InvalidErrors(invalid)
	}
	user := models.CurrentUser(r)
	store := services.From(r).SMTP
	id, err := db.TransactionValue(r, func(ctx context.Context) (int64, error) {
		if _, err := adminaccess.LockActor(ctx, user, adminaccess.EmailWrite); err != nil {
			return 0, err
		}
		revision, err := store.TestRevision(ctx)
		if err != nil {
			return 0, err
		}
		layout, err := mails.LoadLayout(ctx)
		if err != nil {
			return 0, err
		}
		layout.TestNotice = "Questo messaggio contiene dati dimostrativi."
		if input.Locale == "en" {
			layout.TestNotice = "This message contains sample data."
		}
		synthetic := mails.TestMessage(ctx, sample(ctx, input.Template, input.Locale, layout), input.Locale, layout.TestNotice)
		return checkout.QueueEmailTest(ctx, fmt.Sprintf("%d:%s", user.ID, input.Key), input.Recipient, input.Locale, revision, synthetic)
	})
	switch {
	case errors.Is(err, mails.ErrSMTPInactive), errors.Is(err, mails.ErrSMTPPaused), errors.Is(err, mails.ErrSMTPKey):
		return web.Invalid("recipient", lang.Get(r, "Enable and verify SMTP transport to send a test message."))
	case err != nil:
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Message of trial agreed."))
	return web.RedirectRoute("settings.email", "view", "log", "notification", id)
}

var smtpDNSLabel = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
var smtpTestKey = regexp.MustCompile(`^[A-Z2-7]{26,64}$`)

func smtpHost(host string) bool {
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.Zone() == "" && (ip.IsGlobalUnicast() || ip.IsLoopback())
	}
	if len(host) > 253 {
		return false
	}
	for label := range strings.SplitSeq(host, ".") {
		if !smtpDNSLabel.MatchString(label) {
			return false
		}
	}
	return true
}

func mailboxAddress(value string) bool {
	if len(value) > 254 || value == "" {
		return false
	}
	address, err := netmail.ParseAddress(value)
	return err == nil && address.Address == value
}
