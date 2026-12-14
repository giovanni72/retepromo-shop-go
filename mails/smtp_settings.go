package mails

import (
	"context"
	"errors"
	"strconv"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/mail"

	"app/support/appsecrets"
)

var smtpSettingsTable = db.Table("store_smtp_settings")

var (
	ErrSMTPPaused     = errors.New("l’invio SMTP è sospeso")
	ErrSMTPInactive   = errors.New("configura un trasporto SMTP attivo")
	ErrSMTPRevision   = errors.New("le impostazioni SMTP sono cambiate")
	ErrSMTPCredential = errors.New("reinserisci la password SMTP o rimuovi le credenziali")
	ErrSMTPKey        = errors.New("la chiave delle credenziali SMTP non è disponibile o non è valida")
)

type SMTPSettings struct {
	Revision       int64  `json:"revision"`
	Enabled        bool   `json:"enabled"`
	Host           string `json:"host"`
	Port           int    `json:"port"`
	Security       string `json:"security"`
	Username       string `json:"username"`
	TimeoutSeconds int    `json:"timeout_seconds"`
	SenderEmail    string `json:"sender_email"`
	SenderName     string `json:"sender_name"`
	ReplyTo        string `json:"reply_to"`
}

type SMTPView struct {
	SMTPSettings
	HasPassword bool   `json:"has_password"`
	Source      string `json:"source"`
}

type storedSMTP struct {
	SMTPSettings
	PasswordCiphertext string `json:"-"`
}

type SMTPStore struct {
	managedOnly bool
	key         *crypt.Encrypter
	legacy      SMTP
}

func NewSMTPStore(env *config.Env) SMTPStore {
	return SMTPStore{managedOnly: env.String("PLATFORM_STORE_ID", "") != "", key: appsecrets.FromEnv(env, "smtp-credentials:v1"), legacy: SMTP{
		Host: env.String("MAIL_HOST", ""), Port: env.String("MAIL_PORT", "587"),
		Encryption: env.String("MAIL_ENCRYPTION", "starttls"), Username: env.String("MAIL_USERNAME", ""), Password: env.String("MAIL_PASSWORD", ""),
	}}
}

func ManagedMailer(ctx context.Context) bool {
	name := config.From(ctx).Mail.Mailer
	return name == "smtp" || name == "log"
}

func (s SMTPStore) View(ctx context.Context) (SMTPView, error) {
	stored, err := smtpSettingsTable.Find[storedSMTP](ctx, 1)
	if err != nil {
		return SMTPView{}, err
	}
	cfg := config.From(ctx).Mail
	if !ManagedMailer(ctx) {
		return SMTPView{Source: "other"}, nil
	}
	if stored.Revision > 0 {
		return SMTPView{SMTPSettings: stored.SMTPSettings, HasPassword: stored.PasswordCiphertext != "", Source: "panel"}, nil
	}
	view := SMTPView{SMTPSettings: SMTPSettings{Port: 587, Security: "starttls", TimeoutSeconds: 15,
		SenderEmail: cfg.FromAddress, SenderName: cfg.FromName}, Source: "log"}
	if s.managedOnly {
		view.Source = "panel"
		return view, nil
	}
	if cfg.Mailer == "smtp" {
		view.Source = "environment"
		view.Enabled, view.Host, view.Security, view.Username = true, s.legacy.Host, s.legacy.Encryption, s.legacy.Username
		view.Port, _ = strconv.Atoi(s.legacy.Port)
		view.HasPassword = s.legacy.Password != ""
	}
	return view, nil
}

func (s SMTPStore) Save(ctx context.Context, settings SMTPSettings, password string, clear bool) error {
	old, err := smtpSettingsTable.LockForUpdate().Find[storedSMTP](ctx, 1)
	if err != nil {
		return err
	}
	if settings.Revision != old.Revision {
		return ErrSMTPRevision
	}
	encrypted := old.PasswordCiphertext
	candidate := settings.transport("")
	unchanged := sameSMTPAccount(candidate, old.SMTPSettings.transport(""))
	if old.Revision == 0 && config.From(ctx).Mail.Mailer == "smtp" {
		unchanged = sameSMTPAccount(candidate, s.legacy)
		if !clear && password == "" && unchanged {
			password = s.legacy.Password
		}
	}
	switch {
	case clear:
		encrypted = ""
	case password != "":
		if s.key == nil {
			return ErrSMTPKey
		}
		encrypted = s.key.EncryptString(password)
	case encrypted != "":
		if !unchanged {
			return ErrSMTPCredential
		}
		if s.key == nil {
			return ErrSMTPKey
		}
		plain, err := s.key.DecryptString(encrypted)
		if err != nil {
			return ErrSMTPKey
		}
		encrypted = s.key.EncryptString(plain)
	}
	if settings.Enabled && ((settings.Username == "") != (encrypted == "")) {
		return ErrSMTPCredential
	}
	_, err = smtpSettingsTable.WhereEq("id", 1).Update(ctx, db.Values{
		"revision": old.Revision + 1, "enabled": settings.Enabled, "host": settings.Host, "port": settings.Port,
		"security": settings.Security, "username": settings.Username, "password_ciphertext": encrypted,
		"timeout_seconds": settings.TimeoutSeconds, "sender_email": settings.SenderEmail, "sender_name": settings.SenderName, "reply_to": settings.ReplyTo,
	})
	return err
}

