package platform

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"app/internal/sharedcatalog"
	"app/mails"
	"app/support/cart"
	"app/support/catalog"
	"app/support/catalogimport"
	"app/support/checkout"
	"app/support/offerpricing"
	"app/support/storefront"
	"app/support/tenancy"
	"errors"
	"github.com/jackc/pgx/v5"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/hash"
	"go.laravel.com/mail"
)

func TestDomains(t *testing.T) {
	for _, h := range []string{"", "localhost", "a.test.", "a.test:80", "-a.test", "a..test", "a.test/path", "127.0.0.1", "*.test", "a@test.com"} {
		if _, err := domain(h); err == nil {
			t.Errorf("accepted %q", h)
		}
	}
}

func TestPlatform(t *testing.T) {
	dsn := os.Getenv("RP_PLATFORM_TEST_URL")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL cluster")
	}
	if !strings.Contains(dsn, "@127.0.0.1:") || !strings.Contains(dsn, "/retepromo_platform_test?") {
		t.Fatal("requires disposable local platform")
	}
	ctx := t.Context()
	root := t.TempDir()
	checkMode := os.Chmod(root, 0700)
	if checkMode != nil {
		t.Fatal(checkMode)
	}
	vars := map[string]string{"APP_ENV": "local", "PLATFORM_DATABASE_URL": dsn, "PLATFORM_KEY": crypt.GenerateKey(crypt.AES256GCM), "TENANT_STORAGE_ROOT": root}
	r, err := Open(config.NewEnv(vars))
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(err)
	defer r.Close()
	check(r.Init(ctx))
	check(r.Init(ctx))
	if r.checkReader(ctx, config.NewEnv(vars)) == nil {
		t.Fatal("web accepted superuser")
	}
	first, second := prepareCatalog(t, r, dsn)
	passwordWeb := rand.Text()
	_, err = r.conn.Pool().ExecContext(ctx, "CREATE ROLE platform_http LOGIN PASSWORD '"+passwordWeb+"';GRANT CONNECT ON DATABASE retepromo_platform_test TO platform_http;GRANT SELECT ON platform_stores TO platform_http")
	check(err)
	addr, err := url.Parse(dsn)
	check(err)
	addr.User = url.UserPassword("platform_http", passwordWeb)
	vars["PLATFORM_DATABASE_URL"] = addr.String()
	reader, err := Open(config.NewEnv(vars))
	check(err)
	defer reader.Close()
	check(reader.checkReader(ctx, config.NewEnv(vars)))
	reader.catalog = r.catalog
	g := &gateway{registry: reader, limit: 3, stores: map[string]*pair{}}
	defer g.sweep(context.Background(), true)
	srv := httptest.NewServer(g)
	defer srv.Close()
	get := func(host, path string) int {
		req, err := http.NewRequest("GET", srv.URL+path, nil)
		check(err)
		req.Host = host
		req.Header.Set("X-Forwarded-Host", "shop1.retepromo.test")
		res, err := srv.Client().Do(req)
		check(err)
		res.Body.Close()
		return res.StatusCode
	}
	srv.Client().CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	exercisePanel(t, r, dsn, root)
	r.modules = os.Getenv("RP_PLATFORM_TEST_MODULES")
	reader.modules = r.modules
	var stores []Store
	for i := 1; i <= 3; i++ {
		h := fmt.Sprintf("shop%d.retepromo.test", i)
		s, err := r.Create(ctx, h, dsn)
		check(err)
		again, err := r.Create(ctx, h, dsn)
		check(err)
		if again != s {
			t.Fatal("not idempotent")
		}
		if get(h, "/up") != 503 {
			t.Fatal("premature activation")
		}
		if i > 1 && r.modules != "" {
			s = enableConfigurator(t, r, s)
		}
		s, err = r.change(ctx, s, "active")
		check(err)
		stores = append(stores, s)
		values, err := r.settings(s)
		check(err)
		conn, err := pgx.Connect(ctx, values["DATABASE_URL"])
		check(err)
		check(r.syncEvents(ctx, s, false))
		_, err = conn.Exec(ctx, "DELETE FROM shop_catalog_events WHERE revision=$1", first)
		check(err)
		check(r.reconcile(ctx, s))
		check(r.reconcile(ctx, s))
		var count int
		check(conn.QueryRow(ctx, "SELECT count(*) FROM shop_catalog_events").Scan(&count))
		if count != 2 {
			t.Fatal("missing or duplicate events")
		}
		_, err = conn.Exec(ctx, "INSERT INTO shop_catalog_revisions VALUES ($1),($2)", first, second)
		check(err)
		_, err = conn.Exec(ctx, "UPDATE store_identity SET name=$1 WHERE id=1", h)
		check(err)
		_, err = conn.Exec(ctx, `INSERT INTO users (id,name,email,password,created_at,updated_at) VALUES (10,$1,'same@example.test','disabled',now(),now())`, h)
		check(err)
		conn.Close(ctx)
		check(os.WriteFile(filepath.Join(values["CATALOG_MEDIA_ROOT"], "identity"), []byte(h), 0600))
		if code := get(h, "/up"); code != 200 {
			if p := g.stores[s.ID]; p != nil {
				t.Log(p.err)
			}
			t.Fatalf("health %d", code)
		}
	}
	if get("unknown.retepromo.test", "/up") != 404 {
		t.Fatal("unregistered store served")
	}
	a, b := stores[0], stores[1]
	var version string
	verify := func(s Store) {
		req, err := http.NewRequest("GET", srv.URL+"/", nil)
		check(err)
		req.Host = s.Domain
		req.Header.Set("X-Inertia", "true")
		req.Header.Set("X-Inertia-Version", version)
		res, err := srv.Client().Do(req)
		check(err)
		if res.StatusCode == 409 {
			res.Body.Close()
			version = res.Header.Get("X-Inertia-Version")
			req.Header.Set("X-Inertia-Version", version)
			res, err = srv.Client().Do(req)
			check(err)
		}
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		check(err)
		if res.StatusCode != 200 || !strings.Contains(string(body), s.Domain) || strings.Contains(string(body), "10.12340") {
			t.Errorf("identity %s %d %.150s", s.Domain, res.StatusCode, body)
		}
		values, err := r.settings(s)
		check(err)
		data, err := os.ReadFile(filepath.Join(values["CATALOG_MEDIA_ROOT"], "identity"))
		check(err)
		if string(data) != s.Domain {
			t.Fatal("media mismatch")
		}
		conn, err := pgx.Connect(ctx, values["DATABASE_URL"])
		check(err)
		defer conn.Close(ctx)
		var name string
		check(conn.QueryRow(ctx, "SELECT name FROM users WHERE id=10 AND email='same@example.test'").Scan(&name))
		if name != s.Domain {
			t.Fatal("user mismatch")
		}
	}
	for _, s := range stores {
		verify(s)
	}
	aSettings, err := r.settings(a)
	check(err)
	mailStore := mails.NewSMTPStore(config.NewEnv(aSettings))
	if err := mailStore.Transport("log").Send(g.stores[a.ID].admin.Context(ctx), &mail.Email{}); !errors.Is(err, mails.ErrSMTPInactive) {
		t.Fatal("unconfigured mail did not fail closed")
	}
	password := "ShopA-test-login-1!"
	digest, err := hash.Make(g.stores[a.ID].admin.Context(ctx), password)
	check(err)
	for _, s := range stores {
		settings, err := r.settings(s)
		check(err)
		conn, err := pgx.Connect(ctx, settings["DATABASE_URL"])
		check(err)
		_, err = conn.Exec(ctx, "UPDATE users SET is_admin=true,admin_role_id=1,password=$1 WHERE id=10", digest)
		check(err)
		conn.Close(ctx)
	}
	exerciseIsolation(t, g, srv, stores)
	req, err := http.NewRequest("POST", srv.URL+"/admin/login", strings.NewReader(url.Values{"email": {"same@example.test"}, "password": {password}}.Encode()))
	check(err)
	req.Host = a.Domain
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("Origin", "http://"+a.Domain)
	login, err := srv.Client().Do(req)
	check(err)
	login.Body.Close()
	if !strings.HasSuffix(login.Header.Get("Location"), "/admin") {
		t.Fatalf("login %d %q", login.StatusCode, login.Header.Get("Location"))
	}
	for _, s := range stores {
		req, err := http.NewRequest("GET", srv.URL+"/admin", nil)
		check(err)
		req.Host = s.Domain
		for _, c := range login.Cookies() {
			if c.Domain != "" {
				t.Fatal("shared cookie")
			}
			req.AddCookie(c)
		}
		req.Header.Set("X-Inertia", "true")
		req.Header.Set("X-Inertia-Version", version)
		res, err := srv.Client().Do(req)
		check(err)
		res.Body.Close()
		if s == a && res.StatusCode != 200 || s != a && !strings.HasSuffix(res.Header.Get("Location"), "/admin/login") {
			t.Fatalf("admin replay %s %d", s.Domain, res.StatusCode)
		}
	}
	for _, authorized := range []bool{false, true} {
		req, err := http.NewRequest("GET", srv.URL+"/admin/catalog/suppliers?supplier=supplier&brand=7&q=maglia&category=Sport", nil)
		check(err)
		req.Host = a.Domain
		req.Header.Set("X-Inertia", "true")
		req.Header.Set("X-Inertia-Version", version)
		if authorized {
			for _, c := range login.Cookies() {
				req.AddCookie(c)
			}
		}
		res, err := srv.Client().Do(req)
		check(err)
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		check(err)
		if authorized && (res.StatusCode != 200 || !strings.Contains(string(body), "10.12340")) {
			t.Fatalf("catalog status %d %.150s", res.StatusCode, body)
		}
		if !authorized && (res.StatusCode == 200 || strings.Contains(string(body), "10.12340")) {
			t.Fatal("supplier pricing available without login")
		}
	}
	payload := fmt.Sprintf(`{"supplier":"supplier","version":0,"revision":%d,"automatic":false,"confirm":true,"changes":[{"id":99,"enabled":true,"excluded":[74]}]}`, second)
	req, err = http.NewRequest("PUT", srv.URL+"/admin/catalog/suppliers", strings.NewReader(payload))
	check(err)
	req.Host = a.Domain
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("Origin", "http://"+a.Domain)
	for _, c := range login.Cookies() {
		req.AddCookie(c)
	}
	save, err := srv.Client().Do(req)
	check(err)
	output, err := io.ReadAll(save.Body)
	save.Body.Close()
	check(err)
	if save.StatusCode != 302 && save.StatusCode != 303 {
		t.Fatalf("save %d %.240s", save.StatusCode, output)
	}
	for _, shop := range stores {
		settings, err := r.settings(shop)
		check(err)
		conn, err := pgx.Connect(ctx, settings["DATABASE_URL"])
		check(err)
		var count int
		check(conn.QueryRow(ctx, `SELECT count(*) FROM shop_offers o JOIN catalog_products p ON o.product_id=p.id JOIN catalog_variants v ON p.id=v.product_id WHERE o.enabled AND p.status='draft' AND NOT v.active AND p.description='' AND p.price_cents=0`).Scan(&count))
		conn.Close(ctx)
		if (shop == a && count != 1) || (shop != a && count != 0) {
			t.Fatalf("selection %s %d", shop.Domain, count)
		}
	}
	bSettings, err := r.settings(b)
	check(err)
	bConn, err := pgx.Connect(ctx, bSettings["DATABASE_URL"])
	check(err)
	_, err = bConn.Exec(ctx, "INSERT INTO shop_suppliers(supplier,automatic) VALUES('supplier',true)")
	check(err)
	for range 2 {
		for _, store := range stores {
			_, err = r.command(ctx, []string{"tenant:reconcile", store.ID}, "", "")
			check(err)
		}
	}
	thirdSettings, err := r.settings(stores[2])
	check(err)
	third, err := pgx.Connect(ctx, thirdSettings["DATABASE_URL"])
	check(err)
	_, err = third.Exec(ctx, "INSERT INTO shop_suppliers(supplier,automatic) VALUES('supplier',true)")
	check(err)
	_, err = third.Exec(ctx, `INSERT INTO catalog_products(name,model,slug,price_cents,stock,status,tax_class_id,created_at,updated_at) VALUES('Articolo privato','OWN-3','own-3',1575,7,'published',(SELECT min(id) FROM catalog_tax_classes WHERE active),now(),now())`)
	check(err)
	third.Close(ctx)
	if get(stores[2].Domain, "/products/own-3") != 200 || get(a.Domain, "/products/own-3") != 404 || get(b.Domain, "/products/own-3") != 404 {
		t.Fatal("private product visibility")
	}
	_, err = r.command(ctx, []string{"tenant:reconcile", stores[2].ID}, "", "")
	check(err)
	for index, shop := range stores {
		settings, err := r.settings(shop)
		check(err)
		conn, err := pgx.Connect(ctx, settings["DATABASE_URL"])
		check(err)
		adminCtx := tenancy.WithStore(g.stores[shop.ID].admin.Context(ctx), tenancy.TenantContext{ID: shop.ID, Origin: settings["APP_URL"]})
		if index == 0 {
			adminCtx = sharedcatalog.WithReader(adminCtx, r.catalog)
			supplier, _, err := catalogimport.Selection(adminCtx, "supplier", []int64{99})
			check(err)
			var disabled bool
			check(conn.QueryRow(ctx, `SELECT NOT active FROM catalog_variants v JOIN shop_offer_variants l ON l.variant_id=v.id WHERE l.original_id=74`).Scan(&disabled))
			if !disabled {
				t.Fatal("excluded variant restored by synchronization")
			}
			check(catalogimport.SelectOffers(adminCtx, "supplier", second, supplier.Version, false, []catalogimport.Change{{ID: 99, Enabled: true, Hidden: []string{"cover"}}}))
			supplier, offers, e := catalogimport.Selection(adminCtx, "supplier", []int64{99})
			check(e)
			if len(offers) != 1 || offers[0].ProductID == nil || len(offers[0].Hidden.V) != 1 {
				t.Fatal("scelta immagini")
			}
			pid := *offers[0].ProductID
			content, e := storefront.SharedProducts(adminCtx, []int64{pid}, "it")
			check(e)
			if content[pid].Image != "" || len(content[pid].Gallery) == 0 {
				t.Fatal("immagini condivise")
			}
			check(catalogimport.SelectOffers(adminCtx, "supplier", second, supplier.Version, false, []catalogimport.Change{{ID: 99, Enabled: true, Hidden: []string{}}}))
		}
		_, err = conn.Exec(ctx, "UPDATE catalog_tax_settings SET price_mode='exclusive'")
		check(err)
		amounts := []string{"9", "15", "17"}
		rules := []offerpricing.Rule{{Scope: "store", Method: "fixed", Steps: []offerpricing.Step{{Minimum: 1, Amount: amounts[index]}, {Minimum: 10, Amount: "12.30"}}}}
		if index == 2 {
			rules[0].Method = "discount"
			rules[0].Steps = []offerpricing.Step{{Minimum: 1, Amount: "15"}, {Minimum: 10, Amount: "38.5"}}
		}
		if index == 0 {
			request, err := http.NewRequest("PUT", srv.URL+"/admin/catalog/suppliers/prices", strings.NewReader(`{"supplier":"supplier","version":0,"automatic":true,"confirm":true,"prices":[{"scope":"store","target":"","method":"fixed","steps":[{"minimum":1,"amount":"9"},{"minimum":10,"amount":"12.30"}]}]}`))
			check(err)
			request.Host = shop.Domain
			request.Header = req.Header.Clone()
			res, err := srv.Client().Do(request)
			check(err)
			data, _ := io.ReadAll(res.Body)
			res.Body.Close()
			if res.StatusCode != 302 && res.StatusCode != 303 {
				t.Fatalf("prices %d %.200s", res.StatusCode, data)
			}
		} else {
			check(offerpricing.Save(adminCtx, 0, "supplier", index == 1, rules))
		}
		if offerpricing.Save(adminCtx, 0, "supplier", true, rules) == nil {
			t.Fatal("stale edit accepted")
		}
		_, err = r.command(ctx, []string{"tenant:reconcile", shop.ID}, "", "")
		check(err)
		var key offerpricing.Key
		var price int64
		check(conn.QueryRow(ctx, `SELECT v.product_id,v.id,v.price_cents FROM catalog_variants v JOIN shop_offers o ON o.product_id=v.product_id WHERE o.original_id=99 ORDER BY v.id`).Scan(&key.ProductID, &key.VariantID, &price))
		proposals, err := offerpricing.Proposals(adminCtx, []int64{key.ProductID})
		check(err)
		if len(proposals) != 2 || proposals[0].State != []string{"below", "applied", "review"}[index] {
			t.Fatalf("store %d proposals %+v", index, proposals)
		}
		if index != 1 {
			if price != 0 || offerpricing.Approve(adminCtx, key, "stale", true) == nil {
				t.Fatal("price applied prematurely")
			}
			if index == 0 && offerpricing.Approve(adminCtx, key, proposals[0].Signature, false) == nil {
				t.Fatal("below cost without consent")
			}
			for _, proposal := range proposals {
				check(offerpricing.Approve(adminCtx, offerpricing.Key{ProductID: key.ProductID, VariantID: proposal.VariantID}, proposal.Signature, index == 0))
			}
		}
		check(conn.QueryRow(ctx, "SELECT price_cents FROM catalog_variants WHERE id=$1", key.VariantID).Scan(&price))
		schedules, err := offerpricing.Load(adminCtx, []int64{key.ProductID})
		check(err)
		if price != []int64{900, 1500, 1700}[index] || schedules.Price(key.ProductID, key.VariantID, 10, price) != 1230 {
			t.Fatalf("store %d retail %d %+v", index, price, schedules)
		}
		display := fmt.Sprintf("Maglia locale %d", index)
		var slug string
		check(conn.QueryRow(ctx, `UPDATE catalog_products SET name=$1,status='published',tax_class_id=(SELECT min(id) FROM catalog_tax_classes WHERE active) WHERE id IN (SELECT product_id FROM shop_offers WHERE original_id=99) RETURNING slug`, display).Scan(&slug))
		_, err = conn.Exec(ctx, "UPDATE store_identity SET indexing_enabled=true")
		check(err)
		exerciseVariant(t, srv, conn, shop, slug, key, r.modules, version)
		conn.Close(ctx)
		if catalog.CheckOfferEdit(adminCtx, key.ProductID, true, true, true, 0) == nil {
			t.Fatal("supplier stock overridden")
		}
		quote, err := cart.QuoteItems(adminCtx, []cart.Item{{ProductID: key.ProductID, VariantID: key.VariantID, Quantity: 10}}, "IT", cart.QuoteTerms{})
		check(err)
		if len(quote.Lines) != 1 || quote.Lines[0].StockManaged || quote.Lines[0].UnitCents != 1230 || quote.Lines[0].Totals == nil || quote.Lines[0].Totals.Net != 12300 {
			t.Fatalf("quantity quote %+v", quote.Lines)
		}
		needs, err := checkout.NeedsConfirmation(adminCtx, quote.Lines)
		check(err)
		if !needs {
			t.Fatal("supplier checkout without confirmation")
		}
		preview, err := http.NewRequest("GET", fmt.Sprintf("%s/products/%s/price?quantity=10&country=IT&variant_id=%d", srv.URL, slug, key.VariantID), nil)
		check(err)
		preview.Host = shop.Domain
		result, err := srv.Client().Do(preview)
		check(err)
		data, err := io.ReadAll(result.Body)
		result.Body.Close()
		check(err)
		if result.StatusCode != 200 || !strings.Contains(string(data), `"net":1230`) {
			t.Fatalf("preview %d %.150s", result.StatusCode, data)
		}
		for _, path := range []string{"/products/" + slug, "/products", "/sitemap-products.xml"} {
			request, err := http.NewRequest("GET", srv.URL+path, nil)
			check(err)
			request.Host = shop.Domain
			sitemap := strings.Contains(path, "sitemap")
			if !sitemap {
				request.Header.Set("X-Inertia", "true")
				request.Header.Set("X-Inertia-Version", version)
			}
			response, err := srv.Client().Do(request)
			check(err)
			raw, err := io.ReadAll(response.Body)
			response.Body.Close()
			check(err)
			body := string(raw)
			if path == "/products/"+slug && (!strings.Contains(body, `"supplierAvailability":{`) || !strings.Contains(body, " UTC") || !strings.Contains(body, fmt.Sprintf(`"%d":10`, key.VariantID))) {
				t.Fatal("missing dated supplier availability")
			}
			if response.StatusCode != 200 || strings.Contains(body, "10.12340") || strings.Contains(body, "11.50") || (!sitemap && (!strings.Contains(body, display) || !strings.Contains(body, "/supplier-media/"))) || (sitemap && !strings.Contains(body, slug)) {
				t.Fatalf("shared %s %d %.190s", path, response.StatusCode, body)
			}
		}
	}
	if b.Configurator {
		checkPrivateArtwork(t, srv, stores[1:], password)
	}
	var frozen string
	check(bConn.QueryRow(ctx, `SELECT snapshot::text FROM shop_orders WHERE id=1`).Scan(&frozen))
	var active int
	check(bConn.QueryRow(ctx, "SELECT count(*) FROM shop_offers o JOIN catalog_variants v USING(product_id) WHERE o.enabled AND v.active").Scan(&active))
	bConn.Close(ctx)
	if active != 2 {
		t.Fatal("automatic assortment not applied exactly once")
	}
	exerciseCentral(t, r, dsn)
	for index, shop := range stores {
		settings, e := r.settings(shop)
		check(e)
		adminCtx := sharedcatalog.WithReader(tenancy.WithStore(g.stores[shop.ID].admin.Context(ctx), tenancy.TenantContext{ID: shop.ID, Origin: settings["APP_URL"]}), r.catalog)
		if index == 0 {
			for range 2 {
				check(catalogimport.ImportTerms(adminCtx, "sample", "categories", 0))
				check(catalogimport.ImportTerms(adminCtx, "sample", "brands", 7))
			}
			check(catalogimport.ImportTerms(adminCtx, "sample", "colors", 7))
		}
		conn, e := pgx.Connect(ctx, settings["DATABASE_URL"])
		check(e)
		var n int
		check(conn.QueryRow(ctx, "SELECT count(*) FROM catalog_categories c JOIN catalog_categories p ON p.id=c.parent_id WHERE c.name='Figlia' AND p.name='Radice'").Scan(&n))
		if (index == 0 && n != 1) || (index != 0 && n != 0) {
			t.Fatal("isolamento categorie")
		}
		conn.Close(ctx)
	}
	extendCatalog(t, dsn)
	check(r.syncStores(ctx, 3))
	latest, err := r.catalog.Latest(ctx, "supplier")
	check(err)
	for i, shop := range stores {
		_, err = r.command(ctx, []string{"tenant:reconcile", shop.ID}, "", "")
		check(err)
		settings, e := r.settings(shop)
		check(e)
		tenant, e := pgx.Connect(ctx, settings["DATABASE_URL"])
		check(e)
		var localName, sharedName string
		var synced int64
		var drafts int
		check(tenant.QueryRow(ctx, `SELECT p.name,o.inherited_name,o.revision FROM shop_offers o JOIN catalog_products p ON p.id=o.product_id WHERE o.original_id=99`).Scan(&localName, &sharedName, &synced))
		check(tenant.QueryRow(ctx, "SELECT count(*) FROM shop_offers WHERE original_id>4000000000000 AND enabled AND NOT retired").Scan(&drafts))
		tenant.Close(ctx)
		if synced != latest || sharedName != "Nuova maglia" || localName != fmt.Sprintf("Maglia locale %d", i) || drafts != 0 {
			t.Fatalf("propagazione negozio %d: rev %d/%d, centrale %q locale %q bozze %d", i, synced, latest, sharedName, localName, drafts)
		}
	}
	updated, err := pgx.Connect(ctx, bSettings["DATABASE_URL"])
	check(err)
	var preserved string
	var variants int
	check(updated.QueryRow(ctx, `SELECT p.name,count(*) FROM catalog_products p JOIN catalog_variants v ON p.id=v.product_id JOIN shop_offers o ON o.product_id=p.id WHERE o.original_id=99 GROUP BY p.name`).Scan(&preserved, &variants))
	var held bool
	check(updated.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM shop_selling_prices s JOIN catalog_products p ON p.id=s.product_id WHERE s.blocked AND s.state='below' AND p.status='draft')`).Scan(&held))
	if !held {
		t.Fatal("unapproved sale after supplier cost increase")
	}
	var currentSnapshot string
	check(updated.QueryRow(ctx, `SELECT snapshot::text FROM shop_orders WHERE id=1`).Scan(&currentSnapshot))
	if currentSnapshot != frozen {
		t.Fatal("catalog update changed order history")
	}
	updated.Close(ctx)
	if preserved != "Maglia locale 1" || variants != 3 {
		t.Fatalf("update %s %d", preserved, variants)
	}
	valuesA, err := r.settings(a)
	check(err)
	local, err := pgx.Connect(ctx, valuesA["DATABASE_URL"])
	check(err)
	var productID int64
	check(local.QueryRow(ctx, "SELECT product_id FROM shop_offers WHERE original_id=99").Scan(&productID))
	_, err = local.Exec(ctx, "UPDATE catalog_products SET name='Personalizzato' WHERE id=$1", productID)
	check(err)
	for _, field := range []string{"name", "detach"} {
		var version, productVersion int64
		check(local.QueryRow(ctx, "SELECT version FROM shop_suppliers WHERE supplier='supplier'").Scan(&version))
		check(local.QueryRow(ctx, "SELECT revision FROM catalog_products WHERE id=$1", productID).Scan(&productVersion))
		body := fmt.Sprintf(`{"supplier":"supplier","version":%d,"original":99,"product":%d,"product_version":%d,"field":%q,"confirm":true}`, version, productID, productVersion, field)
		change, err := http.NewRequest("PUT", srv.URL+"/admin/catalog/suppliers", strings.NewReader(body))
		check(err)
		change.Host = a.Domain
		change.Header = req.Header.Clone()
		res, err := srv.Client().Do(change)
		check(err)
		data, err := io.ReadAll(res.Body)
		res.Body.Close()
		check(err)
		if res.StatusCode != 302 && res.StatusCode != 303 {
			t.Fatalf("%s %d %.150s", field, res.StatusCode, data)
		}
		var name string
		check(local.QueryRow(ctx, "SELECT name FROM catalog_products WHERE id=$1", productID).Scan(&name))
		if name != "Nuova maglia" {
			t.Fatal("restore name failed")
		}
	}
	var detached bool
	check(local.QueryRow(ctx, "SELECT media_id IS NOT NULL AND NOT EXISTS(SELECT FROM shop_offers WHERE product_id=$1) FROM catalog_products WHERE id=$1", productID).Scan(&detached))
	local.Close(ctx)
	if !detached {
		t.Fatal("detached product did not retain media")
	}
	check(err)
	for _, other := range []string{b.Database, "retepromo_platform_test"} {
		cross, err := pgx.Connect(ctx, strings.Replace(valuesA["DATABASE_URL"], "/"+a.Database+"?", "/"+other+"?", 1))
		if err == nil {
			cross.Close(ctx)
			t.Fatal("cross-database access")
		}
	}
	check(r.runStore(ctx, b, "tenant:work"))
	lease := g.acquire(ctx, a)

	a, err = r.change(ctx, a, "maintenance")
	check(err)
	if get(a.Domain, "/up") != 503 || get(b.Domain, "/up") != 200 {
		t.Fatal("maintenance")
	}
	g.sweep(ctx, false)
	if _, err := r.lease(ctx, a, true); err == nil {
		t.Fatal("recovery while busy")
	}
	g.release(lease)
	g.sweep(ctx, false)
	if len(g.stores) != 2 {
		t.Fatal("eviction")
	}

	bin := os.Getenv("RP_RECOVERY_BIN")
	dir := filepath.Join(t.TempDir(), "copy")
	_, err = r.command(ctx, []string{"tenant:backup", a.ID, dir}, dsn, bin)
	check(err)
	values, err := r.settings(a)
	check(err)
	check(os.WriteFile(filepath.Join(values["CATALOG_MEDIA_ROOT"], "identity"), []byte("lost"), 0600))
	if _, err = r.recoverStore(ctx, b, "tenant:restore", dir, dsn, bin); err == nil {
		t.Fatal("cross restore")
	}
	_, err = r.conn.Pool().ExecContext(ctx, "UPDATE platform_backup_revisions SET revision=$2 WHERE store_id=$1 AND revision=$3", a.ID, latest+1000, second)
	check(err)
	if _, err = r.command(ctx, []string{"tenant:restore", a.ID, dir}, dsn, bin); err == nil {
		t.Fatal("missing catalog revision accepted")
	}
	original, err := r.ByID(ctx, a.ID)
	check(err)
	if original != a {
		t.Fatal("changed live database before checking references")
	}
	_, err = r.conn.Pool().ExecContext(ctx, "UPDATE platform_backup_revisions SET revision=$2 WHERE store_id=$1 AND revision=$3", a.ID, second, latest+1000)
	check(err)
	result, err := r.command(ctx, []string{"tenant:restore", a.ID, dir}, dsn, bin)
	check(err)
	restored := result.(Store)
	if restored.Database == a.Database || restored.State != "maintenance" {
		t.Fatal("restore target")
	}
	if get(b.Domain, "/up") != 200 {
		t.Fatal("other store offline")
	}
	restored, err = r.change(ctx, restored, "active")
	check(err)
	verify(restored)
	replay, err := http.NewRequest("GET", srv.URL+"/admin", nil)
	check(err)
	replay.Host = restored.Domain
	for _, c := range login.Cookies() {
		replay.AddCookie(c)
	}
	after, err := srv.Client().Do(replay)
	check(err)
	after.Body.Close()
	if !strings.HasSuffix(after.Header.Get("Location"), "/admin/login") {
		t.Fatal("restored session still active")
	}
	verify(b)
	if get(b.Domain, "/admin/modules") != 404 {
		t.Fatal("machine operations exposed")
	}
	suspended, err := r.change(ctx, b, "suspended")
	check(err)
	if get(b.Domain, "/up") != 403 || r.runStore(ctx, suspended, "tenant:work") == nil || r.runStore(ctx, b, "tenant:work") == nil {
		t.Fatal("suspended store available")
	}
	g.sweep(ctx, true)
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Go(func() {
			host := restored.Domain
			if i%2 == 0 {
				host = stores[2].Domain
			}
			req, err := http.NewRequest("GET", srv.URL+"/up", nil)
			if err != nil {
				t.Error(err)
				return
			}
			req.Host = host
			res, err := srv.Client().Do(req)
			if err != nil {
				t.Error(err)
				return
			}
			res.Body.Close()
			if res.StatusCode != 200 {
				t.Errorf("concurrent status %d", res.StatusCode)
			}
		})
	}
	wg.Wait()
	g.mu.Lock()
	for _, p := range g.stores {
		p.last = time.Now().Add(-6 * time.Minute)
	}
	g.mu.Unlock()
	g.sweep(ctx, false)
	if len(g.stores) != 0 {
		t.Fatal("idle pools not released")
	}
	exerciseSales(t, r, dsn, vars)
}
