package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/crypt"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"

	"app/bootstrap"
	"app/database/migrations"
	"app/internal/deploymentdb"
	"app/internal/shopmodules"
	"app/internal/shops"
	"app/internal/storagebox"
	"app/mails"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/adminsetup"
	"app/support/appsecrets"
	"app/support/checkout"
	"app/support/customerregistration"
)

func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "shop-runtime" {
		main()
		return
	}
	os.Exit(m.Run())
}

func TestAIShopNetwork(t *testing.T) {
	if testing.Short() || os.Getenv("NETWORK_TEST_URL") != "" {
		t.Skip("requires disposable network")
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "bash", "scripts/test-shop-network.sh", binary)
	cmd.Env = append(os.Environ(), "NETWORK_TEST_OMLX=fixture")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
}

func TestShopNetwork(t *testing.T) {
	dsn := os.Getenv("NETWORK_TEST_URL")
	if dsn == "" {
		if testing.Short() {
			t.Skip("rete SaaS esclusa con -short")
		}
		binary, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), "bash", "scripts/test-shop-network.sh", binary)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			t.Fatal(err)
		}
		return
	}
	u, err := url.Parse(dsn)
	if err != nil || u.Hostname() != "127.0.0.1" || u.Path != "/shop_network_test" {
		t.Fatal("serve un cluster temporaneo")
	}
	ctx := context.Background()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	provisionURL := *u
	pw, _ := u.User.Password()
	provisionURL.User = url.UserPassword("network_provision", pw)
	db, err := pgx.Connect(ctx, dsn)
	check(err)
	if len(pw) != 48 || strings.Trim(pw, "0123456789abcdef") != "" {
		t.Fatal("use test script")
	}
	_, err = db.Exec(ctx, "CREATE ROLE network_provision LOGIN CREATEDB CREATEROLE PASSWORD '"+pw+"'; GRANT CREATE ON SCHEMA public TO network_provision")
	check(err)
	defer db.Close(ctx)
	env := config.NewEnv(map[string]string{
		"APP_ENV": "production", "BCRYPT_ROUNDS": "4", "APP_URL": "http://central.test", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
		"DATABASE_URL": dsn, "SHOP_MODULE_ROOT": os.Getenv("NETWORK_TEST_MODULES"),
		"RELEASE_PROXY_CONFIG": "test",
		"SHOPS_ISOLATION":      os.Getenv("NETWORK_TEST_ISOLATION"),
		"SHOPS_RUNTIME":        `{"*":{"ssr":false},"uno.central.test":{"pool":8,"background_pool":2}}`,
		"SHOPS_ROOT":           t.TempDir() + "/private", "SHOPS_KEY": crypt.GenerateKey(crypt.AES256CBC),
		"SHOPS_PROVISION_URL": provisionURL.String(), "INERTIA_SSR": "false",
		"SESSION_DRIVER": "database", "CACHE_STORE": "database", "QUEUE_CONNECTION": "database",
		"CATALOG_MEDIA_ROOT": t.TempDir(), "OTEL_SDK_DISABLED": "true",
	})
	var attempts atomic.Int32
	renderer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { attempts.Add(1); w.WriteHeader(503) }))
	defer renderer.Close()
	originalClient := http.DefaultClient

	env = env.With(map[string]string{"INERTIA_SSR": "true", "INERTIA_SSR_URL": renderer.URL})
	centralEnv, relay, err := shops.OpenRenderer(env)
	check(err)
	defer relay.Close()
	if http.DefaultClient != originalClient {
		t.Fatal("client HTTP globale sostituito")
	}
	opts := bootstrap.AdminOptions()
	opts.Env = centralEnv
	options := bootstrap.ShopOptions()
	bootstrap.TrustCentralHosts(&options, &opts)
	admin, err := laravel.New(opts)
	check(err)
	defer admin.Close()
	check(admin.Call(ctx, console.New(nil, io.Discard, io.Discard), "migrate", "--force"))
	options.Env = centralEnv
	bootstrap.MountAdmin(&options, admin)
	app, err := laravel.New(options)
	check(err)
	defer app.Close()
	_, err = db.Exec(ctx, "CREATE ROLE network_reader LOGIN NOSUPERUSER PASSWORD '"+pw+"'")
	check(err)
	reader := *u
	reader.User = url.UserPassword("network_reader", pw)
	env = env.With(map[string]string{"DATABASE_URL": reader.String()})
	failed, err := shops.New(ctx, env, func(context.Context, *config.Env, bool, *shops.DatabaseReport) (*shops.Instance, error) {
		return nil, errors.New("errore simulato prima della pubblicazione")
	})
	check(err)
	if _, _, err = failed.Create(ctx, shops.Store{Domain: "rollback.test"}, nil); err == nil {
		t.Fatal("installazione fallita pubblicata")
	}
	if duplicate, e := shops.New(ctx, env, openShop); e == nil {
		duplicate.Close()
		t.Fatal("secondo centrale attivo")
	}
	var terminated bool
	check(db.QueryRow(ctx, `SELECT pg_terminate_backend(pid,3000) FROM pg_locks JOIN pg_stat_activity USING(pid)
 WHERE locktype='advisory' AND granted AND datname=current_database() AND usename='network_provision' LIMIT 1`).Scan(&terminated))
	if !terminated {
		t.Fatal("sessione non terminata")
	}
	deadlineRepair := time.Now().Add(12 * time.Second)
	for {
		var held int
		check(db.QueryRow(ctx, `SELECT count(*) FROM pg_locks JOIN pg_stat_activity USING(pid) WHERE locktype='advisory' AND granted AND datname=current_database() AND usename='network_provision'`).Scan(&held))
		if held == 2 {
			break
		}
		if time.Now().After(deadlineRepair) {
			t.Fatal("ridondanza del lock non ripristinata")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if duplicate, e := shops.New(ctx, env, openShop); e == nil {
		duplicate.Close()
		t.Fatal("secondo centrale dopo recupero")
	}
	_, err = db.Exec(ctx, `SELECT pg_terminate_backend(pid) FROM pg_locks JOIN pg_stat_activity USING(pid)
 WHERE locktype='advisory' AND granted AND datname=current_database() AND usename='network_provision'`)
	check(err)
	select {
	case <-failed.Lost():
	case <-time.After(12 * time.Second):
		t.Fatal("perdita del lock non rilevata")
	}
	failed.Close()
	check(deploymentdb.CheckBackupAccess(ctx, u))
	_, err = db.Exec(ctx, "REVOKE SELECT ON public.managed_operations FROM network_reader")
	check(err)
	if err := deploymentdb.CheckBackupAccess(ctx, &reader); err == nil || !strings.Contains(err.Error(), "public.managed_operations") {
		t.Fatal("preflight senza permessi", err)
	}
	_, err = db.Exec(ctx, "GRANT SELECT ON public.managed_operations TO network_reader")
	check(err)
	check(deploymentdb.PostgresCommand(ctx, &reader, nil, io.Discard, "pg_dump", "--no-password", "--format=custom", "--table=public.managed_*"))
	var writable bool
	check(db.QueryRow(ctx, `SELECT has_table_privilege('network_reader','managed_shops','INSERT,UPDATE,DELETE') OR has_table_privilege('network_reader','managed_shop_history','INSERT,UPDATE,DELETE')`).Scan(&writable))
	if writable {
		t.Fatal("il lettore del backup può modificare il registro")
	}
	var remnants int
	check(db.QueryRow(ctx, `SELECT (SELECT count(*) FROM pg_database WHERE datname ~ '^shop_[a-f0-9]{24}$') +
 (SELECT count(*) FROM pg_roles WHERE rolname ~ '^shop_[a-f0-9]{24}$') + (SELECT count(*) FROM managed_shops)`).Scan(&remnants))
	if remnants != 0 {
		t.Fatal("risorse residue dopo annullamento")
	}
	_, err = db.Exec(ctx, `INSERT INTO managed_shops(domain,id,name,email,modules) VALUES('bad','invalid','x','x','{}');
 INSERT INTO managed_provisioning(token_hash,domain,actor,state) VALUES('interrupted','lost.test',1,'running')`)
	check(err)
	feedSocket := filepath.Join(env.String("SHOPS_ROOT"), "feed.sock")
	closeFeed, err := centralSource(ctx, env, admin).ListenFeed(feedSocket)
	check(err)
	defer closeFeed()
	n, err := newShopNetwork(ctx, env.With(map[string]string{"SHOPS_CATALOG_UPSTREAM": feedSocket}), admin)
	check(err)
	defer func() {
		if n != nil {
			n.Close()
		}
	}()
	if len(n.List(ctx)) != 0 {
		t.Fatal("riga non valida pubblicata")
	}
	var state string
	check(db.QueryRow(ctx, "SELECT state FROM managed_provisioning WHERE token_hash='interrupted'").Scan(&state))
	if state != "interrupted" {
		t.Fatal(state)
	}
	_, err = db.Exec(ctx, "DELETE FROM managed_shops WHERE domain='bad'")
	check(err)
	svc := services.From(admin.Context(ctx))
	svc.Network = n
	handler := n.Handler(app)
	jar, _ := cookiejar.New(nil)
	var redirect string
	perform := func(method, host, path string, data map[string]any, status int) string {
		t.Helper()
		body, err := json.Marshal(data)
		check(err)
		r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(string(body)))
		if path == "/ai-search" || path == shops.ConversationPath {
			r.Header.Set("Origin", "http://"+host)
		}
		if strings.HasPrefix(path, "/admin/remo/print-") {
			r.Header.Set("X-Configurator-Version", services.From(admin.Context(ctx)).ConfiguratorViews().Digest)
		}
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json")
		if data == nil {
			r.Header.Set("Accept", "text/html")
		}
		for _, c := range jar.Cookies(r.URL) {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		redirect = w.Header().Get("Location")
		jar.SetCookies(r.URL, w.Result().Cookies())
		if w.Header().Get(adminsetup.CompletedHeader) != "" {
			t.Fatal("header interno del setup esposto")
		}
		if w.Code == 503 && status == 200 && method == "GET" && strings.HasPrefix(path, shops.PaymentConnectionPath+"?operation=payment-operation-") {
			return "{}"
		}
		if w.Code != status {
			t.Fatalf("%s %s%s: %d want %d %.240s", method, host, path, w.Code, status, w.Body.String())
		}
		return w.Body.String()
	}
	request := func(host, path string, data map[string]any, status int) string {
		t.Helper()
		if data == nil {
			return perform("GET", host, path, nil, status)
		}
		return perform("POST", host, path, data, status)
	}
	const emailSettings = "/admin/settings/email"
	checkTemplate := func(host, brand, color, style, outer string) {
		t.Helper()
		if brand != "" {
			design := mails.DefaultDesign()
			design.Name, design.Accent, design.ArtStyle = brand, color, style
			design.OuterBackground = outer
			perform("PUT", host, emailSettings+"/template", map[string]any{"revision": 0, "design": design}, 302)
		}
		page := request(host, emailSettings+"?view=template&template=reset&locale=en", nil, 200)
		if !regexp.MustCompile(`max-width:\s*720px;`).MatchString(page) || !strings.Contains(page, "@media only screen and (min-width:744px)") || !strings.Contains(page, ".canvas,.outer{background-color:"+outer+"!important}") {
			t.Fatalf("sfondo desktop inatteso su %s", host)
		}
		if !strings.Contains(page, "emailTemplate") || !strings.Contains(page, style) || !strings.Contains(page, "Reset your account password") || !strings.Contains(page, "data:image/png;base64,") || !strings.Contains(page, color) || !strings.Contains(page, brand) {
			t.Fatalf("template email inatteso su %s", host)
		}
		for _, other := range []string{"MarcaUno", "MarcaDue"} {
			if other != brand && strings.Contains(page, other) {
				t.Fatalf("marchio %s presente su %s", other, host)
			}
		}
	}
	const password = "A-password-for-the-first-owner"
	setup := func(host, code, email string) {
		t.Helper()
		form := map[string]any{"token": code, "name": "Owner", "password": password, "password_confirmation": password, "store_name": host, "primary": "it", "italian": true}
		if host == "central.test" {
			form["email"] = email
		}
		request(host, "/admin/setup", form, 302)
		request(host, "/admin/login", map[string]any{"email": email, "password": password}, 302)
		request(host, "/admin", nil, 200)
	}
	code, err := adminsetup.IssueCode(admin.Context(ctx))
	check(err)
	setup("central.test", code, "admin@central.test")
	t.Run("storage account", func(t *testing.T) {
		const path = "/admin/shops/storage-accounts"
		action := map[string]any{"operation": "test", "id": strings.Repeat("a", 24)}
		post := func(node, pw string, status int) string {
			return request("central.test", path, map[string]any{"node": node, "action": action, "password": pw}, status)
		}
		post("local", "wrong", 422)
		post("unknown", password, 409)
		if body := post("local", password, 200); !strings.Contains(body, "unmanaged") {
			t.Fatal(body)
		}
		action["operation"] = "shell"
		post("local", password, 422)
	})
	t.Run("automatic storage connection", func(t *testing.T) {
		data := map[string]any{"node": "local", "password": "lab-only-secret", "current_password": "wrong", "user": "u1-sub1", "recipient": "age1" + strings.Repeat("a", 58)}
		for _, code := range []int{422, 200} {
			body := request("central.test", "/admin/shops/storage-connections", data, code)
			if strings.Contains(body, "lab-only-secret") || code == 200 && !strings.Contains(body, "unavailable") {
				t.Fatal("unexpected response", code)
			}
			data["current_password"] = password
		}
		request("central.test", "/admin/shops/installations", map[string]any{"approval": "invalid", "request": map[string]string{"action": "install"}}, 409)
	})
	t.Run("storage key authorization", func(t *testing.T) {
		const path = "/admin/shops/storage-authorizations"
		data := map[string]any{"node": "local", "user": "u1-sub1", "publicKey": storagebox.HetznerHostKey, "current_password": "wrong", "password": "lab-only-secret"}
		post := func(code int) {
			t.Helper()
			body := request("central.test", path, data, code)
			if strings.Contains(body, "lab-only-secret") {
				t.Fatal("password returned")
			}
		}
		post(422)
		data["current_password"] = password
		post(409)
		data["installer"] = true
		post(409)
		data["publicKey"] = "invalid"
		post(422)
	})
	t.Run("backup policy", func(t *testing.T) {
		const path = "/admin/shops/backup-policy"
		p := shops.DefaultBackupPolicy()
		p.Database = 45
		perform("PUT", "central.test", path, map[string]any{"password": "wrong", "policy": p}, 422)
		result := perform("PUT", "central.test", path, map[string]any{"password": password, "policy": p}, 200)
		var saved shops.BackupPolicy
		if json.Unmarshal([]byte(result), &saved) != nil || saved != p {
			t.Fatal(result)
		}
		p.Window = 0
		perform("PUT", "central.test", path, map[string]any{"password": password, "policy": p}, 422)
	})
	t.Run("subscription plans", func(t *testing.T) {
		const path = "/admin/plans"
		request("central.test", path, nil, 200)
		d := shops.InitialPlanDrafts()["pro"]
		draft := map[string]any{"action": "draft", "version": 0, "code": "pro", "draft": d}
		var result struct {
			ID int64 `json:"id"`
		}
		check(json.Unmarshal([]byte(request("central.test", path, draft, 200)), &result))
		request("central.test", path, draft, 422)
		publish := map[string]any{"action": "publish", "version": 1, "id": result.ID, "password": "wrong"}
		request("central.test", path, publish, 422)
		publish["password"] = password
		request("central.test", path, publish, 200)
		request("central.test", path, publish, 422)
		plans, err := n.Plans(ctx)
		check(err)
		if len(plans) != 1 || plans[0].Current == nil || plans[0].Current.Terms.Name != "Pro" || plans[0].Draft != nil {
			t.Fatal(plans)
		}
		request("central.test", path, nil, 200)
		history := request("central.test", fmt.Sprintf("%s/history?id=%d", path, result.ID), nil, 200)
		if !strings.Contains(history, "9900") {
			t.Fatal(history)
		}
		request("central.test", path, map[string]any{"action": "settings", "password": password, "version": 1, "settings": map[string]any{"minimumCents": 19900, "defaultPlan": result.ID}}, 200)
		request("central.test", path, map[string]any{"action": "archive", "password": password, "id": result.ID, "version": 2}, 200)
	})
	t.Run("mounted admin precognition", func(t *testing.T) {
		for _, tc := range []struct {
			path, model string
			status      int
		}{
			{"/admin/catalog/products", "invalid !", 422},
			{"/admin/catalog/products", "ABC-42", 204},
			{"/admin/catalog/coupons", "ABC-42", 400},
		} {
			body, _ := json.Marshal(map[string]string{"model": tc.model})
			r := httptest.NewRequest("POST", "http://central.test"+tc.path, strings.NewReader(string(body)))
			r.Header.Set("Sec-Fetch-Site", "same-origin")
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Accept", "application/json")
			r.Header.Set("Precognition", "true")
			r.Header.Set("Precognition-Validate-Only", "model")
			for _, c := range jar.Cookies(r.URL) {
				r.AddCookie(c)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != tc.status ||
				(tc.status != 400 && w.Header().Get("Precognition") != "true") ||
				(tc.status == 204 && w.Header().Get("Precognition-Success") != "true") ||
				(tc.status == 422 && !strings.Contains(w.Body.String(), "Inserisci un codice modello valido")) {
				t.Fatalf("%s: got %d want %d %.240s", tc.path, w.Code, tc.status, w.Body.String())
			}
		}
	})
	for range 4 {
		request("central.test", "/admin/shops", nil, 200)
	}
	if attempts.Load() != 3 {
		t.Fatalf("renderer contattato %d volte", attempts.Load())
	}
	request("unknown.test", "/", nil, 421)
	request("central.test", "/admin/shops/archives?node=local", nil, 200)
	request("central.test", "/admin/shops/archives/purge", map[string]any{"password": "wrong"}, 422)
	transferPayload := map[string]any{"password": "errata", "domain": "uno.central.test", "source": "local", "target": "second"}
	if body := request("central.test", "/admin/shops/transfers", transferPayload, 422); !strings.Contains(body, "Password non corretta") {
		t.Fatal("conferma proprietario mancante")
	}
	transferPayload["password"] = password
	if body := request("central.test", "/admin/shops/transfers", transferPayload, 422); !strings.Contains(body, "Verifica nodo") {
		t.Fatal("la password valida deve superare la conferma prima della verifica del nodo")
	}
	request("central.test", "/admin/shops/node-updates", map[string]any{"password": password, "id": "second"}, 422)
	request("central.test", "/admin/shops", nil, 200)
	request("central.test", "/admin/shops", map[string]any{"name": "Negozio", "domain": "error.test", "email": "owner@uno.test", "password": "errata"}, 422)
	if len(n.List(ctx)) != 0 {
		t.Fatal("negozio inatteso")
	}
	orphan := filepath.Join(env.String("SHOPS_ROOT"), "shop_0123456789abcdef01234567")
	check(os.MkdirAll(filepath.Join(orphan, "error-journal"), 0700))
	if !strings.Contains(request("central.test", "/admin/shops/integrity", nil, 200), filepath.Base(orphan)) {
		t.Fatal("directory fuori registro non rilevata")
	}
	check(os.RemoveAll(orphan))
	data := map[string]any{"name": "Nuovo", "domain": "uno.central.test", "email": "owner@uno.test", "password": password, "modules": []string{"stripe", "stripe"}}
	request("central.test", "/admin/shops", data, 422)
	createShop := func() string {
		t.Helper()
		var ticket struct {
			Token string `json:"token"`
		}
		check(json.Unmarshal([]byte(request("central.test", "/admin/shops", data, 202)), &ticket))
		for deadline := time.Now().Add(time.Minute); time.Now().Before(deadline); {
			result := request("central.test", "/admin/shops/progress", map[string]any{"token": ticket.Token}, 200)
			var job shops.ProvisionResult
			check(json.Unmarshal([]byte(result), &job))
			if job.State == "completed" && job.Store != nil {
				replay := request("central.test", "/admin/shops/progress", map[string]any{"token": ticket.Token}, 200)
				if strings.Contains(replay, "code") || strings.Contains(replay, "initialPassword") {
					t.Fatal("segreto restituito due volte")
				}
				var step string
				check(db.QueryRow(ctx, "SELECT step FROM managed_provisioning p JOIN managed_shops s ON s.id=p.shop_id WHERE s.domain=$1", data["domain"]).Scan(&step))
				if step != "active" {
					t.Fatal(step)
				}
				if findings := request("central.test", "/admin/shops/integrity", nil, 200); strings.Contains(findings, job.Store.Domain) {
					t.Fatal(findings)
				}
				return result
			}
			if job.State != "queued" && job.State != "running" {
				t.Fatal("stato inatteso", job.State)
			}
			time.Sleep(40 * time.Millisecond)
		}
		t.Fatal("timeout provisioning")
		return ""
	}
	invitations := make(chan string, 4)
	capture := func(_ context.Context, email, name, link string, handover bool) error {
		if email != "owner@uno.test" || name == "" || handover != strings.Contains(link, "/admin/reset#invite=") {
			return errors.New("invito errato")
		}
		invitations <- link
		return nil
	}
	n.SendInvitation = capture
	refs := map[string]string{}
	data["modules"] = []string{}
	if mode := os.Getenv("NETWORK_TEST_OMLX"); mode == "1" || mode == "fixture" {
		var created shops.ProvisionResult
		check(json.Unmarshal([]byte(createShop()), &created))
		store := created.Store
		request(store.Domain, "/ai-search", nil, 404)
		path := "/admin/shops/ai?domain=" + store.Domain + "&reference=" + store.Reference
		request("central.test", path, nil, 404)
		payload := map[string]any{"domain": store.Domain, "reference": store.Reference, "revision": store.Revision, "password": password, "modules": []string{shopmodules.Assistant, shopmodules.Configurator}}
		request("central.test", "/admin/shops/modules", payload, 200)
		var current shops.AISettings
		check(json.Unmarshal([]byte(request("central.test", path, nil, 200)), &current))
		request(store.Domain, "/assistant/products", nil, 404)
		request(store.Domain, "/ai-search", nil, 404)
		if current.Model != "" {
			t.Fatal("unexpected default", current)
		}
		policy := shopmodules.InferencePolicy{Backend: "local", Parallel: 3, Queue: 7, Wait: 4, Timeout: 35}
		form := map[string]any{"domain": store.Domain, "reference": store.Reference, "version": current.Version, "revision": current.Revision, "model": shopmodules.Qwen4, "policy": policy, "password": password}
		check(json.Unmarshal([]byte(perform("PUT", "central.test", "/admin/shops/ai", form, 200)), &current))
		if current.Model != shopmodules.Qwen4 || current.Version != 1 || current.Policy != policy || !strings.HasPrefix(current.Scope, "shop_") {
			t.Fatal(current)
		}
		perform("PUT", "central.test", "/admin/shops/ai", form, 409)
		preview := map[string]any{"domain": store.Domain, "reference": store.Reference, "revision": current.Revision, "version": current.Version, "product": "Borraccia Alba blu da 500 ml in acciaio inox"}
		var out shopmodules.AIOutput
		check(json.Unmarshal([]byte(request("central.test", "/admin/shops/ai/preview", preview, 200)), &out))
		if !strings.Contains(out.Text, "500") {
			t.Fatal(out)
		}
		t.Log("oMLX", current.Model, out.Text)
		if status := request(store.Domain, "/ai-search", nil, 200); !strings.Contains(status, `"assistant":false`) || !strings.Contains(status, `"enabled":true`) {
			t.Fatal(status)
		}
		query := map[string]any{"q": "Solo prodotti blu disponibili subito", "locale": "it"}
		result := request(store.Domain, "/ai-search", query, 200)
		if !strings.Contains(result, `"color":"blue"`) || !strings.Contains(result, `"available":true`) {
			t.Fatal(result)
		}
		if request(store.Domain, "/ai-search", query, 200) != result {
			t.Fatal("cache")
		}
		t.Log("Ricerca AI", result)
		var database string
		check(db.QueryRow(ctx, "SELECT id FROM managed_shops WHERE domain=$1", store.Domain).Scan(&database))
		dest := *u
		dest.Path = "/" + database
		tenant, err := pgx.Connect(ctx, dest.String())
		check(err)
		defer tenant.Close(ctx)
		_, err = tenant.Exec(ctx, `INSERT INTO catalog_categories(name,slug) VALUES ('Borse','borse');
 INSERT INTO catalog_brands(name,slug) VALUES ('Alba','alba');
 INSERT INTO catalog_products(name,model,slug,brand_id,tax_class_id,price_cents,stock,status,created_at,updated_at)
 SELECT 'Borsa sportiva','AI-1','borsa-ai',b.id,t.id,900,5,'published',now(),now() FROM catalog_categories c,catalog_brands b,catalog_tax_classes t WHERE c.slug='borse' AND b.slug='alba' LIMIT 1; INSERT INTO catalog_product_categories(product_id,category_id) SELECT p.id,c.id FROM catalog_products p,catalog_categories c WHERE p.slug='borsa-ai' AND c.slug='borse'`)
		check(err)
		checkRemo := func(host string) {
			t.Helper()
			const messages = "/admin/remo/messages"
			if strings.Contains(request(host, messages, nil, 200), "senza immagine") {
				t.Fatal("history crossed domains")
			}
			question := map[string]any{"question": "Mostrami i prodotti senza immagine"}
			var plan shopmodules.ProductPlan
			check(json.Unmarshal([]byte(request(host, "/admin/remo/interpret", question, 200)), &plan))
			if plan.Tool != "search_products" || !plan.MissingImage {
				t.Fatalf("invalid admin plan: %+v", plan)
			}
			t.Logf("Piano %s %+v", host, plan)
			question["plan"] = plan
			var answer struct{ Filters, Answer string }
			check(json.Unmarshal([]byte(request(host, messages, question, 200)), &answer))
			if !strings.Contains(answer.Filters, "missing_image=true") || (host == store.Domain && !strings.Contains(answer.Answer, "AI-1")) {
				t.Fatal(answer)
			}
			request(host, answer.Filters, nil, 200)
			if !strings.Contains(request(host, messages, nil, 200), "senza immagine") {
				t.Fatal("history missing")
			}
			t.Log("Remo amministrativo", host, answer)
			analysis := map[string]any{"question": "Analizza", "plan": shopmodules.ProductPlan{Tool: "analyze_products"}}
			check(json.Unmarshal([]byte(request(host, messages+"?model=AI-1", analysis, 200)), &answer))
			if !strings.HasPrefix(answer.Answer, "Schede verificate · ") || (host == store.Domain && !strings.Contains(answer.Answer, "Senza immagine · 1")) {
				t.Fatal(answer)
			}
			request(host, "/admin/remo/orders?work=shipment", nil, 200)
			t.Log("Analisi Remo", host, answer)
			request(host, "/admin/catalog/options", map[string]any{"name": "Colore", "sort_order": 1, "values": []string{"Verde salvia"}}, 302)
			const missingColors = "/admin/remo/color-matches?q=salvia"
			var batch struct {
				Token string
				Rows  []struct{ ID int64 }
			}
			check(json.Unmarshal([]byte(request(host, missingColors, map[string]any{"scope": "used"}, 200)), &batch))
			if len(batch.Rows) != 0 {
				t.Fatal("colour has no variants")
			}
			check(json.Unmarshal([]byte(request(host, missingColors, map[string]any{"scope": "all"}, 200)), &batch))
			if len(batch.Rows) != 1 || batch.Token == "" {
				t.Fatal("missing colour not offered")
			}
			var colors struct {
				Model string
				Rows  []struct {
					ID       int64
					HexCodes []string `json:"hex_codes"`
					Proof    string
				}
			}
			check(json.Unmarshal([]byte(request(host, "/admin/remo/color-analysis", map[string]any{"token": batch.Token}, 200)), &colors))
			if colors.Model != shopmodules.Qwen4 || len(colors.Rows) != 1 || colors.Rows[0].ID != batch.Rows[0].ID || len(colors.Rows[0].HexCodes) != 1 || colors.Rows[0].Proof == "" {
				t.Fatalf("unexpected local colour estimate on %s: %+v", host, colors)
			}
			estimate := colors.Rows[0]
			perform("PUT", host, "/admin/remo/color-matches", map[string]any{
				"token": batch.Token, "confirm": true, "automatic": true,
				"selected": []map[string]any{{"id": estimate.ID, "hex_codes": estimate.HexCodes, "proof": estimate.Proof}},
			}, 200)
			check(json.Unmarshal([]byte(request(host, missingColors, map[string]any{"scope": "all"}, 200)), &batch))
			if len(batch.Rows) != 0 {
				t.Fatal("automatic HEX was not saved")
			}
			t.Log("Remo HEX", host, estimate.HexCodes)
			const matchPath = "/admin/remo/category-matches"
			request(host, "/admin/catalog/references/categories", map[string]any{"name": "Taccuini aziendali", "slug": "taccuini-remo"}, 302)
			request(host, "/admin/catalog/products", map[string]any{"name": "Taccuini aziendali A5", "slug": "taccuini-remo", "model": "TEST-REMO", "price": "1,00", "stock": 1, "status": "draft", "minimum_quantity": 1, "packs": 1}, 302)
			var overview struct {
				Counts struct{ Total, Drafts, Uncategorized int }
				Match  bool `json:"match_categories"`
			}
			check(json.Unmarshal([]byte(request(host, "/admin/remo/overview?model=TEST-REMO", nil, 200)), &overview))
			if overview.Counts.Total != 1 || overview.Counts.Drafts != 1 || overview.Counts.Uncategorized != 1 || !overview.Match {
				t.Fatal(host, overview)
			}
			request(host, "/admin/remo/references", nil, 200)
			request(host, "/admin/remo/count?model=TEST-REMO", nil, 200)
			var review struct {
				Token string
				Rows  []struct {
					ID         int64
					Categories []int64
				}
			}
			check(json.Unmarshal([]byte(request(host, matchPath+"?model=TEST-REMO", map[string]any{"question": "Abbina categorie"}, 200)), &review))
			if len(review.Rows) != 1 || len(review.Rows[0].Categories) != 1 || review.Token == "" {
				t.Fatal("missing local category proposal", host)
			}
			const analysisPath = "/admin/remo/category-analysis"
			request(host, analysisPath, map[string]any{"token": review.Token, "product": review.Rows[0].ID}, 422)
			body := map[string]any{"token": review.Token, "confirm": true, "selected": []map[string]any{{"product": review.Rows[0].ID}}}
			if host == store.Domain {
				perform("PUT", "central.test", matchPath, body, 409)
			}
			var receipt struct {
				Undo  string
				Count int
			}
			check(json.Unmarshal([]byte(perform("PUT", host, matchPath, body, 200)), &receipt))
			if receipt.Count != 1 || receipt.Undo == "" {
				t.Fatal("missing local approval", host)
			}
			perform("DELETE", host, matchPath, map[string]any{"token": receipt.Undo, "confirm": true}, 200)
			t.Log("Remo abbinamento e annullamento", host)
			conn, root, expected := db, env.String("CATALOG_MEDIA_ROOT"), "campioni-rossi"
			colour := color.RGBA{R: 245, G: 25, B: 35, A: 255}
			if host == store.Domain {
				conn, root, expected = tenant, filepath.Join(env.String("SHOPS_ROOT"), database, "media"), "campioni-blu"
				colour = color.RGBA{R: 10, G: 20, B: 240, A: 255}
			}
			dir := filepath.Join(root, "test-vision")
			check(os.MkdirAll(dir, 0700))
			photo := image.NewRGBA(image.Rect(0, 0, 320, 320))
			draw.Draw(photo, photo.Bounds(), image.NewUniform(colour), image.Point{}, draw.Src)
			file, err := os.Create(filepath.Join(dir, "original"))
			check(err)
			check(png.Encode(file, photo))
			stat, err := file.Stat()
			check(err)
			check(file.Close())
			_, err = conn.Exec(ctx, `INSERT INTO catalog_categories(name,slug) VALUES ('Campioni rossi','campioni-rossi'),('Campioni blu','campioni-blu')`)
			check(err)
			var wanted int64
			check(conn.QueryRow(ctx, `SELECT id FROM catalog_categories WHERE slug=$1`, expected).Scan(&wanted))
			const instructions = "/admin/remo/instructions"
			destination := strings.ReplaceAll(expected, "-", " ")
			draft := map[string]any{"section": "categories", "enabled": true, "text": "Per i taccuini usa la categoria «" + destination + "».", "revision": 0}
			var parsed shopmodules.InstructionResult
			check(json.Unmarshal([]byte(request(host, instructions+"/interpret", draft, 200)), &parsed))
			if parsed.Proof == "" || parsed.Token == "" {
				t.Fatal("missing instruction proof")
			}
			var checked struct {
				Token  string
				Issues []string
			}
			check(json.Unmarshal([]byte(request(host, instructions+"/check", map[string]any{"draft": draft, "result": parsed}, 200)), &checked))
			if checked.Token == "" {
				t.Fatal("invalid instructions", checked.Issues, parsed.Plan)
			}
			var comparison struct {
				Affected int
				Rows     []struct{ Before, After string }
			}
			check(json.Unmarshal([]byte(request(host, instructions+"/simulation", map[string]any{"token": checked.Token, "area": "categories", "search": "TEST-REMO"}, 200)), &comparison))
			if comparison.Affected != 1 || len(comparison.Rows) != 1 || comparison.Rows[0].Before != "Taccuini aziendali" || !strings.EqualFold(comparison.Rows[0].After, destination) {
				t.Fatal("simulation", comparison)
			}
			applyRule := map[string]any{"token": checked.Token}
			if host == store.Domain {
				perform("PUT", "central.test", instructions, applyRule, 409)
			}
			var saved struct{ Revision int64 }
			check(json.Unmarshal([]byte(perform("PUT", host, instructions, applyRule, 200)), &saved))
			perform("PUT", host, instructions, applyRule, 409)
			check(json.Unmarshal([]byte(request(host, matchPath+"?model=TEST-REMO", map[string]any{"question": "Abbina categorie"}, 200)), &review))
			if len(review.Rows) != 1 || len(review.Rows[0].Categories) != 1 || review.Rows[0].Categories[0] != wanted {
				t.Fatal("custom category not applied", host)
			}
			t.Log("Remo istruzioni verificate", host, comparison.Rows[0])

			_, err = conn.Exec(ctx, `WITH f AS (INSERT INTO media_files(folder_id,name,storage_key,content_type,width,height,byte_size,created_at)
				VALUES(1,'vision.png','test-vision','image/png',320,320,$1,now()) RETURNING id)
				INSERT INTO catalog_products(name,model,slug,media_id,description,price_cents,stock,status,created_at,updated_at)
				SELECT 'Campione di tessuto','TEST-VISION','test-vision',f.id,'Campione monocromatico di tessuto, le collezioni si distinguono per il colore visibile.',100,1,'draft',now(),now() FROM f`, stat.Size())
			check(err)
			check(json.Unmarshal([]byte(request(host, matchPath+"?model=TEST-VISION", map[string]any{"question": "Abbina categorie"}, 200)), &review))
			if len(review.Rows) != 1 || len(review.Rows[0].Categories) != 0 {
				t.Fatal("expected unresolved product")
			}
			_, err = conn.Exec(ctx, `WITH b AS (INSERT INTO catalog_brands(name,slug) VALUES('Russell','russell') RETURNING id)
             UPDATE catalog_products SET brand_id=b.id FROM b WHERE model='TEST-VISION'`)
			check(err)
			why := map[string]any{"question": "come mai alcuni prodotti russel sono rimasti senza categoria?"}
			var explanation shopmodules.ProductPlan
			check(json.Unmarshal([]byte(request(host, "/admin/remo/interpret", why, 200)), &explanation))
			if explanation.Tool != "explain_categories" || !strings.EqualFold(explanation.Brand, "russel") {
				t.Fatalf("interpretation of Russell typo on %s: %+v", host, explanation)
			}
			t.Logf("Piano spiegazione %s %+v", host, explanation)
			why["plan"] = explanation
			var report struct {
				Answer, Filters, Thread string
				AIProducts              string `json:"ai_products"`
			}
			check(json.Unmarshal([]byte(request(host, messages, why, 200)), &report))
			if report.AIProducts != fmt.Sprint(review.Rows[0].ID) || !strings.Contains(report.Answer, "«Russell»") || !strings.Contains(report.Answer, "1 su 1") {
				t.Fatal(host, report)
			}
			request(host, report.Filters, nil, 200)
			t.Log("Remo spiegazione", host, report.Answer)
			ask := map[string]any{"token": review.Token, "product": review.Rows[0].ID}
			if host == store.Domain {
				request("central.test", analysisPath, ask, 409)
			}
			var result struct {
				Category int64
				Evidence string
				Photos   int
			}
			raw := request(host, analysisPath, ask, 200)
			check(json.Unmarshal([]byte(raw), &result))
			if result.Photos != 1 || result.Category != wanted || result.Evidence == "" || strings.Contains(raw, "options") || strings.Contains(raw, "base64") {
				t.Fatalf("%s unexpected visual classification %+v expected %d", host, result, wanted)
			}
			t.Log("Remo AI foto", host, result)
			var assigned int
			check(conn.QueryRow(ctx, "SELECT count(*) FROM catalog_product_categories WHERE product_id=$1", review.Rows[0].ID).Scan(&assigned))
			if assigned != 0 {
				t.Fatal("analysis wrote to catalogue")
			}
			check(json.Unmarshal([]byte(perform("PUT", host, matchPath, map[string]any{"token": review.Token, "confirm": true, "selected": []map[string]any{{"product": review.Rows[0].ID, "override": result.Category}}}, 200)), &receipt))
			request(host, analysisPath, ask, 409)
			perform("DELETE", host, matchPath, map[string]any{"token": receipt.Undo, "confirm": true}, 200)
			const printing = "/admin/remo/print-matches"
			prefix, desired := "CENTRAL", "Campioni rossi"
			if host == store.Domain {
				prefix, desired = "SHOP", "Campioni blu"
			}
			_, err = conn.Exec(ctx, `UPDATE print_codes SET code=$1 || code,name=CASE code WHEN 'A1' THEN 'Campioni rossi' ELSE 'Campioni blu' END WHERE code IN ('A1','A2')`, prefix)
			check(err)
			_, err = conn.Exec(ctx, `WITH o AS (INSERT INTO catalog_options(name) VALUES ('Taglia test Remo') RETURNING id),
 v AS (INSERT INTO catalog_option_values(option_id,name) SELECT id,'M' FROM o RETURNING id,option_id),
 l AS (INSERT INTO catalog_product_options(product_id,option_id,position) SELECT p.id,v.option_id,1 FROM catalog_products p,v WHERE p.model='TEST-VISION' RETURNING product_id)
 INSERT INTO catalog_variants(product_id,sku,value_ids,price_cents,active,stock)
 SELECT l.product_id,'PRINT-M',jsonb_build_array(v.id),100,true,3 FROM l,v`)
			check(err)
			var printID int64
			check(conn.QueryRow(ctx, `SELECT id FROM print_codes WHERE name=$1`, desired).Scan(&printID))
			var printReview struct {
				Token string
				Rows  []struct {
					ID   int64
					Code int64 `json:"code_id"`
				}
			}
			printRaw := request(host, printing+"?model=TEST-VISION", map[string]any{"question": "Abbina codici stampa"}, 200)
			check(json.Unmarshal([]byte(printRaw), &printReview))
			if len(printReview.Rows) != 1 || printReview.Rows[0].Code != 0 || printReview.Token == "" || !strings.Contains(printRaw, prefix+"A1") {
				t.Fatalf("print preview on %s: %.300s", host, printRaw)
			}
			printAsk := map[string]any{"token": printReview.Token, "product": printReview.Rows[0].ID}
			const printAnalysis = "/admin/remo/print-analysis"
			if host == store.Domain {
				request("central.test", printAnalysis, printAsk, 409)
			}
			var prediction struct {
				Code   int64 `json:"code_id"`
				Photos int
			}
			raw = request(host, printAnalysis, printAsk, 200)
			check(json.Unmarshal([]byte(raw), &prediction))
			if prediction.Code != printID || prediction.Photos != 1 || strings.Contains(raw, "options") {
				t.Fatalf("unexpected print analysis on %s: %.220s", host, raw)
			}
			applyPrint := map[string]any{"token": printReview.Token, "confirm": true, "selected": []map[string]any{{"product": printReview.Rows[0].ID, "override": prediction.Code}}}
			if host == store.Domain {
				perform("PUT", "central.test", printing, applyPrint, 409)
			}
			check(json.Unmarshal([]byte(perform("PUT", host, printing, applyPrint, 200)), &receipt))
			check(conn.QueryRow(ctx, "SELECT count(*) FROM product_print_codes WHERE product_id=$1 AND code_id=$2", printReview.Rows[0].ID, printID).Scan(&assigned))
			if assigned != 1 {
				t.Fatal("missing print assignment", host)
			}
			perform("DELETE", host, printing, map[string]any{"token": receipt.Undo, "confirm": true}, 200)
			t.Log("Remo codice stampa, foto e annullamento", host, prefix, desired)
			draft = map[string]any{"section": "printing", "text": "Per il marchio Russell usa il codice " + prefix + "A1.\nPer le polo e le felpe usa il codice " + prefix + "A2.", "revision": saved.Revision, "enabled": true}
			check(json.Unmarshal([]byte(request(host, instructions+"/interpret", draft, 200)), &parsed))
			checked.Token = ""
			check(json.Unmarshal([]byte(request(host, instructions+"/check", map[string]any{"draft": draft, "result": parsed}, 200)), &checked))
			if checked.Token == "" {
				t.Fatal("missing print instructions", parsed.Plan, checked.Issues)
			}
			testRule := map[string]any{"token": checked.Token, "area": "printing", "search": "TEST-VISION"}
			check(json.Unmarshal([]byte(request(host, instructions+"/simulation", testRule, 200)), &comparison))
			if comparison.Affected != 1 || len(comparison.Rows) != 1 || !strings.HasPrefix(comparison.Rows[0].After, prefix+"A1 · ") {
				t.Fatal("print simulation", comparison, parsed.Plan)
			}
			check(json.Unmarshal([]byte(perform("PUT", host, instructions, map[string]any{"token": checked.Token}, 200)), &saved))
			check(json.Unmarshal([]byte(request(host, printing+"?model=TEST-VISION", map[string]any{"question": "Abbina codici stampa"}, 200)), &printReview))
			if len(printReview.Rows) != 1 || printReview.Rows[0].Code == 0 {
				t.Fatal("missing local print instruction", host)
			}
			t.Log("Remo istruzioni stampa", host, comparison.Rows[0].After)

			shade := "rosso"
			if host == store.Domain {
				shade = "blu"
			}
			for _, test := range []struct{ section, path, visual, target string }{
				{"categories", matchPath, "/admin/remo/category-vision", "categoria «" + desired + "»"},
				{"printing", printing, "/admin/remo/print-vision", "codice stampa «" + prefix + "A1»"},
			} {
				draft = map[string]any{"section": test.section, "enabled": true, "text": "Per il marchio Russell se nella foto si vede il colore " + shade + " usa la " + test.target + ".", "revision": saved.Revision}
				if test.section == "printing" {
					draft["text"] = strings.Replace(draft["text"].(string), "usa la", "usa il", 1)
				}
				check(json.Unmarshal([]byte(request(host, instructions+"/interpret", draft, 200)), &parsed))
				checked.Token = ""
				check(json.Unmarshal([]byte(request(host, instructions+"/check", map[string]any{"draft": draft, "result": parsed}, 200)), &checked))
				if checked.Token == "" || len(parsed.Plan.Rules) != 1 || parsed.Plan.Rules[0].Visual == "" {
					t.Fatal("visual compile", host, parsed.Plan, checked.Issues)
				}
				type sample struct {
					Token string
					Rows  []struct {
						ID     int64
						Visual bool
					}
				}
				var sim sample
				check(json.Unmarshal([]byte(request(host, instructions+"/simulation", map[string]any{"token": checked.Token, "area": test.section, "search": "TEST-VISION"}, 200)), &sim))
				if sim.Token == "" || len(sim.Rows) != 1 || !sim.Rows[0].Visual {
					t.Fatal("visual sample", sim, parsed.Plan)
				}
				id := sim.Rows[0].ID
				query := map[string]any{"product": id, "token": sim.Token}
				if host == store.Domain {
					request("central.test", instructions+"/vision", query, 409)
				}
				type decision struct {
					IDs                       []int64
					After, Resolution, Reason string
					Photos                    int
					Details                   []struct {
						Feature, Verdict, Evidence string
						Reused                     bool
					}
				}
				var trial decision
				check(json.Unmarshal([]byte(request(host, instructions+"/vision", query, 200)), &trial))
				if len(trial.IDs) != 1 || trial.Resolution != "" || trial.Photos != 1 || len(trial.Details) != 1 || trial.Details[0].Verdict != "yes" || trial.Details[0].Evidence == "" || test.section == "categories" && (trial.IDs[0] != wanted || trial.Details[0].Reused) || test.section == "printing" && (!strings.HasPrefix(trial.After, prefix+"A1 · ") || !trial.Details[0].Reused) {
					t.Fatal("visual simulation", host, test.section, trial, parsed.Plan)
				}
				check(json.Unmarshal([]byte(perform("PUT", host, instructions, map[string]any{"token": checked.Token}, 200)), &saved))
				request(host, instructions+"/vision", query, 409)
				var live sample
				check(json.Unmarshal([]byte(request(host, test.path+"?model=TEST-VISION", map[string]any{"question": "Abbina"}, 200)), &live))
				if len(live.Rows) != 1 || !live.Rows[0].Visual {
					t.Fatal("visual preview", live)
				}
				query["token"] = live.Token
				request(host, strings.Replace(test.visual, "-vision", "-analysis", 1), query, 422)
				var suggestion decision
				check(json.Unmarshal([]byte(request(host, test.visual, query, 200)), &suggestion))
				if suggestion.Resolution == "" || suggestion.After != trial.After || len(suggestion.Details) != 1 || !suggestion.Details[0].Reused {
					t.Fatal("reuse", suggestion)
				}
				check(json.Unmarshal([]byte(perform("PUT", host, test.path, map[string]any{"token": live.Token, "confirm": true, "selected": []map[string]any{{"product": id, "resolution": suggestion.Resolution}}}, 200)), &receipt))
				if receipt.Count != 1 || receipt.Undo == "" {
					t.Fatal("vision approval", receipt)
				}
				perform("DELETE", host, test.path, map[string]any{"token": receipt.Undo, "confirm": true}, 200)
				t.Log("Remo verifica visiva e riuso", host, test.section, suggestion.After, suggestion.Details)
				if test.section == "printing" {
					check(json.Unmarshal([]byte(request(host, test.path+"?model=TEST-VISION", map[string]any{"question": "Abbina"}, 200)), &live))
					query["token"] = live.Token
					check(json.Unmarshal([]byte(request(host, test.visual, query, 200)), &suggestion))
					path := filepath.Join(dir, "original")
					check(os.Rename(path, path+".old"))
					var noPhoto decision
					check(json.Unmarshal([]byte(request(host, test.visual, query, 200)), &noPhoto))
					if len(noPhoto.IDs) > 0 || noPhoto.Photos != 0 || len(noPhoto.Details) != 1 || noPhoto.Details[0].Verdict != "unknown" {
						t.Fatal("missing photo did not block", noPhoto)
					}
					perform("PUT", host, test.path, map[string]any{"token": live.Token, "confirm": true, "selected": []map[string]any{{"product": id, "resolution": suggestion.Resolution}}}, 409)
					check(os.Rename(path+".old", path))
					t.Log("Remo foto rimossa, conferma precedente rifiutata", host)
				}
			}

		}
		result = request(store.Domain, "/ai-search", map[string]any{"q": "Cerco borse Alba disponibili subito", "locale": "it"}, 200)
		if !strings.Contains(result, `"category":"borse"`) || !strings.Contains(result, `"brand":"alba"`) {
			t.Fatal(result)
		}
		t.Log("Categoria e marca", result)
		proposal := map[string]any{"country": "IT", "families": "Borse", "conversation": map[string]string{"locale": "it", "message": "Cerco 4 borse neutre"}}
		brief := map[string]any{"locale": "it", "message": "Consigliami dei gadget con il mio logo per una fiera, 100 pezzi"}
		for _, route := range []string{"/assistant/products?category=borse", "/assistant/products/borsa-ai", "/en/assistant/products"} {
			request(store.Domain, route, nil, 404)
		}
		request(store.Domain, "/assistant/recommendations", proposal, 404)
		request(store.Domain, shops.ConversationPath, brief, 404)
		for _, chat := range []string{"browse", "selected"} {
			request(store.Domain, "/ai-search", map[string]any{"q": "Cerco 100 borse Alba", "locale": "it", "chat": chat}, 404)
		}
		request(store.Domain, "/ai-search", map[string]any{"q": strings.Repeat("x", 121), "locale": "it"}, 422)
		if mode == "fixture" {
			var stats shopmodules.InferenceStats
			check(json.Unmarshal([]byte(request("central.test", path+"&stats=true", nil, 200)), &stats))
			if stats.Completed != 4 || stats.Input != 48 || stats.Output != 16 {
				t.Fatal("cache or usage", stats)
			}
		}
		code := created.Code
		if code == "" {
			select {
			case invite := <-invitations:
				code = strings.TrimPrefix(invite, "http://"+store.Domain+"/admin/setup#invite=")
			default:
				t.Fatal("missing invitation")
			}
		}
		setup(store.Domain, code, "owner@uno.test")
		checkRemo(store.Domain)
		_, err = tenant.Exec(ctx, `INSERT INTO catalog_products(name,model,slug,tax_class_id,status)
 SELECT 'Penne - Zenith','AI-PEN','penne-zenith',id,'published' FROM catalog_tax_classes ORDER BY id LIMIT 1`)
		check(err)
		if probe := request(store.Domain, "/search-suggestions?probe=true&q=biro", nil, 200); !strings.Contains(probe, `"direct":false`) {
			t.Fatal(probe)
		}
		single := map[string]any{"q": "biro", "locale": "it"}
		result = request(store.Domain, "/ai-search", single, 200)
		if !strings.Contains(result, `"q":"penne"`) || request(store.Domain, "/ai-search", single, 200) != result {
			t.Fatal("single word synonym", result)
		}
		t.Log("Ricerca singola", result)
		delete(payload, "modules")
		payload["revision"] = current.Revision
		payload["remove"] = []string{shopmodules.Assistant}
		request("central.test", "/admin/shops/modules", payload, 200)
		request("central.test", path, nil, 404)
		request("central.test", "/admin/shops/ai/preview", preview, 404)
		request(store.Domain, "/admin/remo/messages", nil, 404)
		request(store.Domain, "/ai-search", query, 404)
		request(store.Domain, "/assistant/products", nil, 404)
		request(store.Domain, shops.ConversationPath, brief, 404)
		request(store.Domain, "/assistant/recommendations", proposal, 404)
		// A separate model binding survives tenant revocation. Exercise the
		// real central kernel and worker behind a simulated operator session.
		perform("PUT", "central.test", "/admin/remo/settings", map[string]any{"enabled": true, "model": shopmodules.Qwen4}, 200)
		checkRemo("central.test")
		centralForm := map[string]any{"domain": shops.CatalogAI, "reference": "", "version": 0, "revision": 0, "model": shopmodules.Qwen4, "password": password}
		perform("PUT", "central.test", "/admin/shops/ai", centralForm, 200)
		perform("PUT", "central.test", "/admin/shops/ai", centralForm, 409)

		request("central.test", "/admin/shops/ai?domain=%40catalog", nil, 200)
		n.CatalogConfigurator = func(ctx context.Context) bool {
			return services.From(app.Context(ctx)).ConfiguratorReady(app.Context(ctx))
		}
		check(n.SplitCentral(&shops.CatalogGate{Cookie: "test-operator", Check: func(_ context.Context, v string) *shops.CatalogOperator {
			if v == "valid" {
				return &shops.CatalogOperator{Name: "Test"}
			}
			return nil
		}}))
		const catalogHost = "catalogo.central.test"
		request(catalogHost, "/ai-search", nil, 403)
		request(catalogHost, shops.ConversationPath, brief, 403)
		request(catalogHost, "/assistant/recommendations", proposal, 403)
		target, _ := url.Parse("http://" + catalogHost)
		jar.SetCookies(target, []*http.Cookie{{Name: "test-operator", Value: "valid", Path: "/"}})
		page := request(catalogHost, "/products", nil, 200)
		if !strings.Contains(page, "aiSearch") || !strings.Contains(page, "catalogOperator") {
			t.Fatal("missing central AI props")
		}
		result = request(catalogHost, "/ai-search", nil, 200)
		if !strings.Contains(result, `"assistant":true`) {
			t.Fatal(result)
		}
		request(catalogHost, "/search-suggestions?q=blu", nil, 200)
		request(catalogHost, "/assistant/products", nil, 200)
		request(catalogHost, shops.ConversationPath, map[string]any{"locale": "it", "message": strings.Repeat("a", 501)}, 422)
		if got := request(catalogHost, "/assistant/recommendations", proposal, 200); strings.Contains(got, `"sku":"AI-1"`) {
			t.Fatal("tenant product returned in central catalogue")
		}
		if result := request(catalogHost, shops.ConversationPath, brief, 200); !strings.Contains(result, `"reply":`) {
			t.Fatal(result)
		}
		result = request(catalogHost, "/ai-search", query, 200)
		if !strings.Contains(result, `"color":"blue"`) {
			t.Fatal(result)
		}
		result = request(catalogHost, "/ai-search", map[string]any{"q": "Ne vorrei 50 oppure 100", "locale": "it", "chat": "selected"}, 200)
		if !strings.Contains(result, `"quantity":50`) || !strings.Contains(result, `"compare":100`) {
			t.Fatal(result)
		}
		request(catalogHost, "/checkout", nil, 404)
		request(catalogHost, "/cart", nil, 404)
		t.Log("catalogo centrale: ricerca, suggerimenti, Remo e isolamento verificati")
		return
	}
	const searchSettings = "/admin/settings/search"
	perform("PUT", "central.test", searchSettings, map[string]any{
		"revision": 0, "entries": []map[string]string{{"alias": "sinonimoprova", "term": "terminecentrale"}},
	}, 302)
	startPlan := shops.InitialPlanDrafts()["start"]
	startID, err := n.SavePlanDraft(ctx, "start", 0, startPlan, 1)
	check(err)
	check(n.PublishPlan(ctx, startID, 1, 1))
	expected := int64(2450)
	offer := shops.Offer{PlanID: startID, Revision: 1, Selection: shops.PlanSelection{Starts: time.Now().UTC().Format(time.DateOnly), Period: shops.Monthly, Modules: map[string]bool{shopmodules.CentralCatalog: true}, ModulePrices: map[string]int64{shopmodules.CentralCatalog: 0}, TotalCents: &expected}, Expected: &expected, Reason: "Convenzione"}
	manual := map[string]any{"selection": map[string]any{"starts": offer.Selection.Starts, "period": "monthly", "modules": map[string]bool{shopmodules.CentralCatalog: true, shopmodules.Configurator: true}, "modulePrices": map[string]int64{shopmodules.CentralCatalog: 0, shopmodules.Configurator: 0}, "totalCents": 19899}}
	request("central.test", "/admin/shops/offer", manual, 422)
	manual["selection"].(map[string]any)["totalCents"] = 19900
	request("central.test", "/admin/shops/offer", manual, 200)
	var preview shops.Subscription
	check(json.Unmarshal([]byte(request("central.test", "/admin/shops/offer", map[string]any{"planId": startID, "revision": 1, "selection": offer.Selection}, 200)), &preview))
	if preview.Quote.TotalCents != 2450 {
		t.Fatal(preview)
	}
	for _, host := range []string{"uno.central.test", "secondo.test"} {
		data["domain"] = host
		if host == "secondo.test" {
			data["offer"] = offer
			data["modules"] = []string{"stripe"}
		}
		data["sendInvite"] = host == "secondo.test"
		result := createShop()
		var created struct {
			Code  string
			Store shops.Store
		}
		check(json.Unmarshal([]byte(result), &created))
		if host == "secondo.test" {
			delete(data, "offer")
			c := created.Store.Contract
			if c.Subscription == nil || c.Version != 1 || c.Subscription.Quote.TotalCents != 2450 || c.QuotaMiB != 5120 {
				t.Fatal(c)
			}
			startPlan.Terms.Rates[shops.Monthly] = shops.PlanRate{Mode: "fixed", Cents: 3900}
			_, err = n.SavePlanDraft(ctx, "start", 2, startPlan, 1)
			check(err)
			check(n.PublishPlan(ctx, startID, 3, 1))
			change := map[string]any{"domain": host, "reference": created.Store.Reference, "password": password, "contract": c}
			const cp = "/admin/shops/contracts"
			request("central.test", cp, change, 422)
			change["change"] = shops.ContractChange{Action: "renew"}
			check(json.Unmarshal([]byte(request("central.test", cp, change, 200)), &c))
			if c.Subscription.Quote.TotalCents != 2450 || c.Subscription.Offer.Revision != 1 || c.Version != 2 {
				t.Fatal(c)
			}
			change["contract"] = c

			end, _ := time.Parse(time.DateOnly, c.Ends)
			offer.Selection.Starts = end.AddDate(0, 0, 1).Format(time.DateOnly)
			change["change"] = shops.ContractChange{Action: "schedule", Offer: &offer}
			request("central.test", cp, change, 422)
			offer.Revision = 2
			check(json.Unmarshal([]byte(request("central.test", cp, change, 200)), &c))
			if c.Pending == nil || c.Pending.Next.Subscription.Offer.Revision != 2 || c.Subscription.Offer.Revision != 1 {
				t.Fatal(c)
			}
			change["contract"] = c
			change["change"] = shops.ContractChange{Action: "cancel"}
			var cancelled shops.Contract
			check(json.Unmarshal([]byte(request("central.test", cp, change, 200)), &cancelled))
			if cancelled.Pending != nil {
				t.Fatal("cambio non annullato")
			}
			change["contract"] = cancelled
			offer.Selection.Starts = time.Now().UTC().Format(time.DateOnly)
			offer.Selection.TotalCents = nil
			expected = 3900
			change["change"] = shops.ContractChange{Action: "assign", Offer: &offer}
			var assigned shops.Contract
			check(json.Unmarshal([]byte(request("central.test", cp, change, 200)), &assigned))
			if assigned.Subscription.Quote.TotalCents != 3900 || assigned.Subscription.Offer.Revision != 2 {
				t.Fatal(assigned)
			}
			revisions, e := n.PlanHistory(ctx, startID)
			check(e)
			if len(revisions) != 2 || revisions[0].Stores != 1 || revisions[1].Stores != 0 {
				t.Fatal(revisions)
			}
			records := request("central.test", "/admin/shops/contract-history?domain="+host+"&reference="+created.Store.Reference, nil, 200)
			if !strings.Contains(records, "Convenzione") {
				t.Fatal("storico contratto assente")
			}
			if created.Code != "" || !strings.Contains(result, "Email di configurazione inviata") {
				t.Fatal("invito mancante o codice esposto")
			}
			link := <-invitations
			var found bool
			created.Code, found = strings.CutPrefix(link, "http://secondo.test/admin/setup#invite=")
			if !found || strings.Contains(result, created.Code) {
				t.Fatal("link setup non valido")
			}
			for _, id := range []string{shopmodules.CentralCatalog, shopmodules.Stripe, shopmodules.PayPal} {
				if !slices.Contains(created.Store.Modules, id) {
					t.Fatalf("modulo %s assente alla creazione", id)
				}
			}
			if created.Store.StripeConfigured || created.Store.PayPalConfigured {
				t.Fatal("credenziali di pagamento inattese alla creazione")
			}
		}
		refs[host] = created.Store.Reference
		if created.Store.Domain != host || len(created.Code) != adminsetup.CodeLength || strings.Contains(result, "postgres:") {
			t.Fatal("risposta creazione")
		}
		if created.Store.Status != "setup" {
			t.Fatal("stato iniziale inatteso")
		}
		var database string
		check(db.QueryRow(ctx, "select id from managed_shops where domain=$1", host).Scan(&database))
		dest := *u
		dest.Path = "/" + database
		tenant, err := pgx.Connect(ctx, dest.String())
		check(err)
		if host == "secondo.test" {
			var usage shops.ResourceUsage
			check(json.Unmarshal([]byte(request("central.test", "/admin/shops/resources?domain="+host+"&reference="+refs[host], nil, 200)), &usage))
			if usage.Admins != 1 || !usage.Reserved || usage.Products != 0 || usage.MediaBytes == nil {
				t.Fatal("consumi prima della consegna", usage)
			}
			assertShopResourceLimits(t, ctx, n, tenant, dest.String(), host, refs[host], offer)
		}
		if host == "secondo.test" {
			var valid bool
			check(tenant.QueryRow(ctx, "SELECT expires_at BETWEEN now()+interval '23 hours 59 minutes' AND now()+interval '24 hours 1 minute' FROM admin_setup").Scan(&valid))
			if !valid {
				t.Fatal("scadenza invito setup")
			}
		}
		var rows int
		check(tenant.QueryRow(ctx, `SELECT (SELECT count(*) FROM users)+(SELECT count(*) FROM catalog_products)+(SELECT count(*) FROM shop_orders)`).Scan(&rows))
		if rows != 0 {
			t.Fatal("dati ereditati dal centrale")
		}
		for _, client := range []struct {
			peer, ip string
			secure   bool
		}{
			{"127.0.0.1:23456", "192.0.2.55", true}, {"192.0.2.88:3210", "192.0.2.88", false},
		} {
			req := httptest.NewRequest("GET", "http://"+host+"/admin/setup", nil)
			req.RemoteAddr = client.peer
			req.Header.Set("X-Forwarded-Proto", "https")
			req.Header.Set("X-Forwarded-For", "192.0.2.55")
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			found := false
			for _, c := range w.Result().Cookies() {
				if c.Name == "retepromo_admin_session" {
					found = true
				}
				if c.Secure != client.secure {
					t.Fatalf("cookie %s Secure=%t", c.Name, c.Secure)
				}
			}
			var recorded bool
			check(tenant.QueryRow(ctx, "SELECT EXISTS(SELECT FROM sessions WHERE ip_address=$1)", client.ip).Scan(&recorded))
			if !found || !recorded {
				t.Fatalf("proxy %s: sessione=%t IP=%t HTTP=%d", client.peer, found, recorded, w.Code)
			}
		}
		request(host, "/setup", nil, 302)
		page := request(host, "/admin/setup", nil, 200)
		if strings.Contains(page, "owner@uno.test") || !strings.Contains(page, "fixedOwner") {
			t.Fatal("email del proprietario esposta o setup non vincolato")
		}
		if host == "uno.central.test" {
			invalid := map[string]any{"token": strings.Repeat("a", adminsetup.CodeLength), "name": "Owner", "password": password, "password_confirmation": password, "store_name": host, "primary": "it", "italian": true}
			request(host, "/admin/setup", invalid, 422)
			body, err := json.Marshal(invalid)
			check(err)
			r := httptest.NewRequest("POST", "http://"+host+"/admin/setup", strings.NewReader(string(body)))
			r.Header.Set("Accept", "text/html, application/xhtml+xml")
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("X-Inertia", "true")
			r.Header.Set("X-Requested-With", "XMLHttpRequest")
			r.Header.Set("Sec-Fetch-Site", "same-origin")
			r.Header.Set("Referer", r.URL.String())
			for _, c := range jar.Cookies(r.URL) {
				r.AddCookie(c)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			jar.SetCookies(r.URL, w.Result().Cookies())
			if w.Code != 302 || w.Header().Get("Location") != r.URL.String() || n.List(ctx)[0].Status != "setup" {
				t.Fatal("il redirect di validazione ha chiuso il setup")
			}
			request(host, "/admin/setup", nil, 200)
			rotated := request("central.test", "/admin/shops/setup-codes", map[string]any{"domain": host, "reference": refs[host], "password": password}, 200)
			var next struct{ Code string }
			check(json.Unmarshal([]byte(rotated), &next))
			if next.Code == created.Code {
				t.Fatal("codice non ruotato")
			}
			created.Code = next.Code
		}
		request(host, "/admin/setup", map[string]any{"token": created.Code, "name": "Attore", "email": "wrong@example.test", "password": password, "password_confirmation": password, "store_name": host, "primary": "it", "italian": true}, 422)
		support := map[string]any{"password": password, "reason": "Verifica", "domain": host, "reference": refs[host]}
		request("central.test", "/admin/shops/support", support, 422)
		setup(host, created.Code, "owner@uno.test")
		if !strings.Contains(request(host, "/admin/content/pages", nil, 200), "condizioni-di-vendita") {
			t.Fatal("bozze informative mancanti dopo setup")
		}
		if !strings.Contains(request(host, "/admin", nil, 200), "setupProgress") {
			t.Fatal("primi passi mancanti dopo setup")
		}
		const diagnosticPath = "/admin/diagnostics"
		current := request(host, diagnosticPath, nil, 200)
		if !strings.Contains(current, "purchaseCheck") || strings.Contains(current, "findings") {
			t.Fatal("la verifica di un altro negozio non deve apparire dopo il setup")
		}
		if host == "uno.central.test" {
			request("central.test", diagnosticPath+"/purchases", map[string]any{}, 404)
			request(host, diagnosticPath+"/purchases", map[string]any{}, 200)
			if !strings.Contains(request(host, diagnosticPath, nil, 200), "findings") || !strings.Contains(request(host, "/admin", nil, 200), "purchaseCheck") {
				t.Fatal("esito del negozio assente dalla diagnostica o dalla dashboard")
			}
		}
		request(host, "/admin/first-steps", map[string]any{"action": "welcome"}, 200)
		if host == "uno.central.test" {
			checkTemplate(host, "MarcaUno", "#007762", "stationery", "#bc7070")
		} else {
			checkTemplate(host, "MarcaDue", "#723ac5", "seal", "#ddeeff")
		}
		checkTemplate("central.test", "", "#0045e8", "classic", "#ffffff")
		if host == "secondo.test" {
			request(host, "/admin/first-steps", map[string]any{"action": "hide"}, 200)
			request(host, "/admin/logout", map[string]any{}, 302)
			request(host, "/admin/shops/support", support, 401)
			request("central.test", "/admin/shops/support", map[string]any{"password": password, "reason": "Verifica", "domain": host, "reference": refs["uno.central.test"]}, 422)
			var result struct{ Target string }
			check(json.Unmarshal([]byte(request("central.test", "/admin/shops/support", support, 200)), &result))
			token, ok := strings.CutPrefix(result.Target, "http://"+host+"/admin/support#")
			if !ok || token == "" {
				t.Fatal("destinazione assistenza non valida")
			}
			redeem := map[string]any{"token": token}
			request("uno.central.test", "/admin/support", redeem, 403)
			request(host, "/admin/support", nil, 200)
			request(host, "/admin/support", redeem, 200)
			if !strings.Contains(request(host, "/admin/first-steps", nil, 200), `"operator":true`) || !strings.Contains(request(host, "/admin", nil, 200), "setupProgress") {
				t.Fatal("guida nascosta anche in assistenza")
			}
			request(host, "/admin/first-steps", map[string]any{"action": "show"}, 403)
			request(host, "/admin/first-steps", map[string]any{"action": "hide"}, 403)
			if !strings.Contains(request(host, "/admin", nil, 200), "supportShop") {
				t.Fatal("assistenza non segnalata")
			}
			request(host, "/admin/shops/support", support, 404)
			request(host, shops.PaymentConnectionPath, nil, 403)
			request(host, shops.PaymentConnectionPath, map[string]any{"password": password}, 403)
			request(host, "/admin/logout", map[string]any{}, 302)
			if redirect != "/admin/support" {
				t.Fatal("destinazione di fine assistenza non valida", redirect)
			}
			ended := request(host, redirect, nil, 200)
			if !strings.Contains(ended, "http://central.test/admin/shops") || strings.Contains(ended, "supportShop") {
				t.Fatal("chiusura assistenza non confermata")
			}
			request(host, "/admin", nil, 302)
			request(host, "/admin/support", redeem, 403)
			events := request("central.test", "/admin/shops/activity?domain="+host, nil, 200)
			if !strings.Contains(events, "Assistenza terminata") || !strings.Contains(events, "Assistenza avviata") || strings.Contains(events, token) || strings.Contains(events, password) {
				t.Fatal("storico assistenza incoerente")
			}
			request("central.test", "/admin/shops", nil, 200)
			request(host, "/admin/login", map[string]any{"email": "owner@uno.test", "password": password}, 302)
			if strings.Contains(request(host, "/admin", nil, 200), "setupProgress") {
				t.Fatal("assistenza ha modificato la visibilità del cliente")
			}
		}

		assertInitialShopRoles(t, ctx, tenant)
		assertInitialShopCheckout(t, ctx, tenant)
		var emptyCatalog bool
		check(tenant.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM catalog_products)`).Scan(&emptyCatalog))
		if !emptyCatalog {
			t.Fatal("il setup senza demo ha caricato prodotti")
		}
		check(tenant.Close(ctx))
		for _, store := range n.List(ctx) {
			if store.Domain == host && store.Status != "active" {
				t.Fatal("setup completato non comunicato al centrale")
			}
		}
		req := httptest.NewRequest("GET", "http://"+host+"/", nil)
		req.RemoteAddr = "127.0.0.1:23456"
		req.Header.Set("X-Forwarded-Proto", "https")
		req.Header.Set("X-Forwarded-For", "192.0.2.77")
		req.Header.Set("X-Forwarded-Host", "central.test")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		secure := false
		for _, cookie := range w.Result().Cookies() {
			if cookie.Name == "retepromo_shop_session" {
				secure = cookie.Secure
			}
		}
		if !secure || w.Code != 200 {
			t.Fatalf("sessione vetrina senza HTTPS, stato %d", w.Code)
		}
		if host == "uno.central.test" {
			for i := range 12 {
				ip, status := "192.0.2.77", 422
				if i == 10 {
					status = 429
				}
				if i == 11 {
					ip = "192.0.2.78"
				}
				r := httptest.NewRequest("POST", "http://"+host+"/admin/login", strings.NewReader("{}"))
				r.RemoteAddr = "127.0.0.1:23456"
				r.Header.Set("Content-Type", "application/json")
				r.Header.Set("Accept", "application/json")
				r.Header.Set("Sec-Fetch-Site", "same-origin")
				r.Header.Set("X-Forwarded-For", ip)
				r.Header.Set("X-Forwarded-Proto", "https")
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, r)
				if w.Code != status {
					t.Fatalf("login %d IP %s: %d atteso %d", i, ip, w.Code, status)
				}
			}
		}
		if host == "uno.central.test" {
			request(host, "/admin/catalog/central", nil, 404)
			access := map[string]any{"domain": host, "reference": refs[host], "enabled": true, "revision": 0, "password": "errata"}
			request("central.test", "/admin/shops/catalog", access, 422)
			access["password"] = password
			request("central.test", "/admin/shops/catalog", access, 200)
			request(host, "/admin/catalog/central", nil, 200)
			access["enabled"] = false
			request("central.test", "/admin/shops/catalog", access, 422)
			access["revision"] = 1
			request("central.test", "/admin/shops/catalog", access, 200)
			request(host, "/admin/catalog/central", nil, 404)
		}
		for _, path := range []string{"/admin/shops", "/admin/shops/media-space?references=" + refs[host], "/admin/modules", "/admin/updates"} {
			request(host, path, nil, 404)
		}
		request(host, "/admin/settings/koala", nil, 404)
		request(host, "/admin/catalog/import/koala", nil, 404)
		if host == "secondo.test" {
			current := func() shops.Store {
				for _, store := range n.Panel() {
					if store.Domain == host {
						return store
					}
				}
				t.Fatal("negozio mancante")
				return shops.Store{}
			}
			save := func(ch shops.ContractChange) (shops.Contract, error) {
				shop := current()
				return n.SaveSubscription(ctx, host, shop.Reference, shop.Contract, ch, 1)
			}
			assign := func(o shops.Offer, confirm bool) shops.ContractChange {
				revision := current().Revision
				return shops.ContractChange{Offer: &o, Action: "assign", ModuleRevision: &revision, ConfirmRemoval: confirm}
			}
			disabled := offer
			disabled.Selection.Features = map[string]bool{"koalaImport": false}
			if _, err = save(assign(disabled, false)); !errors.Is(err, shops.ErrPlan) {
				t.Fatal(err)
			}
			disabled.Selection.Features = nil
			disabled.Selection.Modules = nil
			disabled.Selection.ModulePrices = nil
			_, err = save(assign(disabled, true))
			check(err)
			request(host, "/admin/catalog/import/koala", nil, 404)
			request(host, "/admin/settings/koala", nil, 404)
			// Simulate interruption between the registry write and the final acknowledgement.
			var unfinished int64
			check(db.QueryRow(ctx, "UPDATE managed_plan_changes SET step='registered' WHERE shop_id=$1 AND version=$2 RETURNING id", current().ID, current().Contract.Version-1).Scan(&unfinished))
			before := current()
			_, err = save(shops.ContractChange{Action: "retry", RetryID: unfinished})
			check(err)
			if current().Revision != before.Revision || current().Contract.Version != before.Contract.Version {
				t.Fatal("doppia applicazione del contratto")
			}
			_, err = save(assign(offer, false))
			check(err)
			request(host, "/admin/catalog/central", nil, 200)
			for _, key := range []string{"pro", "business"} {
				draft := shops.InitialPlanDrafts()[key]
				id, e := n.SavePlanDraft(ctx, "test-"+key, 0, draft, 1)
				check(e)
				check(n.PublishPlan(ctx, id, 1, 1))
				expectedPrice := draft.Terms.Rates[shops.Monthly].Cents
				next := shops.Offer{PlanID: id, Revision: 1, Selection: shops.PlanSelection{Period: shops.Monthly, Starts: offer.Selection.Starts}, Expected: &expectedPrice}
				if key == "pro" {
					if _, e = save(assign(next, false)); !errors.Is(e, shops.ErrSubscriptionModules) {
						t.Fatal("rimozione non confermata", e)
					}
					old := current()
					_, e = db.Exec(ctx, `ALTER TABLE managed_shops ADD CONSTRAINT test_fail_plan CHECK (contract->>'plan'<>'Pro')`)
					check(e)
					if _, e = save(assign(next, true)); e == nil {
						t.Fatal("modifica parziale confermata")
					}
					_, e = db.Exec(ctx, "ALTER TABLE managed_shops DROP CONSTRAINT test_fail_plan")
					check(e)
					if current().Revision != old.Revision || current().Contract.Version != old.Contract.Version {
						t.Fatal("versione avanzata dopo errore")
					}
					request(host, "/admin/catalog/central", nil, 200)
					usage, e := n.ResourceUsage(ctx, host, old.Reference)
					check(e)
					if usage.Recovery == nil || usage.Recovery.Step != "prepared" {
						t.Fatal("intervento non riprendibile", usage.Recovery)
					}
					_, e = save(shops.ContractChange{Action: "retry", RetryID: usage.Recovery.ID})
					check(e)
					if _, e = save(shops.ContractChange{Action: "retry", RetryID: usage.Recovery.ID}); !errors.Is(e, shops.ErrRevision) {
						t.Fatal("ripresa duplicata", e)
					}
				} else {
					_, e = save(assign(next, true))
					check(e)
					request(host, "/admin/catalog/central", nil, 200)
				}
				if current().Contract.Plan != draft.Terms.Name || !slices.Contains(current().Modules, shopmodules.Configurator) {
					t.Fatal("piano e moduli divergenti")
				}
				request(host, "/admin/catalog/import/koala", nil, 404)
			}
			_, err = save(assign(offer, true))
			check(err)
			request(host, "/admin/catalog/import/koala", nil, 404)
			request(host, "/admin/catalog/central", nil, 200)
		}

		request(host, "/products", nil, 200)
	}
	request("uno.central.test", "/search?header=true&q=sinonimoprova", nil, 303)
	if redirect != "/search/terminecentrale" {
		t.Fatal("sinonimo non ricevuto dalla vetrina senza modulo catalogo", redirect)
	}
	request("uno.central.test", redirect, nil, 200)
	for _, host := range []string{"uno.central.test", "secondo.test"} {
		page := request("central.test", searchSettings+"?store="+host, nil, 200)
		if strings.Contains(page, `"term":"sinonimoprova","hits":1`) != (host == "uno.central.test") {
			t.Fatalf("statistiche di ricerca errate per %s", host)
		}
	}
	request("uno.central.test", searchSettings+"?store=secondo.test", nil, 404)
	if _, _, err := n.Create(ctx, shops.Store{Domain: "secondo.test"}, nil); !errors.Is(err, shops.ErrTaken) {
		t.Fatal("dominio duplicato")
	}
	const assisted = "assistito.test"
	data["domain"] = assisted
	data["modules"] = []string{}
	data["assisted"] = true
	data["owner_name"] = "Mario Rossi"
	data["primary"] = "en"
	data["bilingual"] = true
	data["demo"] = true
	var start struct {
		Store                 shops.Store
		InitialPassword, Code string
	}
	check(json.Unmarshal([]byte(createShop()), &start))
	if len(invitations) != 0 || start.Code != "" || start.Store.Status != "assisted" || len(start.InitialPassword) < 16 || start.InitialPassword == password {
		t.Fatal("accesso assistito")
	}
	refs[assisted] = start.Store.Reference
	tenantURL := *u
	var database string
	check(db.QueryRow(ctx, "SELECT id FROM managed_shops WHERE domain=$1", assisted).Scan(&database))
	tenantURL.Path = "/" + database
	tenant, err := pgx.Connect(ctx, tenantURL.String())
	check(err)
	defer tenant.Close(ctx)
	var tenantMockups, centralMockups bool
	check(tenant.QueryRow(ctx, "UPDATE shop_checkout_settings SET mockup_enabled=false WHERE id=1 RETURNING mockup_enabled").Scan(&tenantMockups))
	check(db.QueryRow(ctx, "SELECT mockup_enabled FROM shop_checkout_settings WHERE id=1").Scan(&centralMockups))
	if tenantMockups || !centralMockups {
		t.Fatal("lo stato mockup deve essere indipendente per negozio")
	}
	var configured bool
	check(tenant.QueryRow(ctx, `SELECT EXISTS(SELECT FROM store_identity WHERE name='Nuovo' AND primary_locale='en' AND english_enabled AND italian_enabled AND require_information)
 AND (SELECT count(*) FROM store_page_roles r JOIN store_pages p ON p.id=r.page_id WHERE NOT p.published)=5
 AND EXISTS(SELECT FROM users WHERE name='Mario Rossi' AND email='owner@uno.test' AND admin_locale='en')
 AND EXISTS(SELECT FROM catalog_products)`).Scan(&configured))
	if !configured {
		t.Fatal("lingue, proprietario o catalogo demo mancanti")
	}
	assertInitialShopRoles(t, ctx, tenant)
	assertInitialShopCheckout(t, ctx, tenant)
	login := func(pw string, status int) {
		request(assisted, "/admin/login", map[string]any{"email": data["email"], "password": pw}, status)
	}
	const accessPath = "/admin/shops/setup-access"
	access := func(domain, pw string, replace bool, status int) string {
		t.Helper()
		return request("central.test", accessPath, map[string]any{"domain": domain, "reference": refs[domain], "password": pw, "replace": replace}, status)
	}
	reveal := func(replace bool) {
		t.Helper()
		var result struct{ Email, InitialPassword string }
		check(json.Unmarshal([]byte(access(assisted, password, replace, 200)), &result))
		if replace {
			if result.InitialPassword == start.InitialPassword || len(result.InitialPassword) < 16 {
				t.Fatal("credenziale non ruotata")
			}
			start.InitialPassword = result.InitialPassword
		}
		if result.Email != data["email"] || result.InitialPassword != start.InitialPassword {
			t.Fatal("credenziali iniziali diverse")
		}
	}
	access("secondo.test", password, true, 422)
	access(assisted, "errata", true, 422)
	request("central.test", accessPath, map[string]any{"domain": assisted, "reference": refs["secondo.test"], "password": password, "replace": true}, 422)
	if _, initial, err := n.SetupAccess(ctx, assisted, start.Store.Reference, false); err != nil || initial != start.InitialPassword {
		t.Fatal("accesso prima del riavvio")
	}
	request("central.test", "/admin/shops/restarts", map[string]any{"domain": assisted, "reference": start.Store.Reference, "password": "errata"}, 422)
	request("central.test", "/admin/shops/restarts", map[string]any{"domain": assisted, "reference": start.Store.Reference, "password": password}, 200)
	reveal(false)
	login(start.InitialPassword, 302)
	assignment := map[string]any{"domain": assisted, "reference": start.Store.Reference, "password": password, "modules": []string{"central-catalog"}}
	request("central.test", "/admin/shops/modules", assignment, 422)
	assignment["revision"] = 0
	assignment["modules"] = []string{shopmodules.Koala}
	request("central.test", "/admin/shops/modules", assignment, 422)
	assignment["modules"] = []string{shopmodules.CentralCatalog}
	request("central.test", "/admin/shops/modules", assignment, 200)
	request("central.test", "/admin/shops/modules", assignment, 422)
	assignment["revision"] = 1
	assignment["modules"] = []string{shopmodules.Configurator}
	if !strings.Contains(request("central.test", "/admin/shops/modules", assignment, 422), "minimo") {
		t.Fatal("coppia senza canone accettata")
	}
	request(assisted, "/admin/catalog/central", nil, 200)
	request(assisted, "/admin/settings/koala", nil, 404)
	request(assisted, accessPath, map[string]any{"domain": assisted, "password": start.InitialPassword}, 404)
	if !strings.Contains(request(assisted, "/admin", nil, 200), "setupProgress") {
		t.Fatal("guida assente durante la configurazione iniziale")
	}
	request(assisted, "/admin/first-steps", map[string]any{"action": "welcome"}, 403)
	request(assisted, "/admin/first-steps", map[string]any{"action": "hide"}, 403)
	request(assisted, "/admin/first-steps", map[string]any{"action": "skip-logo"}, 200)
	request(assisted, "/admin/setup", nil, 302)
	request(assisted, "/admin/shops/handovers", map[string]any{"domain": assisted, "password": start.InitialPassword}, 404)
	issue := func(host, pw string, status int) string {
		body := request("central.test", "/admin/shops/handovers", map[string]any{"domain": host, "reference": refs[host], "password": pw}, status)
		if status != 200 {
			return ""
		}
		var out struct{ Code string }
		check(json.Unmarshal([]byte(body), &out))
		if len(out.Code) != 64 {
			t.Fatal("codice consegna")
		}
		return out.Code
	}
	issue("secondo.test", password, 422)
	issue(assisted, "errata", 422)
	first := issue(assisted, password, 200)
	var expires bool
	check(tenant.QueryRow(ctx, `SELECT expires_at BETWEEN now()+interval '29 minutes' AND now()+interval '31 minutes' FROM admin_assisted_resets`).Scan(&expires))
	if !expires {
		t.Fatal("scadenza codice inattesa")
	}
	const historyPath = "/admin/shops/database-history"
	history := func(query string) shops.HistoryPage {
		t.Helper()
		var h shops.HistoryPage
		body := request("central.test", historyPath+query, nil, 200)
		check(json.Unmarshal([]byte(body), &h))
		if strings.Contains(body, dsn) || strings.Contains(body, start.InitialPassword) || strings.Contains(body, first) || strings.Contains(body, "owner@uno.test") {
			t.Fatal("dati privati nello storico")
		}
		return h
	}
	request("secondo.test", historyPath, nil, 404)
	request("central.test", historyPath+"?outcome=bad", nil, 400)
	createdEntries := history("?outcome=created").Entries
	if len(createdEntries) != 3 || createdEntries[0].Domain != assisted || createdEntries[0].Report.Applied != len(migrations.All) || createdEntries[0].Release == "" {
		t.Fatal("creazione nello storico", createdEntries)
	}
	request("secondo.test", "/admin/shops/guide", nil, 404)
	request("secondo.test", shops.PaymentConnectionPath, nil, 200)
	request("secondo.test", shops.PaymentConnectionPath, map[string]any{"password": "wrong"}, 422)
	request(assisted, shops.PaymentConnectionPath, nil, 403)
	if !strings.Contains(request("central.test", "/admin/shops/guide", nil, 200), "Admin/ShopGuide") {
		t.Fatal("guida SaaS assente")
	}
	page := request("central.test", "/admin/shops", nil, 200)
	if strings.Contains(page, first) || strings.Contains(page, start.InitialPassword) {
		t.Fatal("credenziali esposte nella lista")
	}
	request("central.test", "/admin/shops/setup-codes", map[string]any{"domain": "secondo.test", "reference": refs["secondo.test"], "password": password}, 422)

	var count int
	check(db.QueryRow(ctx, "select count(*) from pg_database where datname ~ '^shop_[a-f0-9]{24}$'").Scan(&count))
	if count != 3 {
		t.Fatalf("database creati: %d", count)
	}
	var shared bool
	check(db.QueryRow(ctx, `SELECT EXISTS(SELECT FROM managed_shops a JOIN managed_shops b ON a.id<>b.id
 WHERE has_database_privilege(a.id,b.id,'CONNECT'))`).Scan(&shared))
	if shared {
		t.Fatal("un ruolo può accedere al database di un altro negozio")
	}
	var restartID int64
	check(db.QueryRow(ctx, `UPDATE managed_plan_changes p SET step='registered' FROM managed_shops s
 WHERE s.domain='secondo.test' AND s.id=p.shop_id AND p.version=(s.contract->>'version')::bigint-1 RETURNING p.id`).Scan(&restartID))
	n.Close()
	// Exercise retirement of a legacy bundle already present before the pricing rule.
	_, err = db.Exec(ctx, `UPDATE managed_shops SET modules=modules || ARRAY['product-configurator','koala-import'] WHERE domain=$1`, assisted)
	check(err)
	n, err = shops.New(ctx, env, func(ctx context.Context, cfg *config.Env, first bool, report *shops.DatabaseReport) (*shops.Instance, error) {
		site, err := openShopWithCatalog(ctx, cfg, first, report, centralSource(ctx, env, admin))
		if err == nil && cfg.String("MANAGED_SHOP") == database {
			set := site.SetInitial
			site.SetInitial = func(id int64, _ time.Time) {
				set(id, time.Now().Add(-time.Minute))
				site.SetInitial = set
			}
		}
		return site, err
	})
	check(err)
	svc.Network = n
	handler = n.Handler(app)
	var interruptedPlan shops.ResourceUsage
	check(json.Unmarshal([]byte(request("central.test", "/admin/shops/resources?domain=secondo.test&reference="+refs["secondo.test"], nil, 200)), &interruptedPlan))
	if interruptedPlan.Recovery == nil || interruptedPlan.Recovery.ID != restartID || interruptedPlan.Recovery.Step != "registered" {
		t.Fatal("cambio perso al riavvio", interruptedPlan)
	}
	resumePlan := map[string]any{"domain": "secondo.test", "reference": refs["secondo.test"], "password": password, "contract": map[string]any{"version": interruptedPlan.Version}, "change": shops.ContractChange{Action: "retry", RetryID: restartID}}
	request("central.test", "/admin/shops/contracts", resumePlan, 200)
	request("central.test", "/admin/shops/contracts", resumePlan, 422)
	if n.List(ctx)[0].Status != "assisted" {
		t.Fatal("consegna persa al riavvio")
	}
	request(assisted, "/admin", nil, 302)
	login(start.InitialPassword, 422)
	var supportLink struct{ Target string }
	check(json.Unmarshal([]byte(request("central.test", "/admin/shops/support", map[string]any{"password": password, "reason": "Verifica", "domain": assisted, "reference": start.Store.Reference}, 200)), &supportLink))
	_, token, _ := strings.Cut(supportLink.Target, "#")
	request(assisted, "/admin/support", map[string]any{"token": token}, 200)
	if !strings.Contains(request(assisted, "/admin/first-steps", nil, 200), `"logoSkipped":true`) {
		t.Fatal("progresso iniziale assente in assistenza")
	}
	request(assisted, "/admin/first-steps", map[string]any{"action": "welcome"}, 403)
	request(assisted, "/admin/first-steps", map[string]any{"action": "verify-taxes"}, 200)
	request(assisted, "/admin", nil, 200)
	login(start.InitialPassword, 422)
	request(assisted, "/admin/logout", map[string]any{}, 302)
	request(assisted, "/admin", nil, 302)
	reveal(false)
	invite := map[string]any{"domain": assisted, "reference": refs[assisted], "password": password, "sendInvite": true}
	n.SendInvitation = func(context.Context, string, string, string, bool) error { return errors.New("SMTP offline") }
	if failure, e := n.Invite(ctx, assisted, refs[assisted], true, 1); e != nil || !strings.Contains(failure, "Invio non confermato") {
		t.Fatal("errore invio non segnalato")
	}
	n.SendInvitation = capture
	inviteBody := request("central.test", "/admin/shops/handovers", invite, 200)
	if !strings.Contains(inviteBody, "Email di consegna inviata") {
		t.Fatal("consegna non inviata")
	}
	second, found := strings.CutPrefix(<-invitations, "http://"+assisted+"/admin/reset#invite=")
	log := request("central.test", "/admin/shops/activity?invitations=true&domain="+assisted, nil, 200)
	if !found || len(second) != 64 || strings.Contains(inviteBody+log, second) || !strings.Contains(log, "non confermata") || !strings.Contains(log, "Scadenza originaria") {
		t.Fatal("invito di consegna o storico errato")
	}
	check(tenant.QueryRow(ctx, `SELECT expires_at BETWEEN now()+interval '23 hours 59 minutes' AND now()+interval '24 hours 1 minute' FROM admin_assisted_resets`).Scan(&expires))
	if !expires || n.List(ctx)[0].Status != "assisted" {
		t.Fatal("scadenza o stato consegna errato")
	}
	// Simulate an existing assisted store created before repeatable access.
	legacyHash, err := hash.Make(admin.Context(ctx), "legacy-password")
	check(err)
	_, err = tenant.Exec(ctx, "UPDATE users SET password=$1 WHERE email='owner@uno.test'", legacyHash)
	check(err)
	legacy := access(assisted, password, false, 200)
	if !strings.Contains(legacy, "needsReplacement") || strings.Contains(legacy, start.InitialPassword) {
		t.Fatal("manca conferma sostituzione")
	}
	reveal(true)
	reveal(false)
	adminJar := jar
	jar, _ = cookiejar.New(nil)
	login("legacy-password", 422)
	login(start.InitialPassword, 302)
	request(assisted, "/admin/forgot-password", nil, 302)
	if !strings.Contains(request(assisted, "/admin/reset", nil, 200), "Admin/AssistedReset") {
		t.Fatal("pagina di consegna assente con sessione iniziale aperta")
	}
	const chosen = "Password-scelta-dal-cliente"
	redeem := func(token string, status int) {
		request(assisted, "/admin/reset", map[string]any{"token": token, "password": chosen, "password_confirmation": chosen}, status)
	}
	redeem(first, 422)
	request(assisted, "/admin", nil, 200)
	redeem(second, 302)
	request(assisted, "/admin", nil, 302)
	redeem(second, 422)
	login(start.InitialPassword, 422)
	login(chosen, 302)
	request(assisted, "/admin/reset", nil, 302)
	if !strings.Contains(request(assisted, "/admin", nil, 200), "setupProgress") {
		t.Fatal("primi passi mancanti alla consegna")
	}
	steps := request(assisted, "/admin/first-steps", nil, 200)
	for _, field := range []string{`"assisted":true`, `"operator":false`, `"logoSkipped":true`, `"taxesVerified":true`, `"welcomed":false`} {
		if !strings.Contains(steps, field) {
			t.Fatalf("stato alla consegna senza %s", field)
		}
	}
	if !strings.Contains(request(assisted, "/admin/first-steps", map[string]any{"action": "welcome"}, 200), `"changed":true`) {
		t.Fatal("benvenuto già consumato prima della consegna")
	}
	jar = adminJar
	request(assisted, "/admin", nil, 302)
	issue(assisted, password, 422)
	access(assisted, password, false, 422)
	access(assisted, password, true, 422)
	for _, store := range n.List(ctx) {
		if store.Status != "active" {
			t.Fatal(store.Status)
		}
	}
	request("uno.central.test", "/admin", nil, 200)
	request("secondo.test", "/admin", nil, 200)
	request("secondo.test", "/admin/catalog/import/koala", nil, 404)
	request("uno.central.test", "/admin/catalog/import/koala", nil, 404)
	for deadline := time.Now().Add(40 * time.Second); ; time.Sleep(250 * time.Millisecond) {
		var cleared bool
		check(db.QueryRow(ctx, "SELECT assisted_secret IS NULL AND delivered_at IS NOT NULL FROM managed_shops WHERE domain=$1", assisted).Scan(&cleared))
		if cleared {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("credenziali residue dopo consegna")
		}
	}
	n.Close()
	// Simulate the previous release on one shop, and a newer unknown schema on another.
	pendingMigrations := []string{
		"2026_12_13_000109_admin_product_indexes",
		"2026_12_15_000110_shared_catalog",
		"2026_12_15_000111_catalog_image_grants",
		"2026_12_15_000112_central_brands",
		"2026_12_15_000113_central_colors",
		"2026_12_17_000114_configurator_quantity_layout",
		"2026_12_17_000115_product_details",
		"2026_12_17_000116_product_promotions",
		"2026_12_17_000117_group_pricing",
		"2026_12_17_000118_group_markups",
		"2026_12_17_000119_group_markup_amounts",
		"2026_12_17_000120_observe_cart_tiers",
		"2026_12_17_000121_price_display",
		"2026_12_19_000122_print_lists",
		"2026_12_19_000123_order_mockups",
		"2026_12_19_000124_mockup_setting",
		"2026_12_19_000125_order_permissions",
		"2026_12_19_000126_settings_permissions",
		"2026_12_19_000127_catalog_permissions",
		"2026_12_19_000128_access_history",
		"2026_12_19_000129_variant_permissions",
		"2026_12_19_000130_store_popups",
		"2026_12_19_000131_public_product_order",
		"2026_12_19_000132_order_documents",
		"2026_12_20_000133_payment_captures",
		"2026_12_21_000134_dark_logo",
		"2026_12_21_000135_single_logo",
		"2026_12_21_000136_email_template",
		"2026_12_21_000137_shop_first_steps",
		"2026_12_22_000138_draft_artwork",
		"2026_12_22_000139_align_payments",
		"2026_12_22_000140_status_options",
		"2026_12_22_000141_order_rules",
		"2026_12_22_000142_complete_orders",
		"2026_12_22_000143_customer_proofs",
		"2026_12_22_000144_mockup_permissions",
		"2026_12_22_000145_shop_resource_limits",
		"2026_12_22_000146_store_seo",
		"2026_12_22_000147_store_seo_operations",
		"2026_12_22_000148_dynamic_languages",
		"2026_12_22_000149_translation_revisions",
		"2026_12_22_000150_language_registry",
		"2026_12_22_000151_translation_drafts",
		"2026_12_22_000152_admin_languages",
		"2026_12_22_000153_catalog_texts",
		"2026_12_22_000154_content_texts",
		"2026_12_22_000155_customer_languages",
		"2026_12_22_000156_email_languages",
		"2026_12_22_000157_print_languages",
		"2026_12_22_000158_provider_languages",
		"2026_12_23_000159_seo_locales",
		"2026_12_23_000160_queue_receipts",
		"2026_12_24_000161_supplier_catalog",
		"2026_12_25_000162_supplier_batches",
		"2026_12_25_000163_supplier_safety",
		"2026_12_25_000164_supplier_connections",
		"2026_12_25_000165_supplier_stock_limit",
		"2026_12_25_000166_equal_categories",
		"2026_12_25_000167_store_menu",
		"2026_12_26_000168_assistant_avatar",
		"2026_12_26_000169_admin_remo",
		"2026_12_26_000170_remo_context",
		"2026_12_26_000171_purchase_checks",
		"2026_12_26_000172_after_sales",
		"2026_12_27_000173_remo_instructions",
		"2026_12_27_000174_remo_vision",
		"2026_12_29_000175_essential_pages",
		"2026_12_29_000176_page_review",
		"2026_12_29_000177_assistant_mode",
		"2026_12_30_000178_home_pages",
		"2026_12_30_000179_home_revisions",
		"2026_12_31_000180_catalog_search",
	}
	downgrade := func() {
		_, err = tenant.Exec(ctx, `
DROP TABLE store_search_dictionary, store_search_misses;
DROP INDEX catalog_search_words, catalog_search_reference, catalog_search_variant_reference, catalog_search_variant_exact;
DROP TABLE store_home_media, store_home_versions, store_home_editor;
DROP TABLE shop_order_terms, store_page_roles, information_templates;
ALTER TABLE store_pages DROP COLUMN template_kind,DROP COLUMN template_version,DROP COLUMN review_data;
ALTER TABLE store_identity DROP COLUMN require_information,DROP COLUMN vat_number,DROP COLUMN assistant_mode;
DROP INDEX shop_payment_refunds_original,shop_payment_refunds_external;
ALTER TABLE shop_payment_refunds DROP COLUMN inspection_id,DROP COLUMN return_refund_id,DROP COLUMN amount_cents,ADD CONSTRAINT shop_payment_refunds_attempt_id_unique UNIQUE(attempt_id);
ALTER TABLE shop_order_stock_movements DROP COLUMN return_event_id,ADD UNIQUE(order_id,revision,product_id,variant_id,kind);
DROP TABLE shop_return_settings,shop_return_refunds,shop_return_events,shop_returns;
DROP TABLE shop_purchase_check;
DROP INDEX purchase_last_email_test;
DROP TRIGGER record_publication ON jobs;
DROP FUNCTION record_queue_publication();
DROP TABLE admin_remo_vision,admin_remo_instructions,admin_remo_messages,admin_remo_settings;
ALTER TABLE store_identity DROP COLUMN assistant_avatar, DROP COLUMN assistant_name;
DROP TABLE catalog_menu;
ALTER TABLE catalog_products ADD COLUMN category_id bigint REFERENCES catalog_categories(id);
UPDATE catalog_products SET category_id=(SELECT id FROM catalog_categories WHERE slug='demo-cancelleria') WHERE model='DEMO-MUG';
DELETE FROM catalog_product_categories WHERE product_id=(SELECT id FROM catalog_products WHERE model='DEMO-MUG') AND category_id=(SELECT id FROM catalog_categories WHERE slug='demo-cancelleria');
ALTER TABLE koala_import_requests DROP COLUMN category_ids, ADD COLUMN category_id bigint;
DROP TABLE supplier_brand_categories,supplier_proposals,supplier_images,supplier_profiles,supplier_changes,supplier_values,supplier_links,supplier_products,supplier_snapshots,supplier_runs,supplier_brands,suppliers;
DROP FUNCTION revise_supplier();
DROP TABLE queue_publications;
DROP TRIGGER reserve_slug ON catalog_products;
DROP TABLE product_local_slugs;
DROP FUNCTION guard_product_slug();
ALTER TABLE store_seo DROP COLUMN local_slug,DROP COLUMN exclude_missing,DROP CONSTRAINT store_seo_locale_check, ADD CHECK(locale IN ('it','en'));
DROP TABLE koala_translation_baselines;
ALTER TABLE shop_payment_attempts DROP CONSTRAINT shop_payment_checkout_locale, ADD CONSTRAINT shop_payment_checkout_locale CHECK(checkout_locale IN ('','it','en'));
ALTER TABLE print_types DROP COLUMN localized_text;
ALTER TABLE print_positions DROP COLUMN localized_text;
ALTER TABLE print_codes DROP COLUMN localized_text;
ALTER TABLE print_lists DROP COLUMN localized_text;
ALTER TABLE shop_checkout_settings DROP CONSTRAINT shop_checkout_settings_notification_locale_check, ALTER COLUMN notification_locale TYPE varchar(2), ADD CHECK(notification_locale IN ('it','en'));
ALTER TABLE customers DROP COLUMN preferred_locale;
ALTER TABLE shop_checkout_methods DROP COLUMN localized_text;
ALTER TABLE shop_order_statuses DROP COLUMN localized_text;
ALTER TABLE store_identity DROP COLUMN localized_text;
ALTER TABLE store_pages DROP COLUMN localized_text;
ALTER TABLE store_home_banners DROP COLUMN localized_text;
ALTER TABLE store_popups DROP COLUMN localized_text;
ALTER TABLE store_page_media DROP CONSTRAINT store_page_media_locale,ALTER COLUMN locale TYPE varchar(2),ADD CONSTRAINT store_page_media_locale CHECK(locale IN ('it','en'));
ALTER TABLE catalog_brands DROP COLUMN localized_text;
ALTER TABLE catalog_categories DROP COLUMN localized_text;
ALTER TABLE catalog_options DROP COLUMN localized_text;
ALTER TABLE catalog_option_values DROP COLUMN localized_text;
ALTER TABLE catalog_attributes DROP COLUMN localized_text;
ALTER TABLE catalog_attribute_groups DROP COLUMN localized_text;
ALTER TABLE catalog_product_attributes DROP COLUMN localized_text;
DO $profile$
DECLARE saved text;
BEGIN
 SELECT pg_get_triggerdef(oid) INTO STRICT saved FROM pg_trigger WHERE tgrelid='users'::regclass AND tgname='operation_event_update';
 DROP TRIGGER operation_event_update ON users;
 ALTER TABLE users DROP CONSTRAINT users_admin_locale_valid, ALTER COLUMN admin_locale TYPE varchar(2), ADD CONSTRAINT users_admin_locale_valid CHECK(admin_locale IN ('it','en'));
 EXECUTE saved;
END; $profile$;
DROP TABLE translation_drafts;
ALTER TABLE store_identity DROP COLUMN language_registry, ALTER COLUMN primary_locale TYPE varchar(2);
DROP TABLE translation_revisions;
ALTER TABLE store_identity DROP CONSTRAINT store_identity_primary_locale_enabled,DROP COLUMN language_order,DROP COLUMN published_languages,
 ADD CONSTRAINT store_identity_primary_locale_enabled CHECK ((primary_locale='it' AND italian_enabled) OR (primary_locale='en' AND english_enabled));
DROP TRIGGER product_slug ON catalog_products;
DROP TRIGGER category_slug ON catalog_categories;
DROP TRIGGER brand_slug ON catalog_brands;
DROP FUNCTION track_store_slug();
DROP TABLE store_slug_history,store_seo;
DROP TRIGGER quota_products ON catalog_products;
DROP TRIGGER reset_quota_products ON catalog_products;
DROP TRIGGER quota_admins ON users;
DROP TRIGGER reset_quota_admins ON users;
DROP FUNCTION track_shop_resource();
DROP TABLE shop_resource_limits;
CREATE OR REPLACE FUNCTION record_operation_event() RETURNS trigger LANGUAGE plpgsql AS $$
		DECLARE row_key text;
		BEGIN
			IF TG_OP = 'UPDATE' AND NEW IS NOT DISTINCT FROM OLD THEN RETURN NULL; END IF;
			IF TG_OP = 'DELETE' THEN
				row_key := to_jsonb(OLD)->>TG_ARGV[1];
			ELSE
				row_key := to_jsonb(NEW)->>TG_ARGV[1];
			END IF;
			INSERT INTO operation_events (created_at, area, resource, resource_key, action, administrator_id)
			VALUES (clock_timestamp(), TG_ARGV[0], TG_TABLE_NAME, row_key, TG_OP,
				nullif(current_setting('retepromo.administrator_id', true), '')::bigint);
			RETURN NULL;
		END; $$;
DELETE FROM shop_order_statuses WHERE role='completed';
ALTER TABLE shop_checkout_settings DROP COLUMN order_rules;
ALTER TABLE shop_order_status_history DROP COLUMN comment, DROP COLUMN notified;
DELETE FROM shop_order_statuses WHERE name_it IN ('In produzione','Completato') AND role='custom';
ALTER TABLE shop_order_statuses DROP COLUMN production, DROP COLUMN lock_edits,
DROP COLUMN description, DROP COLUMN disabled, DROP COLUMN hidden, DROP COLUMN is_default,
DROP COLUMN notify, DROP COLUMN subject_it, DROP COLUMN subject_en, DROP COLUMN body_it,
DROP COLUMN body_en, DROP COLUMN icon, DROP COLUMN show_summary, DROP COLUMN show_tracking;
DROP TABLE draft_artworks;
DROP TABLE shop_first_steps;
DROP TABLE store_email_template;
ALTER TABLE shop_payment_attempts DROP COLUMN capture_requested_at, DROP COLUMN pending_capture_id;
DROP TABLE shop_order_documents;
DROP INDEX catalog_products_public_order;
DROP TABLE store_popup_views, store_popups;
ALTER TABLE operation_events DROP COLUMN support, DROP COLUMN role_change;
UPDATE admin_roles SET permissions='["overview.read","settings.read","media.read"]' WHERE name='Lettore';
DELETE FROM admin_roles WHERE name NOT IN ('Proprietario','Lettore');
INSERT INTO admin_roles(name,permissions) VALUES('Solo creazione','["products.read","products.create"]');
INSERT INTO admin_roles(name,permissions) VALUES('Operatore precedente','["products.read","products.write","orders.read","orders.write","customers.read","customers.write","media.read","media.write"]');
ALTER TABLE shop_checkout_settings DROP COLUMN mockup_enabled;
DROP TRIGGER create_order_mockup ON shop_orders;
DROP FUNCTION create_order_mockup(), initial_mockup_state(jsonb);
DROP TABLE order_proof_files, order_mockup_files, order_mockups;
DROP FUNCTION publish_order_proof();
ALTER TABLE print_combinations DROP COLUMN list_id;
DROP TABLE print_list_prices, print_lists;
ALTER TABLE catalog_tax_settings DROP COLUMN price_display;
ALTER TABLE shop_checkout_settings DROP COLUMN base_customer_group_id;
ALTER TABLE customer_groups DROP COLUMN quantity_markup;
ALTER TABLE catalog_variants DROP COLUMN special_cents;
ALTER TABLE catalog_products DROP COLUMN promotion_mode,DROP COLUMN promotion_enabled,DROP COLUMN promotion_value,DROP COLUMN promotion_from,DROP COLUMN promotion_to,DROP COLUMN promotion_stack,DROP COLUMN promotion_badge;
ALTER TABLE catalog_products DROP COLUMN ean, DROP COLUMN location, DROP COLUMN weight, DROP COLUMN sort_order, DROP COLUMN best_seller, DROP COLUMN promo;
ALTER TABLE shop_checkout_settings DROP COLUMN quantity_layout;
DROP TABLE catalog_image_grants, catalog_central_brands, catalog_central_links;
ALTER TABLE catalog_brand_colors DROP COLUMN from_central;
DROP INDEX catalog_products_admin_name, catalog_products_admin_search, catalog_products_translations_name_search, catalog_variants_inactive_sku_search`)
		check(err)
		_, err = tenant.Exec(ctx, "DELETE FROM migrations WHERE migration = ANY($1)", pendingMigrations)
		check(err)
	}
	downgrade()
	check(db.QueryRow(ctx, "SELECT id FROM managed_shops WHERE domain='secondo.test'").Scan(&database))
	tenantURL.Path = "/" + database
	other, err := pgx.Connect(ctx, tenantURL.String())
	check(err)
	defer other.Close(ctx)
	_, err = other.Exec(ctx, "INSERT INTO migrations(migration,batch) VALUES('2099_unknown',99)")
	check(err)
	var monitored atomic.Pointer[shopProcess]
	restart := func() {
		n, err = shops.New(ctx, env, func(ctx context.Context, config *config.Env, first bool, report *shops.DatabaseReport) (*shops.Instance, error) {
			site, e := openShop(ctx, config, first, report)
			if e == nil && config.String("APP_URL") == "http://uno.central.test" {
				monitored.Store(site.Handler.(*shopProcess))
			}
			return site, e
		})
		check(err)
		svc.Network = n
		handler = n.Handler(app)
	}
	restart()
	reports := n.List(ctx)
	updated := reports[0].Database
	if updated.Added != len(pendingMigrations) || updated.Applied != len(migrations.All) || updated.Backup == "" || updated.Failure != "" {
		t.Fatalf("upgrade: %+v", updated)
	}
	var checkCount int
	check(tenant.QueryRow(ctx, "SELECT count(*) FROM store_search_dictionary WHERE id=1 AND revision=0 AND entries='[]'").Scan(&checkCount))
	if checkCount != 1 {
		t.Fatal("il dizionario di ricerca deve partire senza sinonimi personalizzati")
	}
	check(tenant.QueryRow(ctx, "SELECT count(*) FROM store_pages WHERE NOT published AND NOT (SELECT require_information FROM store_identity WHERE id=1) AND NOT EXISTS (SELECT FROM store_page_roles)").Scan(&checkCount))
	if checkCount != 5 {
		t.Fatal("le pagine esistenti devono rimanere invariate senza attivare nuovi vincoli al checkout")
	}
	check(tenant.QueryRow(ctx, "SELECT count(*) FROM shop_return_settings WHERE id=1 AND revision=1 AND preferences='{}'").Scan(&checkCount))
	if checkCount != 1 {
		t.Fatal("impostazioni di reso mancanti dopo l'aggiornamento")
	}

	check(tenant.QueryRow(ctx, "SELECT count(*) FROM shop_purchase_check").Scan(&checkCount))
	if checkCount != 0 {
		t.Fatal("un negozio aggiornato non deve avere un esito di verifica inventato")
	}
	var defaultAssistant bool
	check(tenant.QueryRow(ctx, "SELECT assistant_avatar='remo' AND assistant_name='' FROM store_identity WHERE id=1").Scan(&defaultAssistant))
	if !defaultAssistant {
		t.Fatal("il negozio aggiornato deve mantenere Remo senza un nome personalizzato")
	}
	var preservedCategories int
	check(tenant.QueryRow(ctx, `SELECT count(*) FROM catalog_product_categories pc JOIN catalog_products p ON p.id=pc.product_id JOIN catalog_categories c ON pc.category_id=c.id WHERE p.model='DEMO-MUG' AND c.slug IN ('demo-accessori','demo-cancelleria')`).Scan(&preservedCategories))
	if preservedCategories != 2 {
		t.Fatalf("associazioni dopo aggiornamento: %d", preservedCategories)
	}
	var countsMatch bool
	check(tenant.QueryRow(ctx, "SELECT used=(SELECT count(*) FROM catalog_products) FROM shop_resource_limits WHERE resource='products'").Scan(&countsMatch))
	if !countsMatch {
		t.Fatal("conteggio prodotti errato dopo la migrazione")
	}
	var hasDraftArtwork bool
	check(tenant.QueryRow(ctx, "SELECT to_regclass('public.draft_artworks') IS NOT NULL").Scan(&hasDraftArtwork))
	if !hasDraftArtwork {
		t.Fatal("tabella delle grafiche in bozza assente dopo la migrazione")
	}
	var templateRevision int64
	check(tenant.QueryRow(ctx, "SELECT revision FROM store_email_template WHERE id=1").Scan(&templateRevision))
	if templateRevision != 0 {
		t.Fatal("il negozio aggiornato deve partire dal template predefinito")
	}
	var hasDocuments bool
	check(tenant.QueryRow(ctx, "SELECT to_regclass('public.shop_order_documents') IS NOT NULL AND to_regclass('public.order_documents_revision') IS NOT NULL").Scan(&hasDocuments))
	if !hasDocuments {
		t.Fatal("tabella o indice dei documenti ordine assente dopo la migrazione")
	}
	var hasPublicOrder bool
	check(tenant.QueryRow(ctx, "SELECT to_regclass('public.catalog_products_public_order') IS NOT NULL").Scan(&hasPublicOrder))
	if !hasPublicOrder {
		t.Fatal("indice di ordinamento del catalogo assente dopo la migrazione")
	}
	var preservedPermissions bool
	check(tenant.QueryRow(ctx, `SELECT
 (SELECT count(*) FROM admin_roles)=5
 AND EXISTS(SELECT FROM admin_roles WHERE name='Grafico' AND permissions='["mockups.manage","orders.read"]'::jsonb)
 AND EXISTS(SELECT FROM admin_roles WHERE name='Solo creazione'
   AND permissions @> '["variants.create","products.promotions"]'
   AND NOT permissions @> '["variants.delete"]'
   AND NOT permissions @> '["products.write"]'
   AND NOT permissions @> '["promotions.write"]')
 AND EXISTS(SELECT FROM admin_roles WHERE name='Operatore precedente' AND permissions @> '["variants.create","variants.delete","products.promotions","products.create","products.import","products.bulk","products.delete","orders.status","mockups.manage","mockups.approve","payments.manage","payments.collect","payments.refund","payments.read","customers.create","customers.recovery","groups.write","groups.read","media.purge"]')
 AND EXISTS(SELECT FROM admin_roles WHERE name='Lettore' AND permissions @> '["promotions.read","integrations.read","payment_methods.read","registration.read","shipping.read","statuses.read"]' AND NOT permissions @> '["promotions.write"]')`).Scan(&preservedPermissions))
	if !preservedPermissions {
		t.Fatal("permessi precedenti non conservati")
	}
	var priceDisplay string
	check(tenant.QueryRow(ctx, "SELECT price_display FROM catalog_tax_settings WHERE id=1").Scan(&priceDisplay))
	if priceDisplay != "inclusive" {
		t.Fatalf("visualizzazione prezzi dopo la migrazione: %q", priceDisplay)
	}
	backup := filepath.Join(env.String("SHOPS_ROOT"), reports[0].ID, "backups", updated.Backup)
	if info, e := os.Stat(backup); e != nil || info.Size() == 0 || info.Mode().Perm() != 0600 {
		t.Fatal("backup mancante")
	}
	if reports[1].Database.Failure == "" || reports[1].Status != "unavailable" || reports[2].Database.Added != 0 {
		t.Fatal("isolamento errore")
	}
	request("secondo.test", "/", nil, 503)
	request("uno.central.test", "/admin", nil, 200)
	request(assisted, "/admin/login", nil, 200)
	page = request("central.test", "/admin/shops", nil, 200)
	if !strings.Contains(page, "checkedAt") || !strings.Contains(page, "Registro incompatibile") || strings.Contains(page, dsn) {
		t.Fatal("riepilogo centrale")
	}
	n.Close()
	_, err = other.Exec(ctx, "DELETE FROM migrations WHERE migration='2099_unknown'")
	check(err)
	restart()
	for _, s := range n.List(ctx) {
		if s.Database.Added != 0 || s.Database.Failure != "" || s.Database.Backup != "" || s.Database.Applied != len(migrations.All) {
			t.Fatal("riavvio non idempotente", s.Database)
		}
	}
	events := history("?domain=assistito.test&outcome=updated").Entries
	if len(events) != 1 || events[0].Report.Backup != updated.Backup || events[0].Target != len(migrations.All) || !slices.Equal(events[0].Report.Migrations, pendingMigrations) {
		t.Fatal("aggiornamento perso al riavvio", events)
	}
	failures := history("?outcome=failed").Entries
	if len(failures) != 1 || failures[0].Domain != "secondo.test" || failures[0].Report.Failure == "" {
		t.Fatal("errore non conservato")
	}
	request("secondo.test", "/admin", nil, 200)
	n.Close()
	downgrade()
	original := os.Getenv("PATH")
	t.Setenv("PATH", t.TempDir())
	restart()
	if failed := n.List(ctx)[0]; failed.Status != "unavailable" || failed.Database.Next == "" || !strings.Contains(failed.Database.Failure, "Backup") {
		t.Fatal("backup fallito non bloccante", failed.Database)
	}
	n.Close()
	t.Setenv("PATH", original)
	_, err = tenant.Exec(ctx, "CREATE INDEX catalog_products_admin_name ON catalog_products(lower(name),id)")
	check(err)
	restart()
	failedReport := n.List(ctx)[0].Database
	if failedReport.Backup == "" || failedReport.Next == "" || !strings.Contains(failedReport.Failure, "Migrazione") {
		t.Fatal("migrazione fallita non isolata", failedReport)
	}
	request(assisted, "/", nil, 503)
	request("secondo.test", "/admin", nil, 200)
	n.Close()
	_, err = tenant.Exec(ctx, "DROP INDEX catalog_products_admin_name")
	check(err)
	env = env.With(map[string]string{"APP_URL": "http://localhost:8000", "SHOPS_SKIP_LOCAL_BACKUP": "true"})
	t.Setenv("PATH", t.TempDir())
	restart()
	if local := n.List(ctx)[0].Database; local.Added != len(pendingMigrations) || local.Backup != "" || local.Failure != "" {
		t.Fatal("ripresa locale senza backup", local)
	}
	var preserved bool
	check(tenant.QueryRow(ctx, "SELECT EXISTS(SELECT FROM users WHERE email='owner@uno.test') AND EXISTS(SELECT FROM catalog_products) AND to_regclass('catalog_products_admin_name') IS NOT NULL AND to_regclass('catalog_image_grants') IS NOT NULL").Scan(&preserved))
	if !preserved {
		t.Fatal("dati o indice mancanti dopo migrazione")
	}
	entries, err := n.History(ctx, "", "", 0)
	check(err)
	if len(entries.Entries) != 20 || entries.Before == 0 {
		t.Fatal("prima pagina storico", len(entries.Entries))
	}
	older, err := n.History(ctx, "", "", entries.Before)
	check(err)
	var expectedIDs []int64
	check(db.QueryRow(ctx, "SELECT array_agg(id ORDER BY id DESC) FROM managed_shop_history").Scan(&expectedIDs))
	var pageIDs []int64
	for _, page := range []shops.HistoryPage{entries, older} {
		for _, entry := range page.Entries {
			pageIDs = append(pageIDs, entry.ID)
		}
	}
	if !slices.Equal(pageIDs, expectedIDs) || len(older.Entries) == 0 || older.Entries[0].ID >= entries.Before || older.Before != 0 {
		t.Fatal("paginazione storico", older)
	}
	errorsPage, err := n.History(ctx, assisted, "failed", 0)
	check(err)
	if len(errorsPage.Entries) != 2 || errorsPage.Entries[0].Report.Next == "" || errorsPage.Entries[0].Report.Backup == "" || !strings.Contains(errorsPage.Entries[1].Report.Failure, "Backup") {
		t.Fatal("storico errori incompleto")
	}
	n.Close()
	_, err = db.Exec(ctx, `INSERT INTO managed_shop_history(shop_id,domain,release,target)
 SELECT id,domain,'interrupted-test',1 FROM managed_shops WHERE domain=$1`, assisted)
	check(err)
	restart()
	interrupted, err := n.History(ctx, assisted, "incomplete", 0)
	check(err)
	if len(interrupted.Entries) != 1 || interrupted.Entries[0].Report != nil || interrupted.Entries[0].Release != "interrupted-test" {
		t.Fatal("controllo interrotto perso")
	}
	n.Close()
	// The registry connection can expire while a tenant is being migrated.
	_, err = db.Exec(ctx, "ALTER ROLE network_provision SET idle_session_timeout='500ms'")
	check(err)
	var delayed atomic.Bool
	n, err = shops.New(ctx, env, func(ctx context.Context, env *config.Env, first bool, report *shops.DatabaseReport) (*shops.Instance, error) {
		if delayed.CompareAndSwap(false, true) {
			time.Sleep(1200 * time.Millisecond)
		}
		return openShop(ctx, env, first, report)
	})
	check(err)
	latest, err := n.History(ctx, "", "", 0)
	check(err)
	for _, event := range latest.Entries[:3] {
		if event.Outcome != "current" || event.Report == nil {
			t.Fatal("controllo perso dopo disconnessione dello storico", event)
		}
	}

	n.Close()
	_, err = db.Exec(ctx, "ALTER ROLE network_provision RESET idle_session_timeout")
	check(err)
	env = env.With(map[string]string{"APP_URL": "http://central.test", "SHOPS_SKIP_LOCAL_BACKUP": "false"})
	restart()
	const path = "/admin/shops/modules"
	change := func(domain string, version int, add, remove []string, keys any, want int) string {
		t.Helper()
		return request("central.test", path, map[string]any{"domain": domain, "reference": refs[domain], "password": password, "revision": version, "modules": add, "remove": remove, "stripe": keys}, want)
	}
	keys := map[string]string{"account": "acct_demo", "secret": "sk_test_fixture", "webhook": "whsec_fixture"}
	added := []string{"stripe"}
	if !n.StripeAvailable() {
		t.Fatal("pacchetto Stripe assente")
	}
	removeAll := []string{"koala-import", "product-configurator", "central-catalog"}
	_, err = tenant.Exec(ctx, `INSERT INTO catalog_import_jobs(review_key,source,currency,price_mode,state,created_at,updated_at)
 VALUES('test-active','k:fixture','EUR','inclusive','running',now(),now())`)
	check(err)
	if !strings.Contains(change(assisted, 1, added, removeAll, nil, 422), "Koala") {
		t.Fatal("importazione attiva ignorata")
	}
	_, err = tenant.Exec(ctx, `DELETE FROM catalog_import_jobs WHERE review_key='test-active';
 WITH c AS (INSERT INTO shop_carts(guest_token,updated_at) VALUES('fixture',now()) RETURNING id)
 INSERT INTO shop_cart_items(cart_id,product_id,quantity,name,code,configuration_id) SELECT id,1,1,'test','test','config' FROM c`)
	check(err)
	if !strings.Contains(change(assisted, 1, added, removeAll, nil, 422), "carrelli") {
		t.Fatal("carrelli configurati ignorati")
	}
	_, err = tenant.Exec(ctx, "DELETE FROM shop_carts WHERE guest_token='fixture'")
	check(err)
	if !strings.Contains(change(assisted, 1, added, removeAll, keys, 422), "proprietario") {
		t.Fatal("sostituzione centrale dopo consegna")
	}
	// Seed a pre-existing encrypted assignment independently of the central HTTP endpoint.
	initialRevision := int64(1)
	_, err = n.ChangeModules(ctx, assisted, refs[assisted], shops.ModuleChange{Revision: &initialRevision, Actor: 1, Add: added, Remove: removeAll, Stripe: &shopmodules.TenantStripe{Account: keys["account"], Secret: keys["secret"], Webhook: keys["webhook"]}})
	check(err)
	change(assisted, 1, nil, added, nil, 422)
	_, err = db.Exec(ctx, "UPDATE managed_shops SET ssr_mode='off' WHERE domain=$1", assisted)
	check(err)
	if n.SetSSR(ctx, assisted, refs[assisted], "", "on", 1) == nil {
		t.Fatal("conflitto SSR ignorato")
	}
	check(n.SetSSR(ctx, assisted, refs[assisted], "off", "on", 1))
	if n.SetSSR(ctx, assisted, refs[assisted], "", "off", 1) == nil {
		t.Fatal("stato SSR superato accettato")
	}
	request(assisted, "/", nil, 200)
	observed := false
	for _, store := range n.Panel() {
		if store.Domain == assisted {
			observed = store.SSRMode == "on" && store.Rendering.State == "Degradato" && store.Rendering.Fallbacks > 0
		}
	}
	if !observed {
		t.Fatal("fallback SSR del negozio non rilevato")
	}
	check(n.SetSSR(ctx, assisted, refs[assisted], "on", "off", 1))
	const webhook = "/api/payments/stripe/webhook"
	_, err = db.Exec(ctx, "UPDATE managed_shops SET storefront='suspended' WHERE domain=$1", assisted)
	check(err)
	if n.SetStorefront(ctx, assisted, refs[assisted], "", "maintenance", 1) == nil {
		t.Fatal("conflitto vetrina ignorato")
	}
	request(assisted, "/", nil, 503)
	check(n.SetStorefront(ctx, assisted, refs[assisted], "suspended", "maintenance", 1))
	request(assisted, "/", nil, 503)
	request(assisted, webhook, map[string]any{}, 400)
	request(assisted, "/admin/support", nil, 200)
	request("uno.central.test", "/health/live", nil, 200)
	if n.SetStorefront(ctx, assisted, refs[assisted], "", "suspended", 1) == nil {
		t.Fatal("stato superato accettato")
	}
	check(n.SetStorefront(ctx, assisted, refs[assisted], "maintenance", "suspended", 1))

	change("secondo.test", 0, added, nil, keys, 422)

	request(assisted, webhook, map[string]any{}, 400)
	request("secondo.test", webhook, map[string]any{}, 503)
	_, err = tenant.Exec(ctx, `WITH o AS (INSERT INTO shop_orders(cart_id,cart_revision,created_at,gross_cents,snapshot) VALUES(1,1,now(),1220,'{}') RETURNING id)
 INSERT INTO shop_payment_attempts(order_id,provider_id,provider_scope,reference,return_url,label,currency,amount_cents,expires_at,created_at)
 SELECT id,'stripe','acct_demo:test','test-reference','https://example.test/receipt','Test','EUR',1220,now()+interval '1 hour',now() FROM o`)
	check(err)
	rev := int64(2)
	if _, e := n.ChangeModules(ctx, assisted, refs[assisted], shops.ModuleChange{Revision: &rev, Remove: added}); !errors.Is(e, shops.ErrPayments) {
		t.Fatal("pagamento aperto ignorato", e)
	}
	_, err = tenant.Exec(ctx, "UPDATE shop_payment_attempts SET state='expired' WHERE reference='test-reference'")
	check(err)
	change(assisted, 2, nil, added, nil, 200)
	request(assisted, webhook, map[string]any{}, 503)
	if len(n.List(ctx)[0].Modules) != 0 {
		t.Fatal("ultimo modulo non rimosso")
	}
	n.Close()
	restart()
	request(assisted, "/", nil, 503)
	check(n.SetStorefront(ctx, assisted, refs[assisted], "suspended", "", 1))
	request(assisted, "/", nil, 200)
	change(assisted, 3, added, nil, nil, 200)
	request(assisted, webhook, map[string]any{}, 400)
	body := request("central.test", path+"?domain="+assisted+"&reference="+refs[assisted], nil, 200)
	var changes []shops.ModuleEvent
	check(json.Unmarshal([]byte(body), &changes))
	if len(changes) != 4 || changes[3].Actor == 0 || !slices.Equal(changes[3].Added, []string{shopmodules.CentralCatalog}) || changes[0].Actor == 0 || !changes[2].CredentialsChanged || len(changes[2].Removed) != 3 {
		t.Fatal("storico moduli non coerente", changes)
	}
	var encrypted []byte
	check(db.QueryRow(ctx, "SELECT stripe_credentials FROM managed_shops WHERE domain=$1", assisted).Scan(&encrypted))
	if len(encrypted) == 0 || strings.Contains(string(encrypted)+body+request("central.test", "/admin/shops", nil, 200), keys["secret"]) {
		t.Fatal("segreti Stripe non protetti")
	}
	oldShopEnv := config.NewEnv(monitored.Load().spec.Env)
	const purpose = "smtp-credentials:v1"
	oldSMTP := appsecrets.FromEnv(oldShopEnv, purpose)
	oldCipher := oldSMTP.EncryptString("smtp-fixture")
	shopDB, err := pgx.Connect(ctx, oldShopEnv.String("DATABASE_URL"))
	check(err)
	_, err = shopDB.Exec(ctx, "UPDATE store_smtp_settings SET password_ciphertext=$1 WHERE id=1", oldCipher)
	check(err)
	oldStorefront, err := crypt.New(appsecrets.ShopKey(oldShopEnv.String("APP_KEY"), 32), crypt.AES256CBC)
	check(err)
	_, err = shopDB.Exec(ctx, "UPDATE store_smtp_settings SET revision=1, enabled=false WHERE id=1")
	check(err)
	confirmation := func(conn *pgx.Conn, name, outcome string) string {
		t.Helper()
		token := fmt.Sprintf("%x", sha256.Sum256([]byte(name)))
		digest := fmt.Sprintf("%x", sha256.Sum256([]byte(token)))
		email := name + "@example.test"
		link := "http://uno.central.test/register/activation/" + token
		var customer, id int64
		check(conn.QueryRow(ctx, `INSERT INTO customers(first_name,last_name,email,password,active,created_at,updated_at)
 VALUES('Test','Cliente',$1,'unused',false,now(),now()) RETURNING id`, email).Scan(&customer))
		_, e := conn.Exec(ctx, `INSERT INTO customer_email_confirmations(customer_id,email,digest,expires_at,last_sent_at) VALUES($1,$2,$3,now()+interval '1 day',now())`, customer, email, digest)
		check(e)
		attempts := 0
		if outcome != "" {
			attempts = checkout.ReceiptAttempts
		}
		check(conn.QueryRow(ctx, `INSERT INTO shop_order_receipts(kind,confirmation_customer_id,attempts,next_attempt_at,created_at,payload)
 VALUES('confirmation',$1,$2,now(),now(),jsonb_build_object('Recipient',jsonb_build_object('Email',$3::text),'Locale','it',
 'ConfirmationDigest',$4::text,'ConfirmationCiphertext',$5::text)) RETURNING id`, customer, attempts, email, digest, oldStorefront.EncryptString(link)).Scan(&id))
		if outcome != "" {
			_, e = conn.Exec(ctx, `INSERT INTO shop_order_notification_attempts(token,notification_id,number,started_at,finished_at,outcome) VALUES($1,$2,$3,now(),now(),$4)`, name, id, attempts, outcome)
			check(e)
		}
		return link
	}
	pending := confirmation(shopDB, "pending", "")
	recovered := confirmation(shopDB, "exhausted", "transient")
	confirmation(shopDB, "permanent", "permanent")
	confirmation(shopDB, "expired", "transient")
	_, err = shopDB.Exec(ctx, `UPDATE customer_email_confirmations SET expires_at=(now() AT TIME ZONE 'UTC') +
		CASE WHEN email='expired@example.test' THEN interval '-10 minutes' ELSE interval '10 minutes' END
		WHERE email IN ('exhausted@example.test','expired@example.test')`)
	check(err)
	// Laravel stores timestamps in UTC even when PostgreSQL sessions use local time.
	databaseName := pgx.Identifier{shopDB.Config().Database}.Sanitize()
	_, err = shopDB.Exec(ctx, "ALTER DATABASE "+databaseName+" SET timezone TO 'Europe/Rome'")
	check(err)
	check(shopDB.Close(ctx))
	if shops.RetireKeys(ctx, env) == nil {
		t.Fatal("ritiro con rete in esecuzione")
	}
	nextKey := crypt.GenerateKey(crypt.AES256CBC)
	if shops.RotateKey(ctx, env, nextKey) == nil {
		t.Fatal("rotazione con servizio attivo")
	}
	n.Close()
	n = nil
	_, err = db.Exec(ctx, "UPDATE managed_shops SET stripe_credentials=$1 WHERE domain=$2", []byte("corrupt"), assisted)
	check(err)
	if shops.RotateKey(ctx, env, nextKey) == nil {
		t.Fatal("rotazione con dati danneggiati")
	}
	_, err = db.Exec(ctx, "UPDATE managed_shops SET stripe_credentials=$1 WHERE domain=$2", encrypted, assisted)
	check(err)
	check(shops.RotateKey(ctx, env, nextKey))
	if stale, e := shops.New(ctx, env, openShop); e == nil {
		stale.Close()
		t.Fatal("vecchia chiave accettata")
	}
	env = env.With(map[string]string{"SHOPS_KEY": nextKey})
	secondKey := crypt.GenerateKey(crypt.AES256CBC)
	check(shops.RotateKey(ctx, env, secondKey))
	env = env.With(map[string]string{"SHOPS_KEY": secondKey})
	var archive []byte
	check(db.QueryRow(ctx, "SELECT previous_keys FROM managed_shops WHERE domain='secondo.test'").Scan(&archive))
	_, err = db.Exec(ctx, "UPDATE managed_shops SET previous_keys=$1 WHERE domain='secondo.test'", []byte("corrupt"))
	check(err)
	restart()
	request("secondo.test", "/", nil, 503)
	request("uno.central.test", "/admin", nil, 302)
	request("uno.central.test", "/admin/login", map[string]any{"email": "owner@uno.test", "password": password}, 302)
	n.Close()
	n = nil
	_, err = db.Exec(ctx, "UPDATE managed_shops SET previous_keys=$1 WHERE domain='secondo.test'", archive)
	check(err)
	newShopEnv := config.NewEnv(monitored.Load().spec.Env)
	if len(newShopEnv.List("SHOP_DECRYPT_KEYS")) != 2 || len(newShopEnv.List("APP_PREVIOUS_KEYS")) != 0 {
		t.Fatal("chiavi precedenti HTTP")
	}
	newDB, err := pgx.Connect(ctx, newShopEnv.String("DATABASE_URL"))
	check(err)
	_, err = newDB.Exec(ctx, "ALTER DATABASE "+databaseName+" RESET timezone")
	check(err)
	var excluded int
	check(newDB.QueryRow(ctx, `SELECT count(*) FROM shop_order_receipts r JOIN customer_email_confirmations c
		ON c.customer_id=r.confirmation_customer_id WHERE c.email IN ('expired@example.test','permanent@example.test')
		AND r.attempts=r.attempt_limit`).Scan(&excluded))
	if excluded != 2 {
		t.Fatal("riattivata una conferma scaduta o con errore permanente")
	}
	_, err = newDB.Exec(ctx, `UPDATE store_smtp_settings SET enabled=true,host='smtp.example.test',username='fixture',sender_email='sender@example.test' WHERE id=1`)
	check(err)
	if !t.Run("confirmations_before_retirement", func(t *testing.T) {
		options := bootstrap.ShopOptions()
		options.Env = newShopEnv
		client := laraveltest.New(t, options)
		sent := mailtest.New(client)
		if e := checkout.SendReceipts(client.Context()); e != nil {
			t.Fatal(e)
		}
		delivered := sent.Sent[mails.CustomerActivation]()
		if len(delivered) != 2 {
			t.Fatalf("conferme inviate: %d", len(delivered))
		}
		expected := map[string]bool{pending: true, recovered: true}
		for _, message := range delivered {
			link := message.Mailable.URL
			if !expected[link] {
				t.Fatal("link di conferma alterato")
			}
			delete(expected, link)
			valid, e := customerregistration.ValidConfirmation(client.Context(), strings.TrimPrefix(link, "http://uno.central.test/register/activation/"))
			if e != nil || !valid {
				t.Fatal("link non valido", e)
			}
		}
		client.AssertDatabaseHas("shop_order_receipts", map[string]any{"attempts": checkout.ReceiptAttempts + 1, "attempt_limit": 2 * checkout.ReceiptAttempts})
	}) {
		t.FailNow()
	}
	retiredLink := confirmation(newDB, "retirement", "transient")
	_, err = newDB.Exec(ctx, "UPDATE store_smtp_settings SET password_ciphertext='damaged' WHERE id=1")
	check(err)
	if shops.RetireKeys(ctx, env) == nil {
		t.Fatal("ritiro senza decifratura")
	}
	_, err = newDB.Exec(ctx, "UPDATE store_smtp_settings SET password_ciphertext=$1 WHERE id=1", oldCipher)
	check(err)
	check(shops.RetireKeys(ctx, env))
	check(shops.RetireKeys(ctx, env))
	var retiredCipher string
	check(newDB.QueryRow(ctx, `SELECT payload->>'ConfirmationCiphertext' FROM shop_order_receipts WHERE attempts=$1 AND attempt_limit=$2`, checkout.ReceiptAttempts, 2*checkout.ReceiptAttempts).Scan(&retiredCipher))
	newStorefront, err := crypt.New(appsecrets.ShopKey(newShopEnv.String("APP_KEY"), 32), crypt.AES256CBC)
	check(err)
	if plain, e := newStorefront.DecryptString(retiredCipher); e != nil || plain != retiredLink {
		t.Fatal("conferma non recuperata al ritiro")
	}
	_, err = newDB.Exec(ctx, "UPDATE store_smtp_settings SET enabled=false WHERE id=1")
	check(err)
	var resealed string
	check(newDB.QueryRow(ctx, "SELECT password_ciphertext FROM store_smtp_settings WHERE id=1").Scan(&resealed))
	current := appsecrets.FromEnv(newShopEnv.With(map[string]string{"SHOP_DECRYPT_KEYS": ""}), purpose)
	if plain, e := current.DecryptString(resealed); e != nil || plain != "smtp-fixture" {
		t.Fatal("credenziali SMTP non recuperate")
	}
	if _, e := oldSMTP.DecryptString(resealed); e == nil {
		t.Fatal("credenziali SMTP ancora cifrate con chiave precedente")
	}
	check(newDB.Close(ctx))
	var remaining int
	check(db.QueryRow(ctx, "SELECT COUNT(*) FROM managed_shops WHERE previous_keys IS NOT NULL").Scan(&remaining))
	if remaining != 0 {
		t.Fatal("chiavi precedenti non ritirate")
	}
	restart()
	for _, host := range []string{"uno.central.test", "secondo.test"} {
		request(host, "/admin/login", map[string]any{"email": "owner@uno.test", "password": password}, 302)
	}
	for _, s := range n.List(ctx) {
		if s.Status == "unavailable" || s.Reference == refs[s.Domain] || s.StripeUnavailable {
			t.Fatal("rotazione incompleta", s.Domain)
		}
		refs[s.Domain] = s.Reference
	}
	request(assisted, webhook, map[string]any{}, 400)
	request("uno.central.test", "/admin", nil, 200)
	process := monitored.Load()
	checkPools := func() {
		t.Helper()
		stats := process.stats()
		for name, want := range map[string]int{"web": 8, "admin": 2, "worker": 2} {
			if got := stats[name].MaxOpenConnections; got != want {
				t.Fatalf("pool %s del processo negozio: limite %d, atteso %d", name, got, want)
			}
		}
	}
	checkPools()
	adminApp := process.control
	laravel.Report(adminApp.Context(ctx), errors.New("verifica-journal-negozio"))
	deadlineJournal := time.Now().Add(4 * time.Second)
	for !strings.Contains(request("uno.central.test", "/admin/error-logs", nil, 200), "verifica-journal-negozio") {
		if time.Now().After(deadlineJournal) {
			t.Fatal("registro del negozio vuoto")
		}
		time.Sleep(40 * time.Millisecond)
	}
	if strings.Contains(request("secondo.test", "/admin/error-logs", nil, 200), "verifica-journal-negozio") {
		t.Fatal("registro condiviso")
	}
	child := process.child.Load()
	check(child.Kill())
	deadlineDown := time.Now().Add(4 * time.Second)
	for process.online.Load() && time.Now().Before(deadlineDown) {
		time.Sleep(5 * time.Millisecond)
	}
	request("uno.central.test", "/admin", nil, 503)
	request(assisted, webhook, map[string]any{}, 400)
	waitChild := time.Now().Add(10 * time.Second)
	for process.child.Load() == child || !process.online.Load() {
		if time.Now().After(waitChild) {
			t.Fatal("negozio non riavviato")
		}
		time.Sleep(50 * time.Millisecond)
	}
	request("uno.central.test", "/health/live", nil, 200)
	checkPools()
	const deletion = "/admin/shops/deletions"
	remove := func(s shops.Store, mode string, status int) string {
		t.Helper()
		return request("central.test", deletion, map[string]any{"domain": s.Domain, "reference": s.Reference, "confirmation": s.Domain, "backup": mode, "eraseCopies": mode == "none", "password": password}, status)
	}
	stores := n.List(ctx)
	firstStore := stores[0]
	terms := map[string]any{"quotaMiB": 1, "customer": "Cliente", "contact": "shop@example.test", "plan": "Pro", "starts": "2026-01-01", "ends": "2026-12-31", "included": []string{"stripe"}}
	contract := map[string]any{"domain": assisted, "reference": firstStore.Reference, "password": password, "contract": terms}
	request("central.test", "/admin/shops/contracts", contract, 200)
	request("central.test", "/admin/shops/contracts", contract, 422)
	terms["version"] = 1
	contract["renew"] = true
	terms["ends"] = "2027-12-31"
	request("central.test", "/admin/shops/contracts", contract, 200)
	root := env.String("SHOPS_ROOT")
	private := filepath.Join(root, firstStore.ID, "media", "fixture")
	check(os.WriteFile(private, make([]byte, 1<<20), 0600))
	const spacesPath = "/admin/shops/media-space?references="
	request("central.test", spacesPath+"invalid", nil, 422)
	request("central.test", spacesPath+firstStore.Reference+","+firstStore.Reference, nil, 422)
	var spaces map[string]*struct{ Used, Limit int64 }
	check(json.Unmarshal([]byte(request("central.test", spacesPath+firstStore.Reference+","+refs["secondo.test"]+","+refs["uno.central.test"], nil, 200)), &spaces))
	if len(spaces) != 3 || spaces[firstStore.Reference] == nil || spaces[firstStore.Reference].Used < 1<<20 || spaces[firstStore.Reference].Limit != 1<<20 || spaces[refs["secondo.test"]] == nil || spaces[refs["secondo.test"]].Limit != 5<<30 || spaces[refs["uno.central.test"]] == nil || spaces[refs["uno.central.test"]].Limit != 0 {
		t.Fatal("spazio negozi non coerente", spaces)
	}
	login(chosen, 302)
	{ // Owner configuration, including a restart initiated by the tenant.
		const endpoint = shops.PaymentConnectionPath
		type state struct {
			Revision    int64
			Result      string
			Connections []struct{ Provider, Account, Mode string }
		}
		read := func(op string) state {
			var out state
			raw := request(assisted, endpoint+"?operation="+op, nil, 200)
			if strings.Contains(raw, "secret_fixture") || strings.Contains(raw, "client_fixture") || strings.Contains(raw, "sk_test_fixture") {
				t.Fatal("secret disclosed")
			}
			check(json.Unmarshal([]byte(raw), &out))
			return out
		}
		before := read("")
		change(assisted, int(before.Revision), []string{shopmodules.PayPal}, nil, nil, 200)
		if got := read(""); len(got.Connections) != 2 || got.Connections[1].Account != "" || got.Connections[0].Account == "" {
			t.Fatal("grant", got)
		}
		send := func(provider string, k any, verify, confirm bool) state {
			t.Helper()
			now := read("")
			op := fmt.Sprintf("payment-operation-%d", time.Now().UnixNano())
			input := map[string]any{"password": chosen, "provider": provider, "operation": op, "revision": now.Revision, "verify": verify, "confirmChange": confirm}
			if provider == shopmodules.PayPal {
				input["paypal"] = k
			} else {
				input["stripe"] = k
			}
			request(assisted, endpoint, input, 202)
			for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); {
				time.Sleep(100 * time.Millisecond)
				if result := read(op); result.Result != "" {
					return result
				}
			}
			t.Fatal("owner operation timed out")
			return state{}
		}
		if v := send(shopmodules.Stripe, nil, true, false); v.Result != "verified" {
			t.Fatal(v)
		}
		pp := map[string]string{"merchant": "merchant_fixture", "client": "client_fixture", "secret": "secret_fixture", "webhook": "hook_fixture", "mode": "sandbox"}
		v := send(shopmodules.PayPal, pp, false, true)
		if v.Result != "saved" || v.Connections[1].Account == "" {
			t.Fatal(v)
		}
		shown := request(assisted, endpoint, map[string]any{"provider": shopmodules.PayPal, "password": chosen, "revision": v.Revision, "reveal": "secret"}, 200)
		if strings.TrimSpace(shown) != `{"value":"secret_fixture"}` {
			t.Fatal("risposta di consultazione non limitata al campo richiesto")
		}
		var detail string
		check(db.QueryRow(ctx, `SELECT detail FROM managed_activity WHERE domain=$1 AND action='Consultazione payment-paypal' ORDER BY id DESC LIMIT 1`, assisted).Scan(&detail))
		if strings.Contains(detail, pp["secret"]) || !strings.Contains(detail, "campo secret") {
			t.Fatal("registrazione consultazione non valida")
		}
		for _, id := range []string{shopmodules.Stripe, shopmodules.PayPal} {
			for _, active := range []bool{true, false} {
				request(assisted, endpoint, map[string]any{"password": chosen, "provider": id, "revision": v.Revision, "active": active}, 200)
				var current bool
				check(tenant.QueryRow(ctx, "SELECT active FROM shop_checkout_methods WHERE provider_id=$1", id).Scan(&current))
				if active != current {
					t.Fatal("checkout", id)
				}
			}
		}
		pp["merchant"] = "changed_merchant"
		if got := send(shopmodules.PayPal, pp, false, false); got.Result != shops.ErrConfirmAccount.Error() || got.Revision != v.Revision {
			t.Fatal(got)
		}
		pp["webhook"] = "invalid"
		if got := send(shopmodules.PayPal, pp, true, false); got.Result != shops.ErrPayPal.Error() || got.Revision != v.Revision {
			t.Fatal(got)
		}
		pp["webhook"] = "hook_fixture"
		if got := send(shopmodules.PayPal, pp, false, true); got.Result != "saved" || got.Revision != v.Revision+1 {
			t.Fatal(got)
		}
	}
	var photo int64
	check(tenant.QueryRow(ctx, "SELECT id FROM media_files WHERE name LIKE '%.png' LIMIT 1").Scan(&photo))
	duplicate := func(status int) string {
		return request(assisted, fmt.Sprintf("/admin/media/files/%d/copies", photo), map[string]any{"folder_id": 1, "name": "quota.png"}, status)
	}
	if !strings.Contains(duplicate(422), "media") {
		t.Fatal("manca il messaggio quota")
	}
	contract["renew"] = false
	terms["version"] = 2
	terms["quotaMiB"] = 0
	request("central.test", "/admin/shops/contracts", contract, 200)
	duplicate(201)
	terms["version"] = 3
	terms["quotaMiB"] = 1
	request("central.test", "/admin/shops/contracts", contract, 422)
	contract["change"] = map[string]any{"confirmExcess": true}
	request("central.test", "/admin/shops/contracts", contract, 200)
	duplicate(422)
	check(os.WriteFile(private, []byte("private"), 0600))
	privateUsage, err := n.MediaUsage(ctx, assisted, firstStore.Reference)
	check(err)
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte("shared")))
	sharedPath := filepath.Join("shared-catalog", "v1", digest[:2], digest, "original")
	check(os.MkdirAll(filepath.Dir(filepath.Join(root, sharedPath)), 0700))
	check(os.WriteFile(filepath.Join(root, sharedPath), []byte("shared"), 0600))
	_, err = tenant.Exec(ctx, `INSERT INTO catalog_central_links SELECT 1,id,'{}',now() FROM catalog_products LIMIT 1`)
	check(err)
	_, err = tenant.Exec(ctx, `INSERT INTO catalog_image_grants SELECT $1,product_id FROM catalog_central_links`, digest)
	check(err)
	sharedUsage, err := n.MediaUsage(ctx, assisted, firstStore.Reference)
	check(err)
	if sharedUsage != privateUsage || privateUsage < int64(len("private")) {
		t.Fatalf("uso media prima e dopo il collegamento al catalogo centrale: %d / %d", privateUsage, sharedUsage)
	}
	if _, e := n.Remove(ctx, assisted, firstStore.Reference, ""); !errors.Is(e, shops.ErrDomain) {
		t.Fatal("modalità mancante accettata", e)
	}
	request("central.test", deletion, map[string]any{"domain": assisted, "reference": firstStore.Reference, "confirmation": assisted, "backup": "none", "password": password}, 422)
	request("central.test", deletion, map[string]any{"domain": assisted, "reference": firstStore.Reference, "confirmation": "other.test", "backup": "none", "eraseCopies": true, "password": password}, 422)
	request("central.test", deletion, map[string]any{"domain": assisted, "reference": firstStore.Reference, "confirmation": assisted, "backup": "none", "eraseCopies": true, "password": "wrong"}, 422)
	remove(firstStore, "full", 422)
	request(assisted, "/", nil, 200)
	if _, err = os.Stat(private); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", original)
	check(os.WriteFile(filepath.Join(root, sharedPath), []byte("corrupt"), 0600))
	remove(firstStore, "full", 422)
	request(assisted, "/", nil, 200)
	check(os.WriteFile(filepath.Join(root, sharedPath), []byte("shared"), 0600))
	// A separate open connection prevents DROP until the operator retries.
	remove(firstStore, "full", 422)
	request(assisted, "/", nil, 503)
	check(tenant.Close(ctx))
	n.Close()
	restart()
	request(assisted, "/", nil, 503)
	archived := filepath.Join(root, "deleted-backups", n.List(ctx)[0].Removal, "media", "fixture")
	check(os.WriteFile(archived, []byte("altered"), 0600))
	remove(firstStore, "resume", 422)
	check(os.WriteFile(archived, []byte("private"), 0600))
	var result struct{ Backup string }
	check(json.Unmarshal([]byte(remove(firstStore, "resume", 200)), &result))
	request(assisted, "/", nil, 421)
	for _, path := range []string{"shop.json", "media/fixture", sharedPath} {
		_, err = os.Stat(filepath.Join(root, result.Backup, path))
		check(err)
	}
	_, err = os.Stat(filepath.Join(root, sharedPath))
	check(err)
	if _, err = os.Stat(private); !os.IsNotExist(err) {
		t.Fatal("media privati residui")
	}
	if _, err := os.Stat(backup); err != nil {
		t.Fatalf("backup di migrazione non conservato: %v", err)
	}
	backupName := filepath.Base(result.Backup)
	if err = n.Restore(ctx, "wrong.test", backupName, 1); err == nil {
		t.Fatal("dominio diverso accettato")
	}
	check(n.Restore(ctx, assisted, backupName, 1))
	if err = n.Restore(ctx, assisted, backupName, 1); err == nil {
		t.Fatal("sovrascrittura accettata")
	}
	request(assisted, "/", nil, 200)
	if nodes, e := n.Nodes(ctx); e != nil || len(nodes) != 1 || nodes[0].ID != "local" || nodes[0].Shops < 1 || n.Panel()[0].Generation <= firstStore.Generation {
		t.Fatalf("registro nodi %v %v", nodes, e)
	}
	if restored := n.Panel()[0]; restored.SSRMode != "off" || !restored.PayPalConfigured || !restored.StripeConfigured || restored.PayPalUnavailable || restored.StripeUnavailable || restored.Contract.Version != 4 || restored.Contract.QuotaMiB != 1 || restored.Contract.Ends != "2027-12-31" {
		t.Fatal("contratto perso")
	}
	_, err = n.SaveAssignedContract(ctx, shops.Administration{Domain: assisted, Reference: firstStore.Reference, Generation: firstStore.Generation, Contract: n.Panel()[0].Contract}, 1)
	if !errors.Is(err, shops.ErrDomain) {
		t.Fatal("scheda precedente al ripristino accettata", err)
	}
	terms["version"] = 4
	contract["renew"] = false
	request("central.test", "/admin/shops/contracts", contract, 422)
	const transfer = "integration-hold-01"
	check(n.Local().Hold(ctx, assisted, firstStore.Reference, transfer, 1))
	if n.Restart(ctx, assisted, firstStore.Reference) == nil || n.Local().Release(ctx, assisted, "wrong") == nil {
		t.Fatal("blocco ignorato")
	}
	request(assisted, "/", nil, 503)
	check(n.Local().Release(ctx, assisted, transfer))
	request(assisted, "/", nil, 200)
	if n.Local().Hold(ctx, assisted, firstStore.Reference, transfer, 1) == nil {
		t.Fatal("operazione duplicata accettata")
	}
	request(assisted, "/", nil, 200)
	rawMedia, err := os.ReadFile(private)
	check(err)
	if string(rawMedia) != "private" {
		t.Fatal("media non ripristinati")
	}
	_, err = n.Snapshot(ctx, assisted, firstStore.Reference, 1)
	check(err)
	_, err = n.Remove(ctx, assisted, firstStore.Reference, "none")
	check(err)
	if _, err := os.Lstat(filepath.Join(root, firstStore.ID)); !os.IsNotExist(err) {
		t.Fatalf("residui del negozio ripristinato: %v", err)
	}
	if err = n.Restore(ctx, assisted, backupName, 1); err == nil {
		t.Fatal("backup cancellato ancora ripristinabile")
	}
	check(other.Close(ctx))
	check(json.Unmarshal([]byte(remove(stores[1], "database", 200)), &result))
	files, err := os.ReadDir(filepath.Join(root, result.Backup))
	check(err)
	if len(files) != 1 || !strings.HasSuffix(files[0].Name(), ".dump") {
		t.Fatal("backup parziale errato")
	}
	shopDir := filepath.Join(root, stores[2].ID)
	journal := filepath.Join(shopDir, "error-journal")
	check(os.MkdirAll(journal, 0700))
	check(os.WriteFile(filepath.Join(journal, "errors.log"), []byte("fixture"), 0600))
	remove(stores[2], "none", 200)
	if _, err := os.Lstat(shopDir); !os.IsNotExist(err) {
		t.Fatalf("directory residua dopo eliminazione: %v", err)
	}
	files, err = os.ReadDir(filepath.Join(root, "deleted-backups"))
	check(err)
	if len(files) != 1 || files[0].Name() != filepath.Base(result.Backup) {
		t.Fatal("numero backup inatteso")
	}
	check(db.QueryRow(ctx, `SELECT (SELECT count(*) FROM pg_database WHERE datname ~ '^shop_[a-f0-9]{24}$') +
 (SELECT count(*) FROM pg_roles WHERE rolname ~ '^shop_[a-f0-9]{24}$') + (SELECT count(*) FROM managed_shops)`).Scan(&remnants))
	if remnants != 0 {
		t.Fatal("risorse residue dopo eliminazione")
	}
	n.Close()
	n = nil
	// Simulate a temporary outage without modifying a real tenant database.
	_, err = db.Exec(ctx, `INSERT INTO managed_shops(domain,id,name,email,modules)
 VALUES('retry.test','shop_000000000000000000000001','Retry','owner@retry.test','{}')`)
	check(err)
	var opens atomic.Int32
	n, err = shops.NewServing(ctx, env, func(context.Context, *config.Env, bool, *shops.DatabaseReport) (*shops.Instance, error) {
		if opens.Add(1) == 1 {
			return nil, errors.New("temporary outage")
		}
		return &shops.Instance{Handler: http.NotFoundHandler(), Completed: func() bool { return true }, Start: func() {}, Close: func() {}}, nil
	})
	check(err)
	handler = n.Handler(app)
	request("retry.test", "/", nil, 503)
	deadline := time.Now().Add(50 * time.Second)
	for n.List(ctx)[0].Status != "active" {
		if time.Now().After(deadline) {
			t.Fatal("riapertura automatica non avvenuta")
		}
		time.Sleep(250 * time.Millisecond)
	}
	if opens.Load() != 2 {
		t.Fatal("numero tentativi", opens.Load())
	}
	request("retry.test", "/", nil, 404)
}

func assertInitialShopRoles(t *testing.T, ctx context.Context, tenant *pgx.Conn) {
	t.Helper()
	owner := adminaccess.Role{ID: models.OwnerRoleID}
	templates, err := owner.Templates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var roles, admins, owners int
	err = tenant.QueryRow(ctx, `SELECT (SELECT count(*) FROM admin_roles), count(*),
		count(*) FILTER (WHERE admin_role_id=$1 AND admin_active) FROM users WHERE is_admin`, owner.ID).Scan(&roles, &admins, &owners)
	if err != nil {
		t.Fatal(err)
	}
	if roles != len(templates)+1 || admins != 1 || owners != 1 {
		t.Fatalf("ruoli %d, amministratori %d, proprietari attivi %d", roles, admins, owners)
	}
	for _, template := range templates {
		var keys []adminaccess.Permission
		if err := tenant.QueryRow(ctx, "SELECT permissions FROM admin_roles WHERE name=$1 AND id<>$2", template.Name, owner.ID).Scan(&keys); err != nil {
			t.Fatalf("%s: %v", template.Name, err)
		}
		if !slices.Equal(keys, template.Permissions) {
			t.Fatalf("%s: permessi %v, attesi %v", template.Name, keys, template.Permissions)
		}
	}
}

func assertInitialShopCheckout(t *testing.T, ctx context.Context, tenant *pgx.Conn) {
	t.Helper()
	var countries, methods, destinations []string
	var active int
	err := tenant.QueryRow(ctx, `SELECT
		ARRAY(SELECT country FROM shop_checkout_countries ORDER BY country),
		ARRAY(SELECT kind FROM shop_checkout_methods ORDER BY kind),
		ARRAY(SELECT m.kind || ':' || d.country FROM shop_checkout_destinations d
			JOIN shop_checkout_methods m ON m.id = d.method_id ORDER BY m.kind, d.country),
		(SELECT count(*) FROM shop_checkout_methods WHERE active)`).Scan(&countries, &methods, &destinations, &active)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(countries, []string{"IT"}) {
		t.Fatalf("paesi abilitati al checkout: %v", countries)
	}
	if !slices.Equal(methods, []string{"bank_transfer", "cash_on_delivery", "courier", "free_shipping", "online_checkout", "pickup"}) || active != 0 {
		t.Fatalf("metodi iniziali: %v, attivi: %d", methods, active)
	}
	if !slices.Equal(destinations, []string{"courier:IT", "free_shipping:IT", "pickup:IT"}) {
		t.Fatalf("destinazioni iniziali: %v", destinations)
	}
}

func TestInitialAccessExpiry(t *testing.T) {
	var access initialAccessLimit
	access.set(17, time.Now().Add(-time.Minute))
	user := &models.User{}
	user.ID = 17
	if access.allowed(user) {
		t.Fatal("accesso iniziale scaduto")
	}
	user.AdminAccessVersion = 1
	if !access.allowed(user) {
		t.Fatal("proprietario definitivo bloccato")
	}
	user.AdminAccessVersion = 0
	user.ID = 18
	if !access.allowed(user) {
		t.Fatal("altro utente bloccato")
	}
}

func assertShopResourceLimits(t *testing.T, ctx context.Context, n *shops.Network, db *pgx.Conn, dsn, domain, ref string, offer shops.Offer) {
	t.Helper()
	var contract shops.Contract
	for _, s := range n.Panel() {
		if s.Domain == domain {
			contract = s.Contract
		}
	}
	assign := func(maximum *int64, confirm bool) error {
		offer.Selection.Limits = map[string]shops.PlanLimit{"products": {Value: maximum, Blocking: true, WarningPercent: 80}}
		c, err := n.SaveSubscription(ctx, domain, ref, contract, shops.ContractChange{Action: "assign", Offer: &offer, ConfirmExcess: confirm}, 1)
		if err == nil {
			contract = c
		}
		return err
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(assign(new(int64(2)), false))
	const insert = "INSERT INTO catalog_products(name,model,slug,created_at,updated_at) VALUES($1,$1,$1,now(),now())"
	_, err := db.Exec(ctx, insert, "limit-first")
	check(err)
	second, err := pgx.Connect(ctx, dsn)
	check(err)
	defer second.Close(ctx)
	start := make(chan struct{})
	result := make(chan error, 2)
	for i, c := range []*pgx.Conn{db, second} {
		go func() { <-start; _, e := c.Exec(ctx, insert, fmt.Sprintf("limit-%d", i)); result <- e }()
	}
	close(start)
	a, b := <-result, <-result
	if a != nil {
		a, b = b, a
	}
	var failure *pgconn.PgError
	if a != nil || !errors.As(b, &failure) || failure.ConstraintName != "shop_limit_products" {
		t.Fatal(a, b)
	}
	if err = assign(new(int64(1)), false); !errors.Is(err, shops.ErrExcess) {
		t.Fatal("manca conferma", err)
	}
	check(assign(new(int64(1)), true))
	_, err = db.Exec(ctx, "UPDATE catalog_products SET name='Updated' WHERE model='limit-first'")
	check(err)
	usage, err := n.ResourceUsage(ctx, domain, ref)
	check(err)
	if !slices.ContainsFunc(n.CommercialPanel(ctx), func(s shops.Store) bool { return s.Domain == domain && s.OverLimit }) {
		t.Fatal("superamento soglia assente dalla console")
	}
	if usage.Products != 2 || usage.Version != contract.Version {
		t.Fatal(usage)
	}
	_, err = db.Exec(ctx, insert, "limit-refused")
	if !errors.As(err, &failure) || failure.ConstraintName != "shop_limit_products" {
		t.Fatal(err)
	}
	_, err = db.Exec(ctx, "DELETE FROM catalog_products WHERE model LIKE 'limit-%'")
	check(err)
	_, err = db.Exec(ctx, insert, "limit-again")
	check(err)
	check(assign(nil, false))
	_, err = db.Exec(ctx, insert, "limit-unlimited")
	check(err)
	_, err = db.Exec(ctx, "DELETE FROM catalog_products WHERE model LIKE 'limit-%'")
	check(err)
}

func TestStorageBoxShop(t *testing.T) {
	if os.Getenv("RP_LAB_BOX") == "" || os.Getenv("RP_LAB_DSN") == "" {
		t.Skip("scripts/test-storage-box.sh bash scripts/test-box-postgres.sh")
	}
	ctx := t.Context()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	u, e := url.Parse(os.Getenv("RP_LAB_DSN"))
	check(e)
	pw, _ := u.User.Password()
	if u.Hostname() != "127.0.0.1" || len(pw) != 48 || strings.Trim(pw, "0123456789abcdef") != "" {
		t.Fatal("lab")
	}
	db, e := pgx.Connect(ctx, u.String())
	check(e)
	defer db.Close(ctx)
	_, e = db.Exec(ctx, "CREATE ROLE box_provision LOGIN CREATEDB CREATEROLE PASSWORD '"+pw+"'; GRANT CREATE ON SCHEMA public TO box_provision")
	check(e)
	u.User = url.UserPassword("box_provision", pw)
	root := t.TempDir() + "/shops"
	env := config.NewEnv(map[string]string{
		"APP_ENV": "production", "APP_URL": "http://central.test", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
		"DATABASE_URL": os.Getenv("RP_LAB_DSN"), "SHOPS_PROVISION_URL": u.String(),
		"SHOPS_ISOLATION": "development", "SHOPS_ROOT": root, "SHOPS_KEY": crypt.GenerateKey(crypt.AES256CBC),
		"SHOPS_RUNTIME": `{"*":{"ssr":false}}`, "SHOPS_RESTIC_REPOSITORY": os.Getenv("RESTIC_REPOSITORY"),
		"SHOPS_RESTIC_PASSWORD_FILE": os.Getenv("RESTIC_PASSWORD_FILE"), "SHOPS_BACKUP_NODE": "node1",
	})
	n, e := shops.New(ctx, env, openShop)
	check(e)
	defer n.Close()
	s, _, e := n.Create(ctx, shops.Store{Domain: "box.test", Name: "Box", Email: "owner@box.test"}, nil)
	check(e)
	file := filepath.Join(root, s.ID, "media", "fixture")
	check(os.WriteFile(file, []byte("prova"), 0600))
	tenant := func(dsn string) *pgx.Conn {
		addr, err := url.Parse(dsn)
		check(err)
		addr.Path = "/" + s.ID
		c, err := pgx.Connect(ctx, addr.String())
		check(err)
		_, err = c.Exec(ctx, "SET ROLE "+pgx.Identifier{s.ID}.Sanitize())
		check(err)
		return c
	}
	source := os.Getenv("RP_LAB_DSN")
	orderDB := tenant(source)
	_, e = orderDB.Exec(ctx, "CREATE TABLE rp_dr_orders(id integer PRIMARY KEY); INSERT INTO rp_dr_orders VALUES(1)")
	check(e)
	check(orderDB.Close(ctx))
	reopened := false
	probe := storagebox.WithProgress(ctx, func(stage string) {
		if strings.HasPrefix(stage, "Negozio riaperto") {
			reopened = readiness(n, s.Domain) == 200
			later := tenant(source)
			_, err := later.Exec(ctx, "INSERT INTO rp_dr_orders VALUES(2)")
			check(err)
			check(later.Close(ctx))
			check(os.WriteFile(filepath.Join(filepath.Dir(file), "later"), []byte("next"), 0600))
		}
	})
	ref, e := n.Snapshot(probe, s.Domain, s.Reference, 1)
	if e == nil && !reopened {
		t.Fatal("shop offline during upload")
	}
	check(e)
	if !strings.Contains(ref, "-boxfull-") {
		t.Fatal(ref)
	}
	saved, e := n.Remove(ctx, s.Domain, s.Reference, "full")
	check(e)
	if !strings.HasPrefix(saved, "storage-box/") {
		t.Fatal(saved)
	}
	if _, e = os.Stat(filepath.Join(root, "deleted-backups")); !os.IsNotExist(e) {
		t.Fatal("backup locale")
	}
	if n.Restore(ctx, "other.test", ref, 1) == nil {
		t.Fatal("dominio")
	}
	if target := os.Getenv("RP_RECOVERY_DSN"); target != "" {
		addr, e := url.Parse(target)
		check(e)
		password, _ := addr.User.Password()
		if addr.Hostname() != "127.0.0.1" || addr.Host == u.Host || len(password) != 48 || strings.Trim(password, "0123456789abcdef") != "" {
			t.Fatal("destinazione di prova")
		}
		fresh, e := pgx.Connect(ctx, target)
		check(e)
		_, e = fresh.Exec(ctx, "CREATE ROLE box_provision LOGIN CREATEDB CREATEROLE PASSWORD '"+password+"'; GRANT CREATE ON SCHEMA public TO box_provision")
		check(e)
		check(fresh.Close(ctx))
		addr.User = url.UserPassword("box_provision", password)
		dest := t.TempDir() + "/replacement"
		n, e = shops.New(ctx, env.With(map[string]string{"SHOPS_ROOT": dest, "DATABASE_URL": target, "SHOPS_PROVISION_URL": addr.String()}), openShop)
		check(e)
		defer n.Close()
		source = target
		file = filepath.Join(dest, s.ID, "media", "fixture")
	}
	startRecovery := time.Now()
	check(n.Restore(ctx, s.Domain, ref, 1))
	recovered := tenant(source)
	var orders []int32
	check(recovered.QueryRow(ctx, "SELECT array_agg(id ORDER BY id) FROM rp_dr_orders").Scan(&orders))
	check(recovered.Close(ctx))
	if len(orders) != 1 || orders[0] != 1 || readiness(n, s.Domain) != 200 {
		t.Fatal("punto PostgreSQL o readiness errati", orders)
	}
	t.Logf("Negozio ripristinato e online in %s, ordine 1 presente, ordine 2 escluso", time.Since(startRecovery))
	data, e := os.ReadFile(file)
	check(e)
	if _, err := os.Stat(filepath.Join(filepath.Dir(file), "later")); !os.IsNotExist(err) {
		t.Fatal("file posteriore al punto di recupero")
	}
	if string(data) != "prova" || len(n.Panel()) != 1 {
		t.Fatal("ripristino")
	}
}
