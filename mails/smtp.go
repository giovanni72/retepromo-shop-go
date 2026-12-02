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
)

type SMTP struct {
	Host       string
	Port       string
	Encryption string
	Username   string
	Password   string
}

func (s SMTP) Validate() error {
	if s.Host == "" || strings.ContainsAny(s.Host, "/ \r\n\t") {
		return errors.New("SMTP: MAIL_HOST deve contenere il nome del server")
	}
	if port, err := strconv.Atoi(s.Port); err != nil || port < 1 || port > 65535 {
		return errors.New("SMTP: MAIL_PORT deve essere un numero di porta valido")
	}
	if s.Encryption != "starttls" && s.Encryption != "tls" {
		return errors.New("SMTP: MAIL_ENCRYPTION deve essere starttls o tls")
	}
	if (s.Username == "") != (s.Password == "") {
		return errors.New("SMTP: imposta sia MAIL_USERNAME sia MAIL_PASSWORD per usare l’autenticazione")
	}
	return nil
}

func (s SMTP) Send(ctx context.Context, email *mail.Email) error {
	return s.send(ctx, email, &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12})
}

func (s SMTP) send(ctx context.Context, email *mail.Email, tlsConfig *tls.Config) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	message, err := email.MIME(ctx)
	if err != nil {
		return fmt.Errorf("SMTP: preparazione del messaggio: %w", err)
	}

	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(s.Host, s.Port))
	if err != nil {
		return fmt.Errorf("SMTP: connessione: %w", err)
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	transportConn := conn
	if s.Encryption == "tls" {
		secured := tls.Client(conn, tlsConfig)
		if err := secured.HandshakeContext(ctx); err != nil {
			return fmt.Errorf("SMTP: handshake TLS: %w", err)
		}
		transportConn = secured
	}

	client, err := smtp.NewClient(transportConn, s.Host)
	if err != nil {
		return fmt.Errorf("SMTP: apertura della sessione: %w", err)
	}
	if s.Encryption == "starttls" {
		if err := client.StartTLS(tlsConfig); err != nil {
			return fmt.Errorf("SMTP: STARTTLS: %w", err)
		}
	}
	if s.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", s.Username, s.Password, s.Host)); err != nil {
			return fmt.Errorf("SMTP: autenticazione: %w", err)
		}
	}

	if err := client.Mail(email.From.Email); err != nil {
		return fmt.Errorf("SMTP: mittente rifiutato: %w", err)
	}
	for _, recipient := range slices.Concat(email.To, email.CC, email.BCC) {
		if err := client.Rcpt(recipient.Email); err != nil {
			return fmt.Errorf("SMTP: destinatario rifiutato: %w", err)
		}
	}
	body, err := client.Data()
	if err != nil {
		return fmt.Errorf("SMTP: apertura del messaggio: %w", err)
	}
	if _, err := body.Write(message); err != nil {
		return fmt.Errorf("SMTP: scrittura del messaggio: %w", err)
	}
	if err := body.Close(); err != nil {
		return fmt.Errorf("SMTP: messaggio rifiutato: %w", err)
	}
	_ = client.Quit()
	return nil
}
