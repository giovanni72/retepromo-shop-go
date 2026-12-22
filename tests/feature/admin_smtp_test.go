package feature_test

import (
	"bufio"
	"crypto/rand"
	"fmt"
	"net"
	"net/textproto"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"

	"app/bootstrap"
	"app/database/factories"
	"app/mails"
	"app/models"
	"app/services"
	"app/support/checkout"
	"app/tests"
)

func TestSMTPSettingsProtectCredentialsAcrossShopAndAdmin(t *testing.T) {
	const secret = "solo-una-password-di-test"
	env := laraveltest.Env(map[string]string{
		"APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "SHOP_APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
		"MAIL_MAILER": "smtp", "MAIL_HOST": "smtp.example.test", "MAIL_PORT": "465", "MAIL_ENCRYPTION": "tls",
		"MAIL_USERNAME": "sender@example.test", "MAIL_PASSWORD": secret,
	})
	shop := tests.New(t, env)
	admin := tests.AdminOnSharedDatabase(t, shop, env)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const page = "/admin/settings/email"
	const path = page + "/transport"
	const redirect = page + "?view=transport"
	admin.Get(page).AssertProp("transport.source", "environment").AssertProp("transport.has_password", true).AssertDontSee(secret)
	form := map[string]any{"revision": 0, "enabled": true, "host": "smtp.example.test", "port": 465,
		"security": "tls", "username": "sender@example.test", "sender_email": "sender@example.test",
		"sender_name": "Negozio", "reply_to": "help@example.test", "timeout_seconds": 10}
	admin.PutJSON(path, form).AssertRedirect(redirect)
	ciphertext, err := db.Table("store_smtp_settings").WhereEq("id", 1).Value[string](shop.Context(), "password_ciphertext")
	if err != nil || ciphertext == "" || strings.Contains(ciphertext, secret) {
		t.Fatal("la password del trasporto non è stata protetta")
	}
	admin.Get(page).AssertProp("transport.source", "panel").AssertProp("transport.revision", 1).
		AssertProp("transport.has_password", true).AssertPropMissing("transport.password").AssertDontSee(ciphertext).AssertDontSee(secret)
	if revision, err := services.From(shop.Context()).SMTP.TestRevision(shop.Context()); err != nil || revision != 1 {
		t.Fatalf("il negozio non legge le impostazioni del pannello: revisione %d, errore %v", revision, err)
	}
	admin.PutJSON(path, form).AssertUnprocessable().AssertJSONPath("errors.revision.0", "Le impostazioni SMTP sono cambiate. Ricarica e riprova.")
	form["revision"], form["host"] = 1, "other.example.test"
	admin.PutJSON(path, form).AssertUnprocessable().AssertJSONPath("errors.password.0", "Inserisci la password SMTP oppure rimuovi le credenziali.")
	form["username"], form["clear_password"] = "", true
	admin.PutJSON(path, form).AssertRedirect(redirect)
	admin.Get(page).AssertProp("transport.has_password", false)

	const roles = "/admin/settings/roles"
	admin.PostJSON(roles, map[string]any{"name": "Lettore SMTP", "permissions": []string{"email.read"}}).AssertRedirect(roles)
	roleID := catalogID(t, admin, "admin_roles", "name", "Lettore SMTP")
	user := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &roleID
	}))
	viewer := admin.NewBrowser().ActingAs(&user)
	viewer.Get(page).AssertOK()
	viewer.PutJSON(path, form).AssertForbidden()
	viewer.PutJSON(page+"/template", nil).AssertForbidden()
	viewer.PostJSON(page+"/check", nil).AssertForbidden()
	viewer.PostJSON(page+"/test", nil).AssertForbidden()
}

