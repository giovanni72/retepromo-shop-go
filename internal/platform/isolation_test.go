package platform

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/db"

	"app/services"
	"app/support/paymentgateways/stripe"
)

func exerciseIsolation(t *testing.T, g *gateway, srv *httptest.Server, stores []Store) {
	t.Helper()
	post := func(s Store, path, payload, signature string) int {
		req, err := http.NewRequest("POST", srv.URL+path, strings.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		req.Host = s.Domain
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		req.Header.Set("Origin", "http://"+s.Domain)
		req.Header.Set("Stripe-Signature", signature)
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	const webhook = "/api/payments/stripe/webhook"
	const body = `{"id":"evt_local","type":"checkout.session.completed","livemode":false,"data":{"object":{"id":"cs_test_local"}}}`
	secret := "whsec_" + rand.Text()
	ts := time.Now().Unix()
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d.%s", ts, body)
	signature := fmt.Sprintf("t=%d,v1=%x", ts, mac.Sum(nil))
	for i, s := range stores {
		app := g.stores[s.ID].shop.Context(t.Context())
		if err := cache.Put(app, "same-key", s.Domain, time.Minute); err != nil {
			t.Fatal(err)
		}
		if post(s, webhook, body, signature) != 503 {
			t.Fatal("unconfigured payment gateway")
		}
		signing := "whsec_" + rand.Text()
		if i == 0 {
			signing = secret
		}
		svc := services.From(app)
		svc.PaymentGateways["stripe"] = stripe.New(fmt.Sprintf("acct_shop%d", i), "sk_test_"+rand.Text(), signing)
		status := post(s, webhook, body, signature)
		delete(svc.PaymentGateways, "stripe")
		if i == 0 && status != 204 || i != 0 && status != 400 {
			t.Fatalf("webhook scope %d %d", i, status)
		}
	}
	if post(stores[2], "/admin/forgot-password", `{"email":"same@example.test"}`, "") != 302 {
		t.Fatal("password reset")
	}
	for i, s := range stores {
		app := g.stores[s.ID]
		value, ok, err := cache.Get[string](app.shop.Context(t.Context()), "same-key")
		if err != nil || !ok || value != s.Domain {
			t.Fatal("shared cache")
		}
		ctx := app.admin.Context(t.Context())
		reset, err := cache.Has(ctx, "password_reset:web:10")
		if err != nil || reset != (i == 2) {
			t.Fatalf("reset scope %d %v %v", i, reset, err)
		}
		jobs, err := db.Table("jobs").Count(ctx)
		if err != nil || i == 2 && jobs != 1 || i != 2 && jobs != 0 {
			t.Fatalf("reset queue %d %d %v", i, jobs, err)
		}
	}
}

func checkPrivateArtwork(t *testing.T, srv *httptest.Server, stores []Store, password string) {
	t.Helper()
	var first []*http.Cookie
	for _, shop := range stores {
		form := url.Values{"email": {"same@example.test"}, "password": {password}}
		login, err := http.NewRequest("POST", srv.URL+"/admin/login", strings.NewReader(form.Encode()))
		if err != nil {
			t.Fatal(err)
		}
		login.Host = shop.Domain
		login.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		login.Header.Set("Sec-Fetch-Site", "same-origin")
		login.Header.Set("Origin", "http://"+shop.Domain)
		res, err := srv.Client().Do(login)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if !strings.HasSuffix(res.Header.Get("Location"), "/admin") {
			t.Fatalf("artwork login %d", res.StatusCode)
		}
		download := func(cookies []*http.Cookie) (int, string) {
			req, err := http.NewRequest("GET", srv.URL+"/admin/orders/1/artwork/1", nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Host = shop.Domain
			for _, c := range cookies {
				req.AddCookie(c)
			}
			file, err := srv.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := io.ReadAll(file.Body)
			file.Body.Close()
			if err != nil {
				t.Fatal(err)
			}
			if file.StatusCode == 200 && !strings.Contains(file.Header.Get("Cache-Control"), "no-store") {
				t.Fatal("cacheable artwork")
			}
			return file.StatusCode, string(raw)
		}
		if first != nil {
			if status, _ := download(first); status == 200 {
				t.Fatal("cross-tenant artwork access")
			}
		}
		first = res.Cookies()
		status, body := download(first)
		if status != 200 || body != "%PDF-1.4 "+shop.Domain {
			t.Fatalf("artwork %s %d", shop.Domain, status)
		}
	}
}
