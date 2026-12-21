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
