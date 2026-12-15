package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/crypt"
	"go.laravel.com/hash"

	"app/bootstrap"
	"app/database/migrations"
	"app/internal/deploymentdb"
	"app/internal/shops"
	"app/services"
	"app/support/adminsetup"
)

func TestShopNetwork(t *testing.T) {
	dsn := os.Getenv("NETWORK_TEST_URL")
	if dsn == "" {
		t.Skip("scripts/test-shop-network.sh")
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
		"APP_ENV": "production", "APP_URL": "http://central.test", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
		"DATABASE_URL": dsn, "SHOP_MODULE_ROOT": os.Getenv("NETWORK_TEST_MODULES"),
		"SHOPS_ROOT": t.TempDir() + "/private", "SHOPS_KEY": crypt.GenerateKey(crypt.AES256CBC),
		"SHOPS_PROVISION_URL": provisionURL.String(), "INERTIA_SSR": "false",
		"SESSION_DRIVER": "database", "CACHE_STORE": "database", "QUEUE_CONNECTION": "database",
		"CATALOG_MEDIA_ROOT": t.TempDir(), "OTEL_SDK_DISABLED": "true",
	})
	opts := bootstrap.AdminOptions()
	opts.Env = env
	admin, err := laravel.New(opts)
	check(err)
	defer admin.Close()
	check(admin.Call(ctx, console.New(nil, io.Discard, io.Discard), "migrate", "--force"))
	options := bootstrap.ShopOptions()
	options.Env = env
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
	failed.Close()
	check(deploymentdb.PostgresCommand(ctx, &reader, nil, io.Discard, "pg_dump", "--no-password", "--format=custom", "--table=public.managed_shops", "--table=public.managed_shop_history", "--table=public.managed_shop_history_id_seq"))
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
	n, err := newShopNetwork(ctx, env, admin)
	check(err)
	defer func() {
		if n != nil {
			n.Close()
		}
	}()
	svc := services.From(admin.Context(ctx))
	svc.Network = n
	handler := n.Handler(app)
	jar, _ := cookiejar.New(nil)
	request := func(host, path string, data map[string]any, status int) string {
		t.Helper()
		method := "GET"
		if data != nil {
			method = "POST"
		}
		body, err := json.Marshal(data)
		check(err)
		r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(string(body)))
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
		jar.SetCookies(r.URL, w.Result().Cookies())
		if w.Code != status {
			t.Fatalf("%s %s%s: %d want %d %.240s", method, host, path, w.Code, status, w.Body.String())
		}
		return w.Body.String()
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
	request("unknown.test", "/", nil, 421)
	request("central.test", "/admin/shops", nil, 200)
	request("central.test", "/admin/shops", map[string]any{"name": "Negozio", "domain": "error.test", "email": "owner@uno.test", "password": "errata"}, 422)
	if len(n.List(ctx)) != 0 {
		t.Fatal("negozio inatteso")
	}
	data := map[string]any{"name": "Nuovo", "domain": "uno.central.test", "email": "owner@uno.test", "password": password, "modules": []string{"stripe"}}
	request("central.test", "/admin/shops", data, 422)
	refs := map[string]string{}
	data["modules"] = []string{}
	for _, host := range []string{"uno.central.test", "secondo.test"} {
		data["domain"] = host
		if host == "secondo.test" {
			data["modules"] = []string{"koala-import"}
		}
		result := request("central.test", "/admin/shops", data, 201)
		var created struct {
			Code  string
			Store shops.Store
		}
		check(json.Unmarshal([]byte(result), &created))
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
		var rows int
		check(tenant.QueryRow(ctx, `SELECT (SELECT count(*) FROM users)+(SELECT count(*) FROM catalog_products)+(SELECT count(*) FROM shop_orders)`).Scan(&rows))
		if rows != 0 {
			t.Fatal("dati ereditati dal centrale")
		}
		check(tenant.Close(ctx))
		request(host, "/setup", nil, 302)
		page := request(host, "/admin/setup", nil, 200)
		if strings.Contains(page, "owner@uno.test") || !strings.Contains(page, "fixedOwner") {
			t.Fatal("email del proprietario esposta o setup non vincolato")
		}
		if host == "uno.central.test" {
			rotated := request("central.test", "/admin/shops/setup-codes", map[string]any{"domain": host, "reference": refs[host], "password": password}, 200)
			var next struct{ Code string }
			check(json.Unmarshal([]byte(rotated), &next))
			if next.Code == created.Code {
				t.Fatal("codice non ruotato")
			}
			created.Code = next.Code
		}
		request(host, "/admin/setup", map[string]any{"token": created.Code, "name": "Attore", "email": "wrong@example.test", "password": password, "password_confirmation": password, "store_name": host, "primary": "it", "italian": true}, 422)
		setup(host, created.Code, "owner@uno.test")
		request(host, "/admin/catalog/central", nil, 404)
		if host == "uno.central.test" {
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
		for _, path := range []string{"/admin/shops", "/admin/modules", "/admin/updates"} {
			request(host, path, nil, 404)
		}
		koalaStatus := 404
		if host == "secondo.test" {
			koalaStatus = 200
		}
		request(host, "/admin/settings/koala", nil, koalaStatus)
		request(host, "/admin/catalog/import/koala", nil, koalaStatus)
		request(host, "/products", nil, 200)
	}
	if _, _, err := n.Create(ctx, shops.Store{Domain: "secondo.test"}, nil); !errors.Is(err, shops.ErrTaken) {
		t.Fatal("dominio duplicato")
	}
	const assisted = "assistito.test"
	data["domain"] = assisted
	data["modules"] = []string{"koala-import", "product-configurator"}
	data["assisted"] = true
	data["owner_name"] = "Mario Rossi"
	data["primary"] = "en"
	data["bilingual"] = true
	data["demo"] = true
	var start struct {
		Store                 shops.Store
		InitialPassword, Code string
	}
	check(json.Unmarshal([]byte(request("central.test", "/admin/shops", data, 201)), &start))
	if start.Code != "" || start.Store.Status != "assisted" || len(start.InitialPassword) < 16 || start.InitialPassword == password {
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
	var configured bool
	check(tenant.QueryRow(ctx, `SELECT EXISTS(SELECT FROM store_identity WHERE name='Nuovo' AND primary_locale='en' AND english_enabled AND italian_enabled)
 AND EXISTS(SELECT FROM users WHERE name='Mario Rossi' AND email='owner@uno.test' AND admin_locale='en')
 AND EXISTS(SELECT FROM catalog_products)`).Scan(&configured))
	if !configured {
		t.Fatal("lingue, proprietario o catalogo demo mancanti")
	}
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
		if result.Email != data["email"] || result.InitialPassword != start.InitialPassword {
			t.Fatal("credenziali iniziali diverse")
		}
	}
	access("secondo.test", password, true, 422)
	access(assisted, "errata", true, 422)
	request("central.test", accessPath, map[string]any{"domain": assisted, "reference": refs["secondo.test"], "password": password, "replace": true}, 422)
	reveal(false)
	login(start.InitialPassword, 302)
	assignment := map[string]any{"domain": assisted, "reference": start.Store.Reference, "password": password, "modules": []string{"central-catalog"}}
	request("central.test", "/admin/shops/modules", assignment, 422)
	assignment["revision"] = 0
	request("central.test", "/admin/shops/modules", assignment, 200)
	request("central.test", "/admin/shops/modules", assignment, 422)
	request(assisted, "/admin/catalog/central", nil, 200)
	request(assisted, "/admin/settings/koala", nil, 200)
	request(assisted, accessPath, map[string]any{"domain": assisted, "password": start.InitialPassword}, 404)
	request(assisted, "/admin", nil, 200)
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
	n.Close()
	n, err = shops.New(ctx, env, openShop)
	check(err)
	svc.Network = n
	handler = n.Handler(app)
	if n.List(ctx)[0].Status != "assisted" {
		t.Fatal("consegna persa al riavvio")
	}
	reveal(false)
	second := issue(assisted, password, 200)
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
	jar, _ = cookiejar.New(nil)
	const chosen = "Password-scelta-dal-cliente"
	redeem := func(token string, status int) {
		request(assisted, "/admin/reset", map[string]any{"token": token, "password": chosen, "password_confirmation": chosen}, status)
	}
	redeem(first, 422)
	redeem(second, 302)
	redeem(second, 422)
	login(start.InitialPassword, 422)
	login(chosen, 302)
	request(assisted, "/admin", nil, 200)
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
	request("secondo.test", "/admin/catalog/import/koala", nil, 200)
	request("uno.central.test", "/admin/catalog/import/koala", nil, 404)
	n.Close()
	// Simulate the previous release on one shop, and a newer unknown schema on another.
	downgrade := func() {
		_, err = tenant.Exec(ctx, `DROP TABLE catalog_image_grants, catalog_central_brands, catalog_central_links; ALTER TABLE catalog_brand_colors DROP COLUMN from_central; DROP INDEX catalog_products_admin_name,catalog_products_admin_search,catalog_products_translations_name_search,catalog_variants_inactive_sku_search;
 DELETE FROM migrations WHERE migration IN ('2026_12_13_000109_admin_product_indexes','2026_12_15_000110_shared_catalog','2026_12_15_000111_catalog_image_grants','2026_12_15_000112_central_brands','2026_12_15_000113_central_colors')`)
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
	restart := func() {
		n, err = shops.New(ctx, env, openShop)
		check(err)
		svc.Network = n
		handler = n.Handler(app)
	}
	restart()
	reports := n.List(ctx)
	updated := reports[0].Database
	if updated.Added != 5 || updated.Applied != len(migrations.All) || updated.Backup == "" || updated.Failure != "" {
		t.Fatalf("upgrade: %+v", updated)
	}
	backup := filepath.Join(env.String("SHOPS_ROOT", ""), reports[0].ID, "backups", updated.Backup)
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
	if len(events) != 1 || events[0].Report.Backup != updated.Backup || events[0].Target != len(migrations.All) || len(events[0].Report.Migrations) != 5 || events[0].Report.Migrations[4] != "2026_12_15_000113_central_colors" || events[0].Report.Migrations[0] != "2026_12_13_000109_admin_product_indexes" {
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
	env = env.With(map[string]string{"APP_URL": "http://localhost:8000"})
	t.Setenv("PATH", t.TempDir())
	restart()
	if local := n.List(ctx)[0].Database; local.Added != 5 || local.Backup != "" || local.Failure != "" {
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
	if len(older.Entries) != 1 || older.Entries[0].ID >= entries.Before || older.Before != 0 {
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
	delayed := false
	n, err = shops.New(ctx, env, func(ctx context.Context, env *config.Env, first bool, report *shops.DatabaseReport) (*shops.Instance, error) {
		if !delayed {
			delayed = true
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
	env = env.With(map[string]string{"APP_URL": "http://central.test"})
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
	if !strings.Contains(change(assisted, 1, added, removeAll, keys, 422), "Koala") {
		t.Fatal("importazione attiva ignorata")
	}
	_, err = tenant.Exec(ctx, `DELETE FROM catalog_import_jobs WHERE review_key='test-active';
 WITH c AS (INSERT INTO shop_carts(guest_token,updated_at) VALUES('fixture',now()) RETURNING id)
 INSERT INTO shop_cart_items(cart_id,product_id,quantity,name,code,configuration_id) SELECT id,1,1,'test','test','config' FROM c`)
	check(err)
	if !strings.Contains(change(assisted, 1, added, removeAll, keys, 422), "carrelli") {
		t.Fatal("carrelli configurati ignorati")
	}
	_, err = tenant.Exec(ctx, "DELETE FROM shop_carts WHERE guest_token='fixture'")
	check(err)
	change(assisted, 1, added, removeAll, keys, 200)
	change(assisted, 1, nil, added, nil, 422)
	change("secondo.test", 0, added, nil, keys, 422)
	const webhook = "/api/payments/stripe/webhook"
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
	change(assisted, 3, added, nil, nil, 200)
	request(assisted, webhook, map[string]any{}, 400)
	body := request("central.test", path+"?domain="+assisted+"&reference="+refs[assisted], nil, 200)
	var changes []shops.ModuleEvent
	check(json.Unmarshal([]byte(body), &changes))
	if len(changes) != 5 || changes[0].Actor == 0 || !changes[2].CredentialsChanged || len(changes[2].Removed) != 3 {
		t.Fatal("storico moduli non coerente", changes)
	}
	var encrypted []byte
	check(db.QueryRow(ctx, "SELECT stripe_credentials FROM managed_shops WHERE domain=$1", assisted).Scan(&encrypted))
	if len(encrypted) == 0 || strings.Contains(string(encrypted)+body+request("central.test", "/admin/shops", nil, 200), keys["secret"]) {
		t.Fatal("segreti Stripe non protetti")
	}
	const deletion = "/admin/shops/deletions"
	remove := func(s shops.Store, mode string, status int) string {
		t.Helper()
		return request("central.test", deletion, map[string]any{"domain": s.Domain, "reference": s.Reference, "confirmation": s.Domain, "backup": mode, "password": password}, status)
	}
	stores := n.List(ctx)
	firstStore := stores[0]
	root := env.String("SHOPS_ROOT", "")
	private := filepath.Join(root, firstStore.ID, "media", "fixture")
	check(os.WriteFile(private, []byte("private"), 0600))
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte("shared")))
	sharedPath := filepath.Join("shared-catalog", "v1", digest[:2], digest, "original")
	check(os.MkdirAll(filepath.Dir(filepath.Join(root, sharedPath)), 0700))
	check(os.WriteFile(filepath.Join(root, sharedPath), []byte("shared"), 0600))
	_, err = tenant.Exec(ctx, `INSERT INTO catalog_central_links SELECT 1,id,'{}',now() FROM catalog_products LIMIT 1`)
	check(err)
	_, err = tenant.Exec(ctx, `INSERT INTO catalog_image_grants SELECT $1,product_id FROM catalog_central_links`, digest)
	check(err)
	remove(firstStore, "", 422)
	request("central.test", deletion, map[string]any{"domain": assisted, "reference": firstStore.Reference, "confirmation": "other.test", "backup": "none", "password": password}, 422)
	request("central.test", deletion, map[string]any{"domain": assisted, "reference": firstStore.Reference, "confirmation": assisted, "backup": "none", "password": "wrong"}, 422)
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
	check(other.Close(ctx))
	check(json.Unmarshal([]byte(remove(stores[1], "database", 200)), &result))
	files, err := os.ReadDir(filepath.Join(root, result.Backup))
	check(err)
	if len(files) != 1 || !strings.HasSuffix(files[0].Name(), ".dump") {
		t.Fatal("backup parziale errato")
	}
	remove(stores[2], "none", 200)
	files, err = os.ReadDir(filepath.Join(root, "deleted-backups"))
	check(err)
	if len(files) != 2 {
		t.Fatal("numero backup inatteso")
	}
	check(db.QueryRow(ctx, `SELECT (SELECT count(*) FROM pg_database WHERE datname ~ '^shop_[a-f0-9]{24}$') +
 (SELECT count(*) FROM pg_roles WHERE rolname ~ '^shop_[a-f0-9]{24}$') + (SELECT count(*) FROM managed_shops)`).Scan(&remnants))
	if remnants != 0 {
		t.Fatal("risorse residue dopo eliminazione")
	}
}