func TestSMTPConnectionAndTestMailReachALocalRelay(t *testing.T) {
	port, messages, probes := localSMTPRelay(t)
	env := laraveltest.Env(map[string]string{"APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
		"SHOP_APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "MAIL_MAILER": "log", "QUEUE_CONNECTION": "database"})
	shop := tests.New(t, env)
	admin := tests.AdminOnSharedDatabase(t, shop, env)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const page = "/admin/settings/email"
	const transport = page + "/transport"
	for _, scope := range []*laraveltest.Client{shop, admin} {
		if err := mail.To(mail.Addr("auth@example.test")).Queue(scope.Context(), mails.CustomerVerification{URL: "https://example.test/verify"}); err != nil {
			t.Fatal(err)
		}
	}
	admin.Get(page).AssertProp("transport.source", "log")
	admin.PostJSON(page+"/check", nil).AssertUnprocessable()
	form := map[string]any{"revision": 0, "enabled": true, "host": "192.0.2.1", "port": port, "security": "local",
		"sender_email": "orders@example.test", "sender_name": "Negozio", "reply_to": "help@example.test", "timeout_seconds": 3}
	admin.PutJSON(transport, form).AssertUnprocessable()
	form["host"] = "127.0.0.1"
	admin.PutJSON(transport, form).AssertRedirect(page + "?view=transport")
	admin.PostJSON(page+"/check", nil).AssertRedirect(page + "?view=transport")
	if probes.Load() != 1 || len(messages) != 0 {
		t.Fatal("la verifica deve aprire la sessione SMTP senza inviare un messaggio")
	}

	for _, path := range []string{"/admin/setup", "/admin/reset"} {
		link := "https://negozio.example.test" + path + "#invite=" + rand.Text()
		if err := services.From(admin.Context()).SMTP.SendShopInvitation(admin.Context(), "owner@example.test", "Forma", link, path == "/admin/reset"); err != nil {
			t.Fatal(err)
		}
		select {
		case delivered := <-messages:
			if !strings.Contains(delivered, "owner@example.test") || !strings.Contains(delivered, "orders@example.test") {
				t.Fatal("mittente o destinatario invito errato")
			}
		default:
			t.Fatal("invito non ricevuto dal relay")
		}
		layout, err := mails.LoadLayout(admin.Context())
		if err != nil {
			t.Fatal(err)
		}
		message := (mails.ShopInvitation{Layout: layout, Name: "Forma", URL: link, Locale: "it", Handover: path == "/admin/reset"}).Build(admin.Context())
		if !strings.Contains(message.HTML, link) || !strings.Contains(message.Text, link) || !strings.Contains(message.Text, "24 ore") {
			t.Fatal("link o durata invito assenti")
		}
	}
	request := map[string]any{"key": rand.Text(), "recipient": "sample@example.test", "template": "tracking", "locale": "en"}
	admin.PostJSON(page+"/test", request).AssertRedirectContains(page)
	admin.PostJSON(page+"/test", request).AssertRedirectContains(page)
	admin.Get(page+"?view=log").AssertProp("log.total", 1).AssertProp("log.data.0.kind", "test").
		AssertProp("log.data.0.recipient", "sample@example.test").AssertProp("log.data.0.state", "queued")
	form["revision"], form["enabled"] = 1, false
	admin.PutJSON(transport, form).AssertRedirect(page + "?view=transport")
	if err := checkout.SendReceipts(shop.Context()); err != nil {
		t.Fatal(err)
	}
	admin.Get(page).AssertProp("log.data.0.attempts", 0)
	form["revision"], form["enabled"] = 2, true
	admin.PutJSON(transport, form).AssertRedirect(page + "?view=transport")
	request["key"] = rand.Text()
	admin.PostJSON(page+"/test", request).AssertRedirectContains(page)
	if err := checkout.SendReceipts(shop.Context()); err != nil {
		t.Fatal(err)
	}
	log := admin.Get(page+"?view=log").AssertProp("log.total", 2).
		AssertProp("log.data.0.state", "accepted").AssertProp("log.data.1.state", "obsolete")
	id := log.Prop[int64]("log.data.0.id")
	admin.Get(fmt.Sprintf("%s?view=log&notification=%d", page, id)).AssertProp("attempts.0.outcome", "accepted")
	select {
	case delivered := <-messages:
		for _, want := range []string{"Subject: [Test] Tracking updated for order ORD-2026-1001", "<orders@example.test>", "help@example.test", "sample@example.test"} {
			if !strings.Contains(delivered, want) {
				t.Fatalf("il messaggio di prova non contiene %q", want)
			}
		}
	default:
		t.Fatal("il relay locale non ha ricevuto la prova")
	}
	workerOptions := bootstrap.QueueWorkerOptions()
	workerOptions.DB = db.From(shop.Context())
	worker := laraveltest.New(t, workerOptions, env)
	worker.Command("queue:work --stop-when-empty").AssertSuccessful()
	shop.AssertDatabaseCount("jobs", 0).AssertDatabaseCount("failed_jobs", 0)
	for range 2 {
		select {
		case delivered := <-messages:
			if !strings.Contains(delivered, "auth@example.test") || !strings.Contains(delivered, "<orders@example.test>") {
				t.Fatal("il worker non ha applicato il mittente aggiornato alle email già accodate")
			}
		default:
			t.Fatal("il relay locale non ha ricevuto la notifica di account")
		}
	}
	for _, recipient := range []string{"refused@example.test", "temporary@example.test"} {
		request["key"], request["recipient"] = rand.Text(), recipient
		admin.PostJSON(page+"/test", request).AssertRedirectContains(page)
	}
	if err := checkout.SendReceipts(shop.Context()); err == nil {
		t.Fatal("il relay deve simulare due rifiuti distinti")
	}
	admin.Get(page+"?view=log").AssertProp("log.data.0.last_outcome", "transient").AssertProp("log.data.0.state", "queued").
		AssertProp("log.data.1.last_outcome", "permanent").AssertProp("log.data.1.state", "failed")
	shop.Travel(time.Minute)
	if err := checkout.SendReceipts(shop.Context()); err == nil {
		t.Fatal("il relay continua a rifiutare temporaneamente il secondo destinatario")
	}
	admin.Get(page+"?view=log").AssertProp("log.data.0.attempts", 2).AssertProp("log.data.1.attempts", 1)
	revision, err := services.From(shop.Context()).SMTP.TestRevision(shop.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := checkout.QueueEmailTest(shop.Context(), rand.Text(), "timeout@example.test", "it", revision,
		mails.SMTPTestMessage{Subject: "Verifica timeout", Text: "Messaggio di prova"}); err != nil {
		t.Fatal(err)
	}
	if err := checkout.SendReceipts(shop.Context()); err == nil {
		t.Fatal("il relay deve simulare la scadenza dell’attesa della risposta")
	}
	admin.Get(page+"?view=log").AssertProp("log.data.0.attempts", 1).
		AssertProp("log.data.0.last_outcome", "timeout").AssertProp("log.data.0.state", "queued")
}

func localSMTPRelay(t *testing.T) (int, <-chan string, *atomic.Int32) {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	messages := make(chan string, 8)
	probes := new(atomic.Int32)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
				reader := textproto.NewReader(bufio.NewReader(conn))
				_, _ = fmt.Fprint(conn, "220 test.local ESMTP\r\n")
				for {
					line, err := reader.ReadLine()
					if err != nil {
						return
					}
					switch verb, _, _ := strings.Cut(line, " "); verb {
					case "EHLO", "HELO", "MAIL":
						_, _ = fmt.Fprint(conn, "250 OK\r\n")
					case "RCPT":
						switch {
						case strings.Contains(line, "<refused@example.test>"):
							_, _ = fmt.Fprint(conn, "550 Mailbox unavailable\r\n")
						case strings.Contains(line, "<temporary@example.test>"):
							_, _ = fmt.Fprint(conn, "451 Try later\r\n")
						case strings.Contains(line, "<timeout@example.test>"):
							_, _ = reader.ReadLine()
							return
						default:
							_, _ = fmt.Fprint(conn, "250 OK\r\n")
						}
					case "NOOP":
						probes.Add(1)
						_, _ = fmt.Fprint(conn, "250 OK\r\n")
					case "DATA":
						_, _ = fmt.Fprint(conn, "354 End with dot\r\n")
						data, err := reader.ReadDotBytes()
						if err != nil {
							return
						}
						messages <- string(data)
						_, _ = fmt.Fprint(conn, "250 Accepted\r\n")
					case "QUIT":
						_, _ = fmt.Fprint(conn, "221 Bye\r\n")
						return
					default:
						_, _ = fmt.Fprint(conn, "502 Unsupported\r\n")
					}
				}
			}()
		}
	}()
	return listener.Addr().(*net.TCPAddr).Port, messages, probes
}
