package platform

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
)

type billingTransport func(*http.Request) string

func (f billingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	data := f(req)
	if data == "" {
		return nil, errors.New("offline")
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
}

func TestSalesConfig(t *testing.T) {
	if _, err := billingConfig(config.NewEnv(map[string]string{"PLATFORM_SIGNUP_HOST": "a.example", "PLATFORM_STRIPE_KEY": "not-test", "PLATFORM_PRICES": `{"Base":"price_1"}`})); err == nil {
		t.Fatal("real charges permitted")
	}
	if _, err := priceMap(config.NewEnv(map[string]string{"PLATFORM_PRICES": `{"Base":"price_1","Plus":"price_1"}`})); err == nil {
		t.Fatal("ambiguous price")
	}
	for _, raw := range []string{"http://billing.stripe.com/x", "https://billing.stripe.com@evil.test", "https://checkout.stripe.com.evil.test"} {
		if stripeLink(raw) {
			t.Fatal(raw)
		}
	}
}

func exerciseSales(t *testing.T, first *Registry, dsn string, vars map[string]string) {
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	vars["PLATFORM_NODE"] = "east"
	vars["PLATFORM_DATABASE_URL"] = dsn
	second, err := Open(config.NewEnv(vars))
	check(err)
	defer second.Close()
	const host = "join.retepromo.test"
	const shop = "east.retepromo.test"
	s, err := second.Create(ctx, shop, dsn)
	check(err)
	s, err = second.change(ctx, s, "active")
	check(err)
	if _, err = first.lookup(ctx, shop); err == nil {
		t.Fatal("node routing")
	}
	if _, err = first.ByID(ctx, s.ID); err == nil {
		t.Fatal("node access")
	}
	if _, err = first.reserve(ctx, shop); err == nil {
		t.Fatal("node collision")
	}
	env := config.NewEnv(map[string]string{"PLATFORM_SIGNUP_HOST": host, "PLATFORM_STRIPE_KEY": "sk_test_" + rand.Text(), "PLATFORM_PRICES": `{"Base":"price_1","Plus":"price_2"}`, "PLATFORM_CONFIGURATOR_PLANS": "Plus"})
	b, err := billingConfig(env)
	check(err)
	pool := second.conn.Pool()
	pw := rand.Text()
	_, err = pool.ExecContext(ctx, "CREATE ROLE signup LOGIN PASSWORD '"+pw+"'; GRANT CONNECT ON DATABASE retepromo_platform_test TO signup; GRANT INSERT(id,domain,email) ON platform_requests TO signup; GRANT SELECT ON platform_members,platform_messages TO signup; GRANT INSERT(id,request_id,kind,body) ON platform_messages TO signup")
	check(err)
	u, err := url.Parse(dsn)
	check(err)
	u.User = url.UserPassword("signup", pw)
	conn, err := db.Open(db.Config{URL: u.String(), MaxConnections: 2}, postgres.Driver)
	check(err)
	defer conn.Close()
	site := &signup{host: host, pool: conn.Pool(), plans: b.plans}
	check(site.checkRole(ctx))
	if (&signup{pool: pool}).checkRole(ctx) == nil {
		t.Fatal("privileged signup")
	}
	post := func(kind, token, origin string, want int) string {
		t.Helper()
		req := httptest.NewRequest("POST", "https://"+host+"/", strings.NewReader(url.Values{"domain": {shop}, "email": {"user@example.test"}, "action": {kind}, "token": {token}, "plan": {"Base"}, "body": {"<script>alert(1)</script>"}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", "https://"+origin)
		res := httptest.NewRecorder()
		site.ServeHTTP(res, req)
		if res.Code != want || res.Header().Get("Cache-Control") != "no-store" || strings.Contains(res.Body.String(), "<script>") || len(token) > 20 && strings.Contains(res.Body.String(), token) {
			t.Fatalf("signup %s status %d", kind, res.Code)
		}
		return res.Body.String()
	}
	post("signup", "", "evil.test", 403)
	post("signup", "", host, 200)
	var id string
	check(pool.QueryRowContext(ctx, "SELECT id FROM platform_requests WHERE domain=$1", shop).Scan(&id))
	if _, err := first.trial(ctx, id, s.ID, 14); err == nil {
		t.Fatal("wrong node trial")
	}
	token, err := second.trial(ctx, id, s.ID, 14)
	check(err)
	if _, err := second.trial(ctx, id, s.ID, 14); err == nil {
		t.Fatal("duplicate trial")
	}
	post("view", "bad", host, 400)
	post("support", token, host, 200)
	post("support", token, host, 400)
	post("checkout", token, host, 200)
	g := &gateway{registry: second, limit: 1, stores: map[string]*pair{}}
	defer g.sweep(ctx, true)
	status := func(want int) {
		t.Helper()
		res := httptest.NewRecorder()
		g.ServeHTTP(res, httptest.NewRequest("GET", "https://"+shop+"/up", nil))
		if res.Code != want {
			t.Fatalf("trial access %d", res.Code)
		}
	}
	status(200)
	_, err = pool.ExecContext(ctx, "UPDATE platform_stores SET access_until=now() WHERE id=$1", s.ID)
	check(err)
	status(403)
	price, paid, customer := "price_1", "open", "cus_test"
	end := time.Now().Add(30 * 24 * time.Hour).Unix()
	created := 0
	subStatus := "active"
	portalDown := true
	portalKey := ""
	b.client.Transport = billingTransport(func(req *http.Request) string {
		if req.URL.Host != "api.stripe.com" || req.Method == "POST" && !actionID.MatchString(req.Header.Get("Idempotency-Key")) {
			t.Fatal("request scope")
		}
		switch req.URL.Path {
		case "/v1/checkout/sessions":
			created++
			if created > 1 && req.FormValue("customer") != "cus_test" {
				t.Fatal("renewal lost customer")
			}
			if req.FormValue("client_reference_id") != s.ID || req.FormValue("line_items[0][price]") != "price_1" {
				t.Fatal("checkout mapping")
			}
			return fmt.Sprintf(`{"id":"cs_test","client_reference_id":"%s","url":"https://checkout.stripe.com/test"}`, s.ID)
		case "/v1/checkout/sessions/cs_test":
			return fmt.Sprintf(`{"id":"cs_test","mode":"subscription","status":"complete","client_reference_id":"%s","customer":"cus_test","subscription":"sub_test"}`, s.ID)
		case "/v1/subscriptions/sub_test":
			return fmt.Sprintf(`{"id":"sub_test","customer":"%s","status":"%s","latest_invoice":{"status":"%s"},"items":{"data":[{"price":{"id":"%s"},"quantity":1,"current_period_end":%d}]}}`, customer, subStatus, paid, price, end)
		case "/v1/billing_portal/sessions":
			if portalDown {
				portalKey = req.Header.Get("Idempotency-Key")
				return ""
			}
			if portalKey != req.Header.Get("Idempotency-Key") {
				t.Fatal("portal retry changed identity")
			}
			if req.FormValue("customer") != "cus_test" {
				t.Fatal("customer")
			}
			return `{"url":"https://billing.stripe.com/test"}`
		case "/v1/invoices":
			return fmt.Sprintf(`{"data":[{"id":"in_test","customer":"%s","total":1200}]}`, customer)
		}
		return ""
	})
	check(b.sync(ctx, second))
	if !strings.Contains(post("view", token, host, 200), "checkout.stripe.com") {
		t.Fatal("missing link")
	}
	check(b.sync(ctx, second))
	status(403)
	customer = "cus_wrong"
	paid = "paid"
	if b.sync(ctx, second) == nil {
		t.Fatal("mismatched subscription")
	}
	status(403)
	customer = "cus_test"
	check(b.sync(ctx, second))
	status(200)
	post("portal", token, host, 200)
	price = "price_2"
	if b.sync(ctx, second) == nil {
		t.Fatal("portal outage")
	}
	var saved string
	check(pool.QueryRowContext(ctx, "SELECT plan FROM platform_stores WHERE id=$1", s.ID).Scan(&saved))
	if saved != "Plus" {
		t.Fatal("portal outage lost subscription change")
	}
	portalDown = false
	check(b.sync(ctx, second))
	check(b.sync(ctx, second))
	if created != 1 || !strings.Contains(post("view", token, host, 200), "billing.stripe.com") {
		t.Fatal("portal")
	}
	var ok bool
	check(pool.QueryRowContext(ctx, `SELECT plan='Plus' AND plan_revision=3 AND NOT configurator AND desired_module FROM platform_stores JOIN platform_accounts ON store_id=id WHERE id=$1`, s.ID).Scan(&ok))
	if !ok {
		t.Fatal("plan or module")
	}
	var export bytes.Buffer
	check(b.invoices(ctx, second, &export))
	if !strings.Contains(export.String(), s.ID) {
		t.Fatal("invoice")
	}
	customer = "cus_wrong"
	if b.invoices(ctx, second, io.Discard) == nil {
		t.Fatal("other customer invoice")
	}
	customer = "cus_test"
	second.modules = first.modules
	_, err = second.change(ctx, s, "maintenance")
	check(err)
	g.sweep(ctx, true)
	check(b.sync(ctx, second))
	s, err = second.ByID(ctx, s.ID)
	check(err)
	if s.Configurator != (second.modules != "") {
		t.Fatal("module availability in maintenance")
	}
	_, err = second.change(ctx, s, "suspended")
	check(err)
	end += 86400
	check(b.sync(ctx, second))
	status(403)
	subStatus = "canceled"
	check(b.sync(ctx, second))
	post("checkout", token, host, 200)
	check(b.sync(ctx, second))
	if created != 2 {
		t.Fatal("resubscription")
	}
	status(403)
}
