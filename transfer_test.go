package main

import (
	"app/internal/shopmodules"
	"app/internal/shops"
	"app/support/media"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"image"
	"image/png"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestTransferNodes(t *testing.T) {
	if os.Getenv("NETWORK_TARGET_URL") == "" {
		t.Skip("scripts/test-transfer.sh")
	}
	ctx := context.Background()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	load := moveLoad{make(chan struct{}, loadCount), make(chan struct{})}
	var roots []string
	var configs []*config.Env
	start := func(side string) *shops.Network {
		dsn := os.Getenv("NETWORK_" + side + "_URL")
		u, e := url.Parse(dsn)
		check(e)
		pw, _ := u.User.Password()
		if u.Hostname() != "127.0.0.1" || u.Path != "/shop_network_test" || len(pw) != 48 || strings.Trim(pw, "abcdef0123456789") != "" {
			t.Fatal("cluster temporaneo richiesto")
		}
		db, e := pgx.Connect(ctx, dsn)
		check(e)
		defer db.Close(ctx)
		_, e = db.Exec(ctx, "CREATE ROLE move_provision LOGIN CREATEDB CREATEROLE PASSWORD '"+pw+"'; GRANT CREATE ON SCHEMA public TO move_provision")
		check(e)
		u.User = url.UserPassword("move_provision", pw)
		root := t.TempDir() + "/private"
		roots = append(roots, root)
		env := config.NewEnv(map[string]string{"APP_ENV": "production", "APP_URL": "http://central.test", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "DATABASE_URL": dsn, "SHOPS_PROVISION_URL": u.String(), "SHOPS_KEY": crypt.GenerateKey(crypt.AES256CBC), "SHOPS_ROOT": root, "SHOP_MODULE_ROOT": os.Getenv("NETWORK_" + side + "_MODULES"), "SHOPS_ISOLATION": os.Getenv("NETWORK_TEST_ISOLATION"), "RELEASE_PROXY_CONFIG": "test"})
		n, e := shops.New(ctx, env, load.open)
		check(e)
		configs = append(configs, env)
		return n
	}
	a := start("SOURCE")
	var b *shops.Network
	defer func() {
		if a != nil {
			a.Close()
		}
		if b != nil {
			b.Close()
		}
	}()
	s, _, e := a.Create(ctx, shops.Store{Domain: "transfer.test", Name: "Prova", Email: "info@transfer.test"}, nil)
	check(e)
	s, e = a.ChangeModules(ctx, s.Domain, s.Reference, shops.ModuleChange{Revision: &s.Revision, Actor: 1, Add: []string{shopmodules.Stripe, shopmodules.PayPal}, Stripe: &shopmodules.TenantStripe{Account: "acct_transfer", Secret: "sk_test_fixture", Webhook: "whsec_fixture"}})
	check(e)
	for _, hours := range []int{24, 168} {
		rows, e := a.Samples(ctx, "local", hours)
		check(e)
		if len(rows) != map[int]int{24: 96, 168: 168}[hours] || rows[0].Disk != nil || (rows[len(rows)-1].Disk == nil && rows[len(rows)-2].Disk == nil) {
			t.Fatal("serie temporale", hours)
		}
	}
	if _, e := a.Samples(ctx, "local", 36); e == nil {
		t.Fatal("intervallo non ammesso")
	}
	check(a.ConfigureAgents(""))
	check(a.ConfigureGateway("", "", ""))
	solo, err := a.Directory(ctx)
	check(err)
	if a.FleetEnabled() || len(solo) != 1 || solo[0].Stale || solo[0].Node != "local" || readiness(a, s.Domain) != 200 {
		t.Fatal("avvio su una sola VPS")
	}
	if suggestion, err := a.Suggest(ctx); err != nil || suggestion != nil {
		t.Fatal("proposta con nodo unico")
	}
	closeA, e := a.Local().ListenAgent(ctx)
	check(e)
	defer func() {
		if closeA != nil {
			closeA()
		}
	}()
	source := shops.Remote{Socket: filepath.Join(roots[0], "control.sock")}
	probe, err := source.Call(ctx, shops.Command{Action: "status"}, nil, nil)
	check(err)
	if len(probe.Inventory) != 1 || probe.Inventory[0].Domain != s.Domain || probe.ConnectionLimit < 1 {
		t.Fatal("sonda locale senza peer")
	}
	t.Log("avvio autonomo, inventario locale e readiness verificati prima di aprire il secondo nodo")
	b = start("TARGET")
	const op = "transfer-test-001"
	check(os.WriteFile(filepath.Join(roots[0], s.ID, "media", "fixture"), []byte("test"), 0600))
	check(a.Local().Hold(ctx, s.Domain, s.Reference, op, 1))
	if nodes, e := a.Nodes(ctx); e != nil || len(nodes) != 1 || !nodes[0].Online {
		t.Fatal("nodo locale", e)
	}
	closeB, e := b.Local().ListenAgent(ctx)
	check(e)
	defer func() {
		if closeB != nil {
			closeB()
		}
	}()
	target := shops.Remote{Socket: filepath.Join(roots[1], "control.sock")}
	var data bytes.Buffer
	res, e := source.Call(ctx, shops.Command{Action: "export", Domain: s.Domain, Operation: op}, nil, &data)
	check(e)
	bad := res.Ticket
	bad.Transport = strings.Repeat("a", 32)
	if b.Local().Stage(ctx, bad, 1) == nil {
		t.Fatal("ticket errato")
	}
	_, e = target.Call(ctx, shops.Command{Action: "stage", Ticket: res.Ticket, Actor: 1}, &data, nil)
	check(e)
	if b.Local().Stage(ctx, bad, 1) == nil {
		t.Fatal("firma errata")
	}
	if b.Panel()[0].Status != "unavailable" || b.Restart(ctx, s.Domain, b.Panel()[0].Reference) == nil {
		t.Fatal("avvio anticipato")
	}
	check(a.Local().Seal(ctx, s.Domain, op))
	if a.Local().Release(ctx, s.Domain, op) == nil {
		t.Fatal("origine riattivata")
	}
	check(b.Local().Release(ctx, s.Domain, op))
	if b.Panel()[0].Generation != 2 || b.Panel()[0].Status == "unavailable" || a.Panel()[0].Status != "unavailable" {
		t.Fatal("assegnazione errata")
	}
	if moved := b.Panel()[0]; !moved.StripeConfigured || moved.StripeUnavailable || moved.PayPalConfigured || !slices.Contains(moved.Modules, shopmodules.PayPal) {
		t.Fatal("collegamento o assegnazione persi nel trasferimento")
	}
	if _, err := target.Call(ctx, shops.Command{Action: "payment-free", Operation: shopmodules.Stripe, Domain: "other.test", Reference: shopmodules.Digest([]byte("acct_transfer"))}, nil, nil); err == nil {
		t.Fatal("conto già usato accettato da altro nodo")
	}
	raw, e := os.ReadFile(filepath.Join(roots[1], s.ID, "media", "fixture"))
	check(e)
	if string(raw) != "test" {
		t.Fatal("media")
	}

	transferSSH(t, target.Socket)
	target = shops.Remote{Alias: "second"}
	check(a.MonitorAgents(map[string]shops.Remote{"second": target}))
	router := &testRouter{}
	a.UseRouter(router)
	until := time.Now().Add(10 * time.Second)
	for {
		nodes, e := a.Nodes(ctx)
		check(e)
		if len(nodes) == 2 {
			break
		}
		if time.Now().After(until) {
			t.Fatal("sonda")
		}
		time.Sleep(50 * time.Millisecond)
	}
	check(a.SetNode(ctx, "second", "draining", 1899))
	if _, e = a.Choose(ctx, "other.test", "second", nil); e == nil {
		t.Fatal("nodo in svuotamento scelto")
	}
	check(a.SetNode(ctx, "second", "active", 1899))
	modules := []string{"product-configurator", "central-catalog"}
	result, e := a.Place(ctx, shops.Store{Domain: "other.test", Name: "Altro", Modules: modules, Email: "info@other.test"}, "local", nil, 1)
	check(e)
	if result.Code == "" || result.Store.NodeID != "local" {
		t.Fatal("creazione")
	}
	var tenantID string
	for _, store := range a.Panel() {
		if store.Domain == "other.test" {
			tenantID = store.ID
		}
	}
	if tenantID == "" {
		t.Fatal("negozio da popolare assente")
	}
	fixture := func(side string, seed, change bool) string {
		t.Helper()
		u, err := url.Parse(os.Getenv("NETWORK_" + side + "_URL"))
		check(err)
		u.Path = "/" + tenantID
		db, err := pgx.Connect(ctx, u.String())
		check(err)
		defer db.Close(ctx)
		root := roots[0]
		if side == "TARGET" {
			root = roots[1]
		}
		path := filepath.Join(root, tenantID, "media", "prova.png")
		var img bytes.Buffer
		check(png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 32, 32))))
		digest := fmt.Sprintf("%x", sha256.Sum256(img.Bytes()))
		archive := media.SharedArchive{Root: filepath.Join(root, "shared-catalog")}
		if seed {
			check(archive.Receive(ctx, digest, img.Bytes()))
			check(os.WriteFile(path, img.Bytes(), 0600))
			_, err = db.Exec(ctx, `INSERT INTO catalog_products(name,model,slug,status,tax_class_id,image_key,price_cents,stock)
 SELECT 'Penna '||i,'P'||i,'penna-'||i,'published',(SELECT min(id) FROM catalog_tax_classes),'/prova.png',100+i,100 FROM generate_series(1,100) i;
 INSERT INTO customers(first_name,last_name,email,password,active,created_at,updated_at)
 SELECT 'Prova','Cliente','cliente'||i||'@example.test','unused',false,now(),now() FROM generate_series(1,10) i;
 INSERT INTO shop_orders(cart_id,cart_revision,created_at,gross_cents,snapshot)
 SELECT id,1,now(),1220,jsonb_build_object('email',email,'model','P1') FROM customers;`)
			check(err)
		}
		net := a
		if side == "TARGET" {
			net = b
		}
		found := false
		for _, store := range net.Panel() {
			if store.ID == tenantID && store.Status != "unavailable" && slices.Contains(store.Modules, "central-catalog") && slices.Contains(store.Modules, "product-configurator") {
				found = true
			}
		}
		if !found {
			t.Fatal("moduli assenti", side)
		}
		if seed {
			_, err = db.Exec(ctx, "INSERT INTO catalog_central_links SELECT 1,id,'{}',now() FROM catalog_products WHERE model='P1'")
			check(err)
			_, err = db.Exec(ctx, "INSERT INTO catalog_image_grants SELECT $1,product_id FROM catalog_central_links", digest)
			check(err)
		}
		var granted bool
		check(db.QueryRow(ctx, "SELECT EXISTS(SELECT FROM catalog_image_grants JOIN catalog_central_links USING(product_id) JOIN catalog_products p ON p.id=product_id WHERE digest=$1 AND p.model='P1')", digest).Scan(&granted))
		if !granted || !archive.HasOriginal(digest) {
			t.Fatal("catalogo condiviso", side)
		}
		raw, err := os.ReadFile(path)
		check(err)
		if !bytes.Equal(raw, img.Bytes()) {
			t.Fatal("immagine alterata", side)
		}
		if change {
			_, err = db.Exec(ctx, "UPDATE catalog_products SET stock=77 WHERE model='P1'")
			check(err)
		}
		var snapshot string
		check(db.QueryRow(ctx, `select jsonb_build_array(
 (select jsonb_agg(p order by id) from catalog_products p where model not like 'load-%'),
 (select jsonb_agg(c order by id) from customers c),
 (select jsonb_agg(o order by id) from shop_orders o where cart_id<=9000))::text
 where (select count(*) from catalog_products where model not like 'load-%')=100 and (select count(*) from customers)=10 and (select count(*) from shop_orders where cart_id<=9000)=10`).Scan(&snapshot))
		return snapshot
	}
	before := fixture("SOURCE", true, false)
	router.fail.Store(true)
	check(a.ScheduleMove(ctx, shops.Move{Source: "local", Target: "second", Actor: 1, Domain: "other.test"}))
	until = time.Now().Add(35 * time.Second)
	for {
		rows, e := a.Moves(ctx)
		check(e)
		if len(rows) == 1 && rows[0].Paused && rows[0].Step == "route" && router.fail.CompareAndSwap(true, false) {
			closeA()
			closeA = nil
			a.Close()
			a = nil
			closeB()
			if _, err := target.Call(ctx, shops.Command{Action: "status"}, nil, nil); err == nil {
				t.Fatal("agente ancora disponibile")
			}
			response := httptest.NewRecorder()
			b.Handler(nil).ServeHTTP(response, httptest.NewRequest("GET", "http://transfer.test/health/ready", nil))
			if response.Code != 200 {
				t.Fatal("negozio senza centrale e agente", response.Code)
			}
			closeB, e = b.Local().ListenAgent(ctx)
			check(e)
			a, e = shops.New(ctx, configs[0], load.open)
			check(e)
			a.UseRouter(router)
			check(a.MonitorAgents(map[string]shops.Remote{"second": target}))
			closeA, e = a.Local().ListenAgent(ctx)
			check(e)
			for _, store := range a.Panel() {
				if store.Domain == rows[0].Domain && store.Status != "unavailable" {
					t.Fatal("riavvio origine")
				}
			}
			if a.Local().Release(ctx, rows[0].Domain, rows[0].ID) == nil {
				t.Fatal("origine riattivata dopo guasto")
			}
			check(a.ScheduleMove(ctx, shops.Move{ID: rows[0].ID, Actor: 1}))
			continue
		}
		if len(rows) != 1 || rows[0].Paused || time.Now().After(until) {
			t.Fatalf("trasferimento %v", rows)
		}
		if rows[0].Step == "done" {
			if rows[0].ArchiveBytes <= 0 || rows[0].EstimateMiB <= 0 || rows[0].ElapsedMS <= 0 {
				t.Fatal("metriche mancanti", rows[0])
			}
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	inventory := func(expected bool) {
		t.Helper()
		nodes, err := a.Nodes(ctx)
		check(err)
		for _, node := range nodes {
			if node.Resources.DiskMiB == 0 || node.FreeMiB <= 0 || uint64(node.FreeMiB) > node.Resources.DiskMiB {
				t.Fatal("spazio disco", node.ID)
			}
			if node.ID == "second" && slices.Contains(node.Domains, "other.test") == expected {
				return
			}
		}
		t.Fatal("inventario remoto non aggiornato al completamento")
	}
	inventory(true)
	list, err := a.Directory(ctx)
	check(err)
	found := 0
	for _, row := range list {
		if row.Domain == "other.test" {
			found++
			op := shops.Administration{Action: "check", Domain: row.Domain, Node: row.Node, Generation: row.Generation, Reference: row.Reference}
			_, err = a.Administer(ctx, op, 1)
			check(err)
			op.Action = "history"
			_, err = a.Administer(ctx, op, 1)
			check(err)
			op.Action = "storefront"
			op.Next = "maintenance"
			_, err = a.Administer(ctx, op, 1)
			check(err)
			op.Previous, op.Next = "maintenance", ""
			_, err = a.Administer(ctx, op, 1)
			check(err)
			op.Action = "restart"
			_, err = a.Administer(ctx, op, 1)
			check(err)
			op.Action = "backup"
			backup, err := a.Administer(ctx, op, 1)
			check(err)
			if backup.Code == "" {
				t.Fatal("backup mancante")
			}
			op.Action = "check"
			op.Generation--
			if _, err = a.Administer(ctx, op, 1); err == nil {
				t.Fatal("generazione superata")
			}
			op.Node = "local"
			if _, err = a.Administer(ctx, op, 1); err == nil {
				t.Fatal("nodo errato")
			}
			if row.Node != "second" || row.Stale || row.Generation != 2 || row.Reference == "" {
				t.Fatalf("inventario %+v", row)
			}
		}
	}
	if found != 1 {
		t.Fatal("dominio assente o duplicato")
	}
	if router.fail.Load() {
		t.Fatal("guasto non simulato")
	}
	if _, _, err := a.Create(ctx, shops.Store{Domain: "other.test", Name: "Duplicato", Email: "info@other.test"}, nil); err == nil {
		t.Fatal("dominio migrato riutilizzato")
	}
	var moved shops.Store
	for _, store := range b.Panel() {
		if store.Domain == "other.test" {
			moved = store
		}
	}
	if moved.ID == "" {
		t.Fatal("destinazione assente")
	}
	if fixture("TARGET", false, false) != before {
		t.Fatal("dati diversi dopo andata")
	}
	updated := fixture("TARGET", false, true)
	if updated == before {
		t.Fatal("variazione stock assente")
	}
	check(os.WriteFile(filepath.Join(roots[1], moved.ID, "media", "after"), []byte("aggiornato"), 0600))
	finish := loadRequests(b)
	for range loadCount {
		select {
		case <-load.entered:
		case <-time.After(5 * time.Second):
			t.Fatal("carico assente")
		}
	}
	startMove := time.Now()
	until = startMove.Add(35 * time.Second)
	check(a.ScheduleMove(ctx, shops.Move{Source: "second", Target: "local", Actor: 1, Domain: moved.Domain}))
	for readiness(b, moved.Domain) == 200 {
		if time.Since(startMove) > 5*time.Second {
			t.Fatal("origine ancora attiva")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if readiness(a, moved.Domain) == 200 {
		t.Fatal("destinazione attiva con richieste in corso")
	}
	blocked := httptest.NewRecorder()
	b.Handler(nil).ServeHTTP(blocked, httptest.NewRequest("POST", "http://other.test/test-load?id=99", nil))
	if blocked.Code != 503 {
		t.Fatalf("scrittura durante il fermo %d", blocked.Code)
	}
	close(load.release)
	finish(t)
	probes := 0
	for {
		rows, e := a.Moves(ctx)
		check(e)
		if readiness(b, moved.Domain) == 200 || readiness(b, "transfer.test") != 200 {
			t.Fatal("origine riattivata o vicino fermo")
		}
		probes++
		if len(rows) != 2 || rows[0].Paused || time.Now().After(until) {
			t.Fatalf("rientro %v", rows)
		}
		if rows[0].Step == "done" {
			if rows[0].ArchiveBytes <= 0 || rows[0].EstimateMiB <= 0 || rows[0].ElapsedMS <= 0 {
				t.Fatal("metriche mancanti", rows[0])
			}
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	inventory(false)
	if readiness(a, moved.Domain) != 200 {
		t.Fatal("destinazione non pronta")
	}
	t.Logf("ritorno sotto carico %v, %d controlli del vicino", time.Since(startMove), probes)
	u, err := url.Parse(os.Getenv("NETWORK_SOURCE_URL"))
	check(err)
	u.Path = "/" + tenantID
	verify, err := pgx.Connect(ctx, u.String())
	check(err)
	for i := 0; i < 2; i++ {
		if i == 1 {
			loadRequests(a)(t)
		}
		var valid bool
		check(verify.QueryRow(ctx, `SELECT
 (SELECT count(*) FROM shop_orders WHERE cart_id>9000)=$1 AND
 (SELECT count(*) FROM catalog_products WHERE model LIKE 'load-%')=$1 AND
 (SELECT count(*) FROM shop_payment_events WHERE event_id LIKE 'load-%')=$1 AND
 (SELECT count(*) FROM shop_orders o JOIN shop_payment_attempts p ON p.order_id=o.id
 JOIN shop_payment_events e ON e.attempt_id=p.id AND e.event_id=p.reference
 JOIN catalog_products c ON c.model=p.reference
 WHERE o.cart_id>9000 AND p.reference='load-'||(o.cart_id-9000)::text AND
 o.payment_status='paid' AND p.state='paid' AND p.amount_cents=o.gross_cents)=$1`, loadCount).Scan(&valid))
		if !valid {
			t.Fatal("ordine, evento o prodotto perso o duplicato", i)
		}
	}
	check(verify.Close(ctx))
	t.Logf("%d ordini, eventi e prodotti confermati prima e dopo il replay", loadCount)
	if fixture("SOURCE", false, false) != updated {
		t.Fatal("dati diversi al ritorno")
	}
	after, e := os.ReadFile(filepath.Join(roots[0], moved.ID, "media", "after"))
	check(e)
	if string(after) != "aggiornato" {
		t.Fatal("dati persi al rientro")
	}
	dsn := configs[0].String("SHOPS_PROVISION_URL")
	db, err := pgx.Connect(ctx, dsn)
	check(err)
	defer db.Close(ctx)
	var saved string
	check(db.QueryRow(ctx, "SELECT resource FROM managed_retained WHERE record->>'domain'='other.test'").Scan(&saved))
	prune := func(resource string) ([]string, error) { return shops.Retention(ctx, dsn, roots[0], 30, resource) }
	if _, err = prune(saved); err == nil {
		t.Fatal("copia recente eliminata")
	}
	_, err = db.Exec(ctx, "UPDATE managed_retained SET retained_at=now()-interval '31 days' WHERE resource=$1", saved)
	check(err)
	candidates, err := prune("")
	check(err)
	if !slices.Equal(candidates, []string{saved}) {
		t.Fatal("anteprima errata")
	}
	if _, err = os.Stat(filepath.Join(roots[0], saved)); err != nil {
		t.Fatal("anteprima distruttiva")
	}
	if _, err = prune(tenantID); err == nil {
		t.Fatal("accettato negozio attivo")
	}
	if _, err = shops.Retention(ctx, dsn, roots[1], 30, saved); err == nil {
		t.Fatal("radice errata accettata")
	}
	items, err := a.Archives(ctx, "local")
	check(err)
	if len(items) != 1 || !items[0].Eligible || items[0].Bytes <= 0 {
		t.Fatal("inventario locale", items)
	}
	remote, err := a.Archives(ctx, "second")
	check(err)
	if len(remote) != 1 || remote[0].Eligible || a.PurgeArchive(ctx, "second", "other.test", remote[0].Resource, 1) == nil {
		t.Fatal("protezione remota")
	}
	if a.PurgeArchive(ctx, "local", "other.test", remote[0].Resource, 1) == nil {
		t.Fatal("risorsa estranea")
	}
	_, err = db.Exec(ctx, "SELECT pg_advisory_lock(hashtextextended('archive:other.test',0))")
	check(err)
	if a.PurgeArchive(ctx, "local", "other.test", saved, 1) == nil {
		t.Fatal("pulizia concorrente")
	}
	_, err = db.Exec(ctx, "SELECT pg_advisory_unlock_all()")
	check(err)
	check(a.PurgeArchive(ctx, "local", "other.test", saved, 1))
	if _, err = os.Stat(filepath.Join(roots[0], saved)); !os.IsNotExist(err) {
		t.Fatal("archivio ancora presente")
	}
	var clean bool
	check(db.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM pg_database WHERE datname=$1)
 AND NOT EXISTS(SELECT FROM pg_roles WHERE rolname=$1)
 AND EXISTS(SELECT FROM managed_retained WHERE resource=$1 AND record->>'domain'='other.test' AND record ? 'purged_at' AND jsonb_typeof(record->'email') IS NULL)`, saved).Scan(&clean))
	if !clean || fixture("SOURCE", false, false) != updated {
		t.Fatal("pulizia non isolata")
	}
}

type testRouter struct{ fail atomic.Bool }

func (*testRouter) Has(string) bool                             { return true }
func (*testRouter) Check(context.Context, string, string) error { return nil }
func (r *testRouter) Switch(context.Context, string, string, string) error {
	if r.fail.Load() {
		return errors.New("reload simulato")
	}
	return nil
}

func (*testRouter) Assigned(string, string) bool { return true }
