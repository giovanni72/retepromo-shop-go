package feature_test

import (
	"context"
	"net/url"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"

	"app/bootstrap"
	"app/database/factories"
	"app/mails"
	"app/tests"
)

func TestSharedWorkerDeliversAdminAndShopMail(t *testing.T) {
	env := laraveltest.Env(map[string]string{
		"APP_KEY":           crypt.GenerateKey(crypt.AES256CBC),
		"SHOP_APP_KEY":      crypt.GenerateKey(crypt.AES256CBC),
		"QUEUE_CONNECTION":  "database",
		"MAIL_MAILER":       "test-capture",
		"CACHE_STORE":       "memory",
		"SESSION_DRIVER":    "memory",
		"OTEL_SDK_DISABLED": "true",
	})
	transport := &captureDelivery{}
	shop := tests.New(t, env, withDeliveryTransport{transport})
	admin := tests.AdminOnSharedDatabase(t, shop, env, withDeliveryTransport{transport})
	user := admin.Create(factories.User.State(factories.Admin))

	design := mails.DefaultDesign()
	design.Name = "Forma Lab"
	admin.ActingAs(&user).PutJSON("/admin/settings/email/template", map[string]any{"revision": 0, "design": design}).AssertRedirect("/admin/settings/email?view=template")
	admin.NewBrowser().Post("/admin/forgot-password", url.Values{"email": {user.Email}}).
		AssertRedirect("/admin/forgot-password")
	const customerEmail = "queued-customer@example.test"
	if err := mail.To(mail.Address{Email: customerEmail}).Queue(shop.Context(), mails.CustomerVerification{URL: "https://shop.example.test/verify-email"}); err != nil {
		t.Fatal(err)
	}
	if len(transport.sent) != 0 {
		t.Fatal("le email devono attendere il worker")
	}
	shop.AssertDatabaseCount("jobs", 2)

	options := bootstrap.QueueWorkerOptions()
	options.DB = db.From(shop.Context())
	worker := laraveltest.New(t, options, env, withDeliveryTransport{transport})
	worker.Command("queue:work --stop-when-empty").AssertSuccessful()
	shop.AssertDatabaseCount("jobs", 0)
	shop.AssertDatabaseCount("failed_jobs", 0)

	received := make(map[string]bool)
	for _, delivered := range transport.sent {
		if delivered.HasTo(user.Email) && (!strings.Contains(delivered.HTML, "Forma Lab") || !strings.Contains(delivered.HTML, "cid:illustration") || len(delivered.Attachments) != 1) {
			t.Fatal("template o illustrazione assenti dopo il passaggio in coda")
		}
		for _, address := range []string{user.Email, customerEmail} {
			if delivered.HasTo(address) {
				received[address] = true
			}
		}
	}
	if len(transport.sent) != 2 || !received[user.Email] || !received[customerEmail] {
		t.Fatal("il worker deve consegnare entrambe le email")
	}
}

type captureDelivery struct {
	sent []*mail.Email
}

func (c *captureDelivery) Send(_ context.Context, email *mail.Email) error {
	c.sent = append(c.sent, email)
	return nil
}

type withDeliveryTransport struct {
	transport *captureDelivery
}

func (w withDeliveryTransport) Install(_ testing.TB, options *laravel.Options) {
	register := options.Register
	options.Register = func(app *laravel.Registrar) error {
		if err := register(app); err != nil {
			return err
		}
		app.Mailer("test-capture", w.transport)
		return nil
	}
}

func TestAuthMailLostReply(t *testing.T) {
	fault := &lostReply{prefix: `insert into "jobs"`}
	options := bootstrap.ShopOptions()
	options.DB = retryPool(t, fault)
	env := laraveltest.Env(map[string]string{
		"APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "SHOP_APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
		"QUEUE_CONNECTION": "database", "MAIL_MAILER": "test-capture", "CACHE_STORE": "memory", "SESSION_DRIVER": "memory", "OTEL_SDK_DISABLED": "true", "BCRYPT_ROUNDS": "4",
	})
	transport := &captureDelivery{}
	capture := withDeliveryTransport{transport}
	shop := laraveltest.New(t, options, env, capture)
	admin := tests.AdminOnSharedDatabase(t, shop, env, capture)
	workerOptions := bootstrap.QueueWorkerOptions()
	workerOptions.DB = options.DB
	worker := laraveltest.New(t, workerOptions, env, capture)
	user := admin.Create(factories.User.State(factories.Admin))
	const email = "retry-mail@example.test"
	cleanup := func(table, address string) {
		if _, err := db.Table(table).WhereEq("email", address).Delete(shop.Context()); err != nil {
			t.Error(err)
		}
	}
	defer cleanup("users", user.Email)
	check := func(recipient, path string) {
		t.Helper()
		if n := fault.calls.Swap(0); n != 2 {
			t.Fatalf("expected two INSERT attempts, got %d", n)
		}
		shop.AssertDatabaseCount("jobs", 1)
		worker.Command("queue:work --stop-when-empty").AssertSuccessful()
		shop.AssertDatabaseCount("jobs", 0)
		shop.AssertDatabaseCount("failed_jobs", 0)
		if len(transport.sent) != 1 || !transport.sent[0].HasTo(recipient) || !strings.Contains(transport.sent[0].HTML, path) {
			t.Fatalf("unexpected delivery for %s (%d messages)", path, len(transport.sent))
		}
		transport.sent = nil
	}
	admin.NewBrowser().Post("/admin/forgot-password", url.Values{"email": {user.Email}}).AssertRedirect("/admin/forgot-password")
	check(user.Email, "/admin/reset-password")
	shop.Post("/en/register", url.Values{"first_name": {"Ada"}, "last_name": {"Rossi"}, "email": {email}, "password": {"Long-password-123"}, "password_confirmation": {"Long-password-123"}}).AssertRedirect("/en/verify-email")
	defer cleanup("customers", email)
	check(email, "/en/verify-email/")
	shop.Post("/en/verify-email", nil).AssertRedirect("/en/verify-email")
	check(email, "/en/verify-email/")
	shop.NewBrowser().Post("/en/forgot-password", url.Values{"email": {email}}).AssertRedirect("/en/forgot-password")
	check(email, "/en/reset-password")
}
