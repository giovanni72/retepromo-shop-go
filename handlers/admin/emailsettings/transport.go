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
		invalid.Add("revision", "Ricarica le impostazioni SMTP.")
	}
	if (input.Enabled || input.Host != "") && !smtpHost(input.Host) {
		invalid.Add("host", "Inserisci il nome o l’indirizzo IP del server SMTP.")
	}
	if input.Port < 1 || input.Port > 65535 {
		invalid.Add("port", "Inserisci una porta da 1 a 65535.")
	}
	switch input.Security {
	case "tls", "starttls":
	case "local":
		if input.Host != "127.0.0.1" && input.Host != "::1" {
			invalid.Add("host", "Per la connessione locale usa 127.0.0.1 o ::1.")
		}
		if input.Username != "" || input.Password != "" {
			invalid.Add("username", "La connessione locale non usa credenziali.")
		}
	default:
		invalid.Add("security", "Scegli una modalità di connessione.")
	}
	if input.TimeoutSeconds < 3 || input.TimeoutSeconds > 25 {
		invalid.Add("timeout_seconds", "Inserisci un tempo da 3 a 25 secondi.")
	}
	if (input.Enabled || input.SenderEmail != "") && !mailboxAddress(input.SenderEmail) {
		invalid.Add("sender_email", "Inserisci l’indirizzo del mittente.")
	}
	if input.ReplyTo != "" && !mailboxAddress(input.ReplyTo) {
		invalid.Add("reply_to", "Inserisci un indirizzo valido per le risposte.")
	}
	catalog.CheckText(&invalid, "username", input.Username, 254, false, false)
	catalog.CheckText(&invalid, "sender_name", input.SenderName, 120, false, false)
	if len(input.Password) > 1024 || strings.ContainsAny(input.Password, "\x00\r\n") || (input.ClearPassword && input.Password != "") {
		invalid.Add("password", "Scegli se inserire una password nuova oppure rimuovere quella salvata.")
	}
	if input.Password != "" && input.Username == "" {
		invalid.Add("username", "Inserisci il nome utente per la password SMTP.")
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
		return web.Invalid("revision", "Le impostazioni SMTP sono cambiate. Ricarica e riprova.")
	case errors.Is(err, mails.ErrSMTPCredential):
		return web.Invalid("password", "Inserisci la password SMTP oppure rimuovi le credenziali.")
	case errors.Is(err, mails.ErrSMTPKey):
		return web.Invalid("password", "Verifica la chiave privata dell’applicazione o inserisci una nuova password SMTP.")
	case err != nil:
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Configurazione SMTP aggiornata.")
	return web.RedirectRoute("settings.email", "view", "transport")
}

func CheckTransport(r *web.Request) *web.Response {
	if !mails.ManagedMailer(r) {
		return web.Abort(403)
	}
	if err := services.From(r).SMTP.Check(r); err != nil {
		return web.Invalid("connection", mails.SMTPCheckError(err))
	}
	inertia.Flash(r, "toast", "Connessione SMTP verificata.")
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
		invalid.Add("recipient", "Inserisci un indirizzo email valido.")
	}
	if !validTemplate(input.Template) {
		invalid.Add("template", "Scegli un modello per la prova.")
	}
	if input.Locale != "it" && input.Locale != "en" {
		invalid.Add("locale", "Scegli italiano o inglese.")
	}
	if !smtpTestKey.MatchString(input.Key) {
		invalid.Add("key", "Ricarica la pagina e riprova.")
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
		synthetic := mails.TestMessage(sample(ctx, input.Template, input.Locale, layout), input.Locale, layout.TestNotice)
		return checkout.QueueEmailTest(ctx, fmt.Sprintf("%d:%s", user.ID, input.Key), input.Recipient, input.Locale, revision, synthetic)
	})
	switch {
	case errors.Is(err, mails.ErrSMTPInactive), errors.Is(err, mails.ErrSMTPPaused), errors.Is(err, mails.ErrSMTPKey):
		return web.Invalid("recipient", "Attiva e verifica il trasporto SMTP per inviare un messaggio di prova.")
	case err != nil:
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Messaggio di prova accodato.")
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