func sameSMTPAccount(a, b SMTP) bool {
	return a.Host == b.Host && a.Port == b.Port && a.Encryption == b.Encryption && a.Username == b.Username
}

func (s SMTPSettings) transport(password string) SMTP {
	return SMTP{Host: s.Host, Port: strconv.Itoa(s.Port), Encryption: s.Security, Username: s.Username,
		Password: password, Timeout: time.Duration(s.TimeoutSeconds) * time.Second}
}

func (s SMTPStore) configured(stored storedSMTP) (SMTP, error) {
	if !stored.Enabled {
		return SMTP{}, ErrSMTPPaused
	}
	password := ""
	if stored.PasswordCiphertext != "" {
		if s.key == nil {
			return SMTP{}, ErrSMTPKey
		}
		var err error
		password, err = s.key.DecryptString(stored.PasswordCiphertext)
		if err != nil {
			return SMTP{}, ErrSMTPKey
		}
	}
	return stored.transport(password), nil
}

func (s SMTPStore) Check(ctx context.Context) error {
	stored, err := smtpSettingsTable.Find[storedSMTP](ctx, 1)
	if err != nil {
		return err
	}
	if stored.Revision == 0 {
		if config.From(ctx).Mail.Mailer != "smtp" {
			return ErrSMTPInactive
		}
		return s.legacy.Check(ctx)
	}
	transport, err := s.configured(stored)
	if err != nil {
		return err
	}
	return transport.Check(ctx)
}

func DeliveryPaused(ctx context.Context) (bool, error) {
	if !ManagedMailer(ctx) {
		return false, nil
	}
	return smtpSettingsTable.WhereEq("id", 1).Where("revision", ">", 0).WhereEq("enabled", false).Exists(ctx)
}

func (s SMTPStore) TestRevision(ctx context.Context) (int64, error) {
	stored, err := smtpSettingsTable.SharedLock().Find[storedSMTP](ctx, 1)
	if err != nil {
		return 0, err
	}
	if stored.Revision == 0 {
		if config.From(ctx).Mail.Mailer != "smtp" {
			return 0, ErrSMTPInactive
		}
		return 0, s.legacy.Validate()
	}
	transport, err := s.configured(stored)
	if err != nil {
		return 0, err
	}
	return stored.Revision, transport.Validate()
}

type smtpTransport struct {
	store  SMTPStore
	legacy mail.Transport
}

func (s SMTPStore) Transport(name string) mail.Transport {
	var legacy mail.Transport = mail.LogTransport{}
	if name == "smtp" {
		legacy = s.legacy
	}
	return smtpTransport{store: s, legacy: legacy}
}

type smtpRevisionKey struct{}

func WithSMTPRevision(ctx context.Context, revision int64) context.Context {
	return context.WithValue(ctx, smtpRevisionKey{}, revision)
}

func (t smtpTransport) Send(ctx context.Context, email *mail.Email) error {
	stored, err := smtpSettingsTable.Find[storedSMTP](ctx, 1)
	if err != nil {
		return err
	}
	if expected, ok := ctx.Value(smtpRevisionKey{}).(int64); ok && expected != stored.Revision {
		return ErrSMTPRevision
	}
	if stored.Revision == 0 {
		if t.store.managedOnly {
			return ErrSMTPInactive
		}
		return t.legacy.Send(ctx, email)
	}
	transport, err := t.store.configured(stored)
	if err != nil {
		return err
	}
	outgoing := *email
	outgoing.From = mail.Addr(stored.SenderEmail, stored.SenderName)
	if stored.ReplyTo != "" && len(outgoing.ReplyTo) == 0 {
		outgoing.ReplyTo = []mail.Address{mail.Addr(stored.ReplyTo)}
	}
	return transport.Send(ctx, &outgoing)
}
