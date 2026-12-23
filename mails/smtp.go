package mails

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/mail"

	"go.laravel.com/lang"
)

type SMTP struct {
	Host       string
	Port       string
	Encryption string
	Username   string
	Password   string
	Timeout    time.Duration
}

var ErrInvalidMessage = errors.New("messaggio email non valido")

func (s SMTP) Validate() error {
	if s.Host == "" || strings.ContainsAny(s.Host, "/ \r\n\t") {
		return errors.New("SMTP: MAIL_HOST deve contenere il nome del server")
	}
	if port, err := strconv.Atoi(s.Port); err != nil || port < 1 || port > 65535 {
		return errors.New("SMTP: MAIL_PORT deve essere un numero di porta valido")
	}
	switch s.Encryption {
	case "starttls", "tls":
	case "local":
		if (s.Host != "127.0.0.1" && s.Host != "::1") || s.Username != "" || s.Password != "" {
			return errors.New("SMTP senza TLS disponibile solo in loopback e senza credenziali")
		}
	default:
		return errors.New("SMTP: seleziona STARTTLS, TLS diretto o loopback")
	}
	if (s.Username == "") != (s.Password == "") {
		return errors.New("SMTP: imposta sia MAIL_USERNAME sia MAIL_PASSWORD per usare l’autenticazione")
	}
	return nil
}

func (s SMTP) Send(ctx context.Context, email *mail.Email) error {
	message, err := email.MIME(ctx)
	if err != nil {
		return fmt.Errorf("SMTP: preparazione del messaggio: %w", errors.Join(ErrInvalidMessage, err))
	}
	return s.withSession(ctx, func(client *smtp.Client) error {
		if err := client.Mail(email.From.Email); err != nil {
			return smtpError{"mittente rifiutato", err}
		}
		for _, recipient := range slices.Concat(email.To, email.CC, email.BCC) {
			if err := client.Rcpt(recipient.Email); err != nil {
				return smtpError{"destinatario rifiutato", err}
			}
		}
		body, err := client.Data()
		if err != nil {
			return smtpError{"apertura del messaggio", err}
		}
		if _, err := body.Write(message); err != nil {
			return smtpError{"scrittura del messaggio", err}
		}
		if err := body.Close(); err != nil {
			return smtpError{"messaggio rifiutato", err}
		}
		return nil
	})
}

func (s SMTP) Check(ctx context.Context) error {
	return s.withSession(ctx, func(client *smtp.Client) error {
		if err := client.Noop(); err != nil {
			return smtpError{"il server non ha risposto alla verifica", err}
		}
		return nil
	})
}

type smtpError struct {
	stage string
	cause error
}

func (err smtpError) Error() string { return "SMTP: " + err.stage }
func (err smtpError) Unwrap() error { return err.cause }

// Delivery logs keep the original stage. The panel shows it in the reader's language.
var smtpStages = map[string]string{
	"mittente rifiutato":                      "sender rejected",
	"destinatario rifiutato":                  "recipient rejected",
	"apertura del messaggio":                  "message could not be opened",
	"scrittura del messaggio":                 "message could not be written",
	"messaggio rifiutato":                     "message rejected",
	"il server non ha risposto alla verifica": "the server did not respond to the check",
	"connessione non riuscita":                "connection failed",
	"handshake TLS non riuscito":              "TLS handshake failed",
	"apertura della sessione non riuscita":    "session could not be opened",
	"STARTTLS non riuscito":                   "STARTTLS failed",
	"autenticazione rifiutata":                "authentication rejected",
}

func SMTPCheckError(ctx context.Context, err error) string {
	var connection smtpError
	switch {
	case errors.As(err, &connection):
		return "SMTP: " + lang.Get(ctx, smtpStages[connection.stage])
	case errors.Is(err, ErrSMTPKey):
		return lang.Get(ctx, "The SMTP credentials key is missing or invalid.")
	case errors.Is(err, ErrSMTPPaused):
		return lang.Get(ctx, "SMTP sending is suspended.")
	case errors.Is(err, ErrSMTPInactive):
		return lang.Get(ctx, "Configure an active SMTP transport.")
	}
	return lang.Get(ctx, "Check the SMTP transport settings.")
}

func (s SMTP) withSession(ctx context.Context, run func(*smtp.Client) error) (err error) {
	if err := s.Validate(); err != nil {
		return err
	}
	timeout := s.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer func() {
		if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
			err = errors.Join(err, context.DeadlineExceeded)
		}
		cancel()
	}()
	tlsConfig := &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(s.Host, s.Port))
	if err != nil {
		return smtpError{"connessione non riuscita", err}
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	transportConn := conn
	if s.Encryption == "tls" {
		secured := tls.Client(conn, tlsConfig)
		if err := secured.HandshakeContext(ctx); err != nil {
			return smtpError{"handshake TLS non riuscito", err}
		}
		transportConn = secured
	}

	client, err := smtp.NewClient(transportConn, s.Host)
	if err != nil {
		return smtpError{"apertura della sessione non riuscita", err}
	}
	if s.Encryption == "starttls" {
		if err := client.StartTLS(tlsConfig); err != nil {
			return smtpError{"STARTTLS non riuscito", err}
		}
	}
	if s.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", s.Username, s.Password, s.Host)); err != nil {
			return smtpError{"autenticazione rifiutata", err}
		}
	}
	if err := run(client); err != nil {
		return err
	}
	_ = client.Quit()
	return nil
}
