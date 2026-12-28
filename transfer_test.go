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
	load := moveLoad{entered: make(chan struct{}, loadCount), release: make(chan struct{})}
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
		entries, e := shopmodules.Load(env.String("SHOP_MODULE_ROOT"))
		check(e)
		for _, entry := range entries {
			if entry.ID == shopmodules.Assistant {
				client, err := shopmodules.NewAIClient(env.String("SHOP_MODULE_ROOT"), entry)
				check(err)
				n.SearchClient = func(context.Context) *shopmodules.AIClient { return client }
			}
		}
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
	s, e = a.ChangeModules(ctx, s.Domain, s.Reference, shops.ModuleChange{Revision: &s.Revision, Actor: 1, Add: []string{shopmodules.Stripe, shopmodules.PayPal, shopmodules.Assistant}, Stripe: &shopmodules.TenantStripe{Account: "acct_transfer", Secret: "sk_test_fixture", Webhook: "whsec_fixture"}})
	check(e)
	policy := shopmodules.InferencePolicy{}.Defaults()
	policy.Parallel = 3
	policy.Wait = 4
	binding, e := a.SaveAI(ctx, s.Domain, s.Reference, shops.AISettings{Model: shopmodules.Qwen4, Revision: s.Revision, Policy: policy}, 1)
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
	closeB, e := b.Local().ListenAgent(ctx)
	check(e)
	defer func() {
		if closeB != nil {
			closeB()
		}
	}()
	target := shops.Remote{Socket: filepath.Join(roots[1], "control.sock")}
	dropCreateReply := transferSSH(t, target.Socket)
	gatewayPath := filepath.Join(t.TempDir(), "nodes.conf")
	const emptyMap = "map $ssl_preread_server_name $retepromo_node {\n    default \"\";\n}\nserver {\n}\n"
	check(os.WriteFile(gatewayPath, []byte(emptyMap), 0600))
	configure := func(aliases string) {
		check(a.ConfigureGateway(gatewayPath, "/usr/bin/true", `{"local":"10.1.1.1:8443","second":"10.1.1.2:8443"}`))
		check(a.ConfigureAgents(aliases))
	}
	restartCoordinator := func() {
		closeA()
		closeA = nil
		a.Close()
		a, e = shops.New(ctx, configs[0], load.open)
		check(e)
		closeA, e = a.Local().ListenAgent(ctx)
		check(e)
	}
	configure("")
	if !a.FleetEnabled() || len(a.NodeCandidates()) != 1 || a.RemoveNode(ctx, "local") == nil || a.RegisterNode(ctx, "unknown", "Test", 0) == nil || a.RegisterNode(ctx, "second", "Test", -1) == nil {
		t.Fatal("profili non validi")
	}
	check(a.RegisterNode(ctx, "second", "Secondo", 1200))
	restartCoordinator()
	configure("")
	if len(a.NodeCandidates()) != 0 {
		t.Fatal("registrazione persa al riavvio")
	}
	if nodes, err := a.Nodes(ctx); err != nil || len(nodes) != 2 || nodes[1].Name != "Secondo" || nodes[1].MonthlyCents != 1200 || !a.FleetEnabled() || a.RegisterNode(ctx, "second", "Duplicato", 0) == nil {
		t.Fatal("registrazione nodo", err)
	}
	check(os.WriteFile(gatewayPath, []byte(strings.Replace(emptyMap, "    default", "    busy.test 10.1.1.2:8443;\n    default", 1)), 0600))
	if a.RemoveNode(ctx, "second") == nil {
		t.Fatal("nodo con routing attivo rimosso")
	}
	check(os.WriteFile(gatewayPath, []byte(emptyMap), 0600))
	membershipDB, err := pgx.Connect(ctx, os.Getenv("NETWORK_SOURCE_URL"))
	check(err)
	_, err = membershipDB.Exec(ctx, "INSERT INTO managed_transfers(id,domain,source,target,actor,step,paused) VALUES('membership','busy.test','local','second',1,'check',true)")
	check(err)
	if a.RemoveNode(ctx, "second") == nil {
		t.Fatal("trasferimento sospeso ignorato")
	}
	_, err = membershipDB.Exec(ctx, "UPDATE managed_transfers SET step='done',paused=false,cleanup_at=now()+interval '1 hour' WHERE id='membership'")
	check(err)
	if a.RemoveNode(ctx, "second") == nil {
		t.Fatal("pulizia pendente ignorata")
	}
	_, err = membershipDB.Exec(ctx, "DELETE FROM managed_transfers WHERE id='membership'")
	check(err)
	_, err = membershipDB.Exec(ctx, "INSERT INTO managed_placements(domain,node_id) VALUES('busy.test','second')")
	check(err)
	if a.RemoveNode(ctx, "second") == nil {
		t.Fatal("assegnazione ignorata")
	}
	_, err = membershipDB.Exec(ctx, "DELETE FROM managed_placements WHERE domain='busy.test'")
	check(err)
	check(membershipDB.Close(ctx))
	check(a.RemoveNode(ctx, "second"))
	restartCoordinator()
	configure(`["second"]`)
	if !a.FleetEnabled() || len(a.NodeCandidates()) != 1 {
		t.Fatal("nodo ricreato al riavvio")
	}
	t.Log("registrazione SSH, protezioni, rimozione e persistenza al riavvio verificate")
	const op = "transfer-test-001"
	check(os.WriteFile(filepath.Join(roots[0], s.ID, "media", "fixture"), []byte("test"), 0600))
	check(a.Local().Hold(ctx, s.Domain, s.Reference, op, 1))
	if nodes, e := a.Nodes(ctx); e != nil || len(nodes) != 1 || !nodes[0].Online {
		t.Fatal("nodo locale", e)
	}
	check(a.RegisterNode(ctx, "second", "second", 0))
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
	if b.Local().Release(ctx, s.Domain, op) == nil {
		t.Fatal("attivazione con sblocco generico")
	}
	_, e = target.Call(ctx, shops.Command{Action: "activate-stage", Domain: s.Domain, Operation: op}, nil, nil)
	check(e)
	if b.Panel()[0].Generation != 2 || b.Panel()[0].Status == "unavailable" || a.Panel()[0].Status != "unavailable" {
		t.Fatal("assegnazione errata")
	}
	if moved := b.Panel()[0]; !moved.StripeConfigured || moved.StripeUnavailable || moved.PayPalConfigured || !slices.Contains(moved.Modules, shopmodules.PayPal) {
		t.Fatal("collegamento o assegnazione persi nel trasferimento")
	}
	movedStore := b.Panel()[0]
	aiRead := shops.Administration{Action: "ai", Domain: movedStore.Domain, Reference: movedStore.Reference, Generation: movedStore.Generation, AI: &shops.AICommand{Operation: "load"}}
	response, e := target.Call(ctx, shops.Command{Action: "admin", Admin: &aiRead, Actor: 1}, nil, nil)
	check(e)
	if response.Admin == nil || response.Admin.AI == nil || response.Admin.AI.Settings != binding {
		t.Fatal("modello AI perso durante il trasferimento")
	}
	conflict := aiRead
	conflict.AI = &shops.AICommand{Operation: "preview", Product: "Test"}
	reply, err := target.Call(ctx, shops.Command{Action: "admin", Admin: &conflict, Actor: 1}, nil, nil)
	if err != nil || reply.Admin == nil || reply.Admin.Failure != "ai_revision" {
		t.Fatal("lost revision conflict", err)
	}
	aiRead.Generation--
	if _, e = target.Call(ctx, shops.Command{Action: "admin", Admin: &aiRead, Actor: 1}, nil, nil); e == nil {
		t.Fatal("configurazione AI letta con generazione precedente")
	}
	if _, err := target.Call(ctx, shops.Command{Action: "payment-free", Operation: shopmodules.Stripe, Domain: "other.test", Reference: shopmodules.Digest([]byte("acct_transfer"))}, nil, nil); err == nil {
		t.Fatal("conto già usato accettato da altro nodo")
	}
	raw, e := os.ReadFile(filepath.Join(roots[1], s.ID, "media", "fixture"))
	check(e)
	if string(raw) != "test" {
		t.Fatal("media")
	}

	if a.RemoveNode(ctx, "second") == nil {
		t.Fatal("nodo occupato rimosso")
	}
	target = shops.Remote{Alias: "second"}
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
	other := shops.Store{Domain: "other.test", Name: "Altro", Modules: modules, Email: "info@other.test"}
	if _, err := a.Place(ctx, other, "local", nil, 1); !errors.Is(err, shops.ErrPlanMinimum) {
		t.Fatal("coppia senza prezzo", err)
	}
	price := int64(19900)
	other.Contract, e = a.AgreeOffer(ctx, shops.Contract{Customer: other.Name, Contact: other.Email, Version: 1}, shops.Offer{Expected: &price, Selection: shops.PlanSelection{Starts: time.Now().UTC().Format(time.DateOnly), Period: shops.Monthly, Modules: map[string]bool{shopmodules.Configurator: true, shopmodules.CentralCatalog: true}, ModulePrices: map[string]int64{shopmodules.Configurator: 0, shopmodules.CentralCatalog: 0}, TotalCents: &price}}, 1)
	check(e)
	result, e := a.Place(ctx, other, "local", nil, 1)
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
			if a.ScheduleMove(ctx, shops.Move{ID: rows[0].ID, Actor: 1, Cancelled: true}) == nil {
				t.Fatal("annullamento dopo seal")
			}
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
	t.Run("EraseCopies", func(t *testing.T) {
		ref := result.Store.Reference
		if _, err := a.Snapshot(ctx, other.Domain, ref, 1); err != nil {
			t.Fatal(err)
		}
		for _, root := range roots {
			if names, _ := filepath.Glob(filepath.Join(root, "deleted-backups", tenantID+"-*")); len(names) == 0 {
				t.Fatal("backup di prova mancante")
			}
		}
		if _, err := source.Call(ctx, shops.Command{Action: "erase-copies", Domain: other.Domain, Reference: tenantID}, nil, nil); err == nil {
			t.Fatal("negozio attivo accettato")
		}
		second, err := pgx.Connect(ctx, configs[1].String("SHOPS_PROVISION_URL"))
		if err != nil {
			t.Fatal(err)
		}
		defer second.Close(ctx)
		if _, err = second.Exec(ctx, "SELECT pg_advisory_lock(hashtextextended('shop-retention',0))"); err != nil {
			t.Fatal(err)
		}
		if _, err = a.Remove(ctx, other.Domain, ref, "none"); !errors.Is(err, shops.ErrPending) {
			t.Fatal("mancata sospensione", err)
		}
		if _, err = second.Exec(ctx, "SELECT pg_advisory_unlock_all()"); err != nil {
			t.Fatal(err)
		}
		if _, err = a.Remove(ctx, other.Domain, ref, "resume"); err != nil {
			t.Fatal(err)
		}
		for i, c := range []*pgx.Conn{db, second} {
			var empty bool
			if err = c.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM managed_shops WHERE id=$1)
    AND NOT EXISTS(SELECT FROM managed_retained WHERE record->>'domain'=$2)
    AND NOT EXISTS(SELECT FROM managed_operations WHERE shop_id=$1)
    AND NOT EXISTS(SELECT FROM managed_transfers WHERE domain=$2)
    AND NOT EXISTS(SELECT FROM managed_shop_history WHERE shop_id=$1)
    AND NOT EXISTS(SELECT FROM pg_database WHERE datname IN ($1,$3,$4))
    AND NOT EXISTS(SELECT FROM pg_roles WHERE rolname IN ($1,$3,$4))`, tenantID, other.Domain, saved, remote[0].Resource).Scan(&empty); err != nil || !empty {
				t.Fatalf("residui registro %d: %v", i, err)
			}
			for _, pattern := range []string{tenantID, saved, remote[0].Resource, "deleted-backups/" + tenantID + "-*", ".move-archives/" + tenantID + "-*"} {
				if paths, err := filepath.Glob(filepath.Join(roots[i], pattern)); err != nil || len(paths) > 0 {
					t.Fatalf("residui %v, %v", paths, err)
				}
			}
		}
		if readiness(b, "transfer.test") != 200 {
			t.Fatal("negozio vicino non disponibile")
		}
	})
	{
		// The target has no plan catalogue. It must apply the controller's approved quote.
		pro := shops.InitialPlanDrafts()["pro"]
		planID, e := a.SavePlanDraft(ctx, "pro", 0, pro, 1)
		check(e)
		check(a.PublishPlan(ctx, planID, 1, 1))
		expected := int64(9900)
		offer := shops.Offer{PlanID: planID, Revision: 1, Expected: &expected, Selection: shops.PlanSelection{Starts: time.Now().UTC().Format(time.DateOnly), Period: shops.Monthly}}
		agreement, e := a.AgreeOffer(ctx, shops.Contract{Customer: "Piano", Contact: "pro@plan.test", Version: 1}, offer, 1)
		check(e)
		original, _, e := b.Create(ctx, shops.Store{Domain: "restore-plan.test", Name: "Backup", Email: "pro@plan.test", Modules: agreement.Included, Contract: agreement}, nil)
		check(e)
		manual := func(archive string) string {
			req, cancel := context.WithCancel(ctx)
			job, e := b.StartBackup(req, 1, original.Domain, original.Reference, archive, archive != "")
			cancel()
			check(e)
			for deadline := time.Now().Add(time.Minute); time.Now().Before(deadline); {
				status, e := b.LastBackup(ctx, 1)
				check(e)
				if status.ID != job.ID || status.State != "running" && status.State != "done" {
					t.Fatal(status)
				}
				if status.State == "done" {
					return status.Archive
				}
				time.Sleep(50 * time.Millisecond)
			}
			t.Fatal("operazione manuale scaduta")
			return ""
		}
		backupName := manual("")
		_, e = b.Remove(ctx, original.Domain, original.Reference, "database")
		check(e)
		manual(backupName)
		if !slices.ContainsFunc(b.CommercialPanel(ctx), func(s shops.Store) bool {
			return s.Domain == original.Domain && s.Contract.Subscription != nil && s.Contract.Subscription.Quote.TotalCents == 9900 && s.PlanAnomaly == "Revisione assente nel listino centrale" && s.Generation > original.Generation
		}) {
			t.Fatal("ripristino senza listino")
		}
		dropCreateReply.Store(true)
		recovered, e := a.Place(ctx, shops.Store{Domain: "lost-plan.test", Name: "Recupero", Email: "pro@plan.test", Modules: agreement.Included, Contract: agreement}, "second", nil, 1)
		check(e)
		if dropCreateReply.Load() || !router.recovered.Load() || recovered.Store == nil || recovered.Store.Contract.Operation == "" || recovered.State != "completed" || recovered.Code != "" || recovered.Invitation == "" {
			t.Fatal("creazione remota non riconciliata")
		}
		created, e := a.Place(ctx, shops.Store{Domain: "plan.test", Name: "Piano", Email: "pro@plan.test", Modules: agreement.Included, Contract: agreement}, "second", nil, 1)
		check(e)
		if created.Store == nil || created.Store.Contract.Subscription == nil || created.Store.NodeID != "second" {
			t.Fatal("contratto remoto mancante")
		}
		op := shops.Administration{Action: "resources", Domain: "plan.test", Node: "second", Reference: created.Store.Reference, Generation: created.Store.Generation, Contract: agreement}
		res, e := a.Administer(ctx, op, 1)
		check(e)
		if res.Usage == nil || res.Usage.Version != 1 {
			t.Fatal("consumi remoti", res)
		}
		lookup := func(n *shops.Network) shops.Store {
			t.Helper()
			for _, s := range n.Panel() {
				if s.Domain == op.Domain {
					return s
				}
			}
			t.Fatal("negozio mancante")
			return shops.Store{}
		}
		shopDB := func(side string, s shops.Store) *pgx.Conn {
			u, e := url.Parse(os.Getenv("NETWORK_" + side + "_URL"))
			check(e)
			u.Path = "/" + s.ID
			c, e := pgx.Connect(ctx, u.String())
			check(e)
			return c
		}
		// Hold only the tenant counters while a real remote read is in flight.
		targetDB := shopDB("TARGET", lookup(b))
		tx, e := targetDB.Begin(ctx)
		check(e)
		defer tx.Rollback(ctx)
		_, e = tx.Exec(ctx, "LOCK TABLE shop_resource_limits IN ACCESS EXCLUSIVE MODE")
		check(e)
		done := make(chan error, 1)
		go func(cmd shops.Administration) { _, e := a.Administer(ctx, cmd, 1); done <- e }(op)
		for limit := time.Now().Add(5 * time.Second); ; {
			var blocked bool
			check(tx.QueryRow(ctx, "select exists(select from pg_locks where relation='shop_resource_limits'::regclass and not granted)").Scan(&blocked))
			if blocked {
				break
			}
			if time.Now().After(limit) {
				t.Fatal("lettura non avviata")
			}
			time.Sleep(20 * time.Millisecond)
		}
		read := op
		read.Action = "records"
		history, e := a.Administer(ctx, read, 1)
		check(e)
		if len(history.Records) != 1 {
			t.Fatal(history)
		}
		check(tx.Rollback(ctx))
		check(<-done)
		check(targetDB.Close(ctx))
		op.Action = "subscription"
		expected = 9500
		offer.Selection.TotalCents = &expected
		op.Change = shops.ContractChange{Action: "assign", Offer: &offer}
		res, e = a.Administer(ctx, op, 1)
		check(e)
		if res.Contract == nil || res.Contract.Subscription.Quote.TotalCents != 9500 || res.Contract.Version != 2 {
			t.Fatal(res)
		}
		if _, e = a.Administer(ctx, op, 1); e == nil {
			t.Fatal("doppia applicazione")
		}
		op.Contract = *res.Contract
		end, _ := time.Parse(time.DateOnly, op.Contract.Ends)
		offer.Selection.Starts = end.AddDate(0, 0, 1).Format(time.DateOnly)
		startID, e := a.SavePlanDraft(ctx, "start", 0, shops.InitialPlanDrafts()["start"], 1)
		check(e)
		check(a.PublishPlan(ctx, startID, 1, 1))
		expected = 2900
		offer.PlanID = startID
		op.Change.Action = "schedule"
		rev := lookup(b).Revision
		op.Change.ModuleRevision = &rev
		op.Change.ConfirmRemoval = true
		res, e = a.Administer(ctx, op, 1)
		check(e)
		if res.Contract.Pending == nil {
			t.Fatal("cambio remoto perso")
		}
		op.Action = "records"
		res, e = a.Administer(ctx, op, 1)
		check(e)
		if len(res.Records) != 3 {
			t.Fatal("storico", len(res.Records))
		}
		check(a.ScheduleMove(ctx, shops.Move{Source: "second", Target: "local", Actor: 1, Domain: op.Domain}))
		deadline := time.Now().Add(time.Minute)
		for {
			moves, e := a.Moves(ctx)
			check(e)
			if slices.ContainsFunc(moves, func(m shops.Move) bool { return m.Domain == op.Domain && m.Step == "done" }) {
				break
			}
			if time.Now().After(deadline) || slices.ContainsFunc(moves, func(m shops.Move) bool { return m.Domain == op.Domain && m.Paused }) {
				t.Fatal(moves)
			}
			time.Sleep(100 * time.Millisecond)
		}
		if !slices.ContainsFunc(a.Panel(), func(s shops.Store) bool {
			return s.Domain == op.Domain && s.Contract.Pending != nil && s.Contract.Version == 3 && s.Generation > op.Generation
		}) {
			t.Fatal("contratto perso nel trasferimento")
		}
		for _, s := range a.CommercialPanel(ctx) {
			if s.Domain == op.Domain {
				records, e := a.ContractHistory(ctx, s.Domain, s.Reference)
				check(e)
				if len(records) != 3 || s.PlanAnomaly != "" {
					t.Fatal("storico contratto trasferito", len(records), s.PlanAnomaly)
				}
			}
		}
		if _, e = a.Administer(ctx, op, 1); e == nil {
			t.Fatal("origine ancora amministrabile")
		}
		shop := lookup(a)
		c := shopDB("SOURCE", shop)
		defer c.Close(ctx)
		_, e = c.Exec(ctx, `WITH cart AS (INSERT INTO shop_carts(guest_token,updated_at,expires_at) VALUES('fixture',now(),now()+interval '1 day') RETURNING id)
 INSERT INTO shop_cart_items(cart_id,product_id,quantity,name,code,configuration_id) SELECT id,1,1,'test','test','config' FROM cart`)
		check(e)
		due, e := time.Parse(time.DateOnly, offer.Selection.Starts)
		check(e)
		before := load.openings.Load()
		a.ProcessDueContracts(ctx, due)
		usage, e := a.ResourceUsage(ctx, shop.Domain, shop.Reference)
		check(e)
		if usage.Recovery != nil || lookup(a).Contract.Pending == nil || load.openings.Load() != before {
			t.Fatal("carrello bloccante ha fermato il negozio o aperto un intervento")
		}
		const moveID = "blocked-plan-move-test"
		check(a.Local().Hold(ctx, shop.Domain, shop.Reference, moveID, 1))
		check(a.Local().Release(ctx, shop.Domain, moveID))
		before = load.openings.Load()
		_, e = c.Exec(ctx, "DELETE FROM shop_cart_items WHERE configuration_id='config'")
		check(e)
		a.ProcessDueContracts(ctx, due.Add(time.Minute))
		if lookup(a).Contract.Pending == nil {
			t.Fatal("attesa tra tentativi ignorata")
		}
		a.ProcessDueContracts(ctx, due.Add(6*time.Minute))
		a.ProcessDueContracts(ctx, due.Add(7*time.Minute))
		active := lookup(a)
		if active.Contract.Pending != nil || active.Contract.Version != 4 || slices.Contains(active.Modules, shopmodules.Configurator) || load.openings.Load() != before+1 || time.Duration(load.budget.Load()) < time.Minute {
			t.Fatal("cambio automatico", active.Contract.Plan, active.Contract.Version, load.openings.Load()-before, load.budget.Load())
		}
		// Fail the tenant commit and immediate repair after the registry has committed.
		_, e = c.Exec(ctx, `CREATE FUNCTION audit_refuse_commit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'test deferred fail'; END $$;
 CREATE CONSTRAINT TRIGGER audit_fail AFTER UPDATE ON shop_resource_limits DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION audit_refuse_commit()`)
		check(e)
		offer.Selection.Starts = time.Now().UTC().Format(time.DateOnly)
		expected = 9100
		assign := shops.ContractChange{Action: "assign", Offer: &offer}
		_, e = a.SaveSubscription(ctx, active.Domain, active.Reference, active.Contract, assign, 1)
		if !errors.Is(e, shops.ErrLimitsPending) {
			t.Fatal("esito del commit", e)
		}
		if !slices.ContainsFunc(a.CommercialPanel(ctx), func(s shops.Store) bool {
			return s.Domain == active.Domain && s.PlanAnomaly == "Quote del contratto da riallineare"
		}) {
			t.Fatal("quote in attesa non segnalate")
		}
		_, e = c.Exec(ctx, "DROP TRIGGER audit_fail ON shop_resource_limits")
		check(e)
		expected = 9200
		if _, e = a.SaveSubscription(ctx, active.Domain, active.Reference, active.Contract, assign, 1); !errors.Is(e, shops.ErrDomain) {
			t.Fatal("secondo prezzo accettato", e)
		}
		a.ProcessDueContracts(ctx, time.Now())
		current := lookup(a)
		usage, e = a.ResourceUsage(ctx, current.Domain, current.Reference)
		check(e)
		records, e := a.ContractHistory(ctx, current.Domain, current.Reference)
		check(e)
		if len(records) != 5 || records[0].Contract.Operation == "" || records[0].Contract.Operation != current.Contract.Operation || records[0].Contract.Subscription.Quote.TotalCents != 9100 || current.Contract.Subscription.Quote.TotalCents != 9100 || usage.Version != 5 {
			t.Fatal("contratto divergente")
		}
		var id int64
		check(db.QueryRow(ctx, `INSERT INTO managed_plan_changes(shop_id,version,revision,actor,target,request,step)
 SELECT id,5,module_revision,1,contract,'{}','requested' FROM managed_shops WHERE id=$1 RETURNING id`, current.ID).Scan(&id))
		discard := shops.ContractChange{Action: "discard", RetryID: id}
		_, e = a.SaveSubscription(ctx, current.Domain, current.Reference, current.Contract, discard, 1)
		check(e)
		if _, e = a.SaveSubscription(ctx, current.Domain, current.Reference, current.Contract, discard, 1); !errors.Is(e, shops.ErrRevision) {
			t.Fatal("intervento già abbandonato", e)
		}

		// Hold the authoritative write past both the request deadline and the
		// independent five-second verification. Only the registry advances.
		savedContract, e := a.AgreeOffer(ctx, current.Contract, offer, 1)
		check(e)
		savedContract.Version++
		savedContract.Operation = "delayed-registry-commit"
		tx, e = db.Begin(ctx)
		check(e)
		defer tx.Rollback(ctx)
		_, e = tx.Exec(ctx, `WITH changed AS (
 UPDATE managed_shops SET contract=$1 WHERE id=$2 AND contract->>'version'='5' RETURNING id,contract)
 INSERT INTO managed_contract_history(shop_id,contract) SELECT id,contract FROM changed`, savedContract, current.ID)
		check(e)
		expected = 9300
		attempt, cancel := context.WithTimeout(ctx, 2*time.Second)
		_, e = a.SaveSubscription(attempt, current.Domain, current.Reference, current.Contract, assign, 1)
		cancel()
		if !errors.Is(e, shops.ErrContractPending) {
			t.Fatal("verifica del registro non scaduta", e)
		}
		check(tx.Commit(ctx))
		if !slices.ContainsFunc(a.CommercialPanel(ctx), func(s shops.Store) bool {
			return s.Domain == current.Domain && s.PlanAnomaly == "Salvataggio del contratto in verifica"
		}) {
			t.Fatal("contratto con esito incerto non segnalato")
		}
		a.ProcessDueContracts(ctx, time.Now())
		fresh := lookup(a)
		usage, e = a.ResourceUsage(ctx, fresh.Domain, fresh.Reference)
		check(e)
		if fresh.Contract.Operation != savedContract.Operation || fresh.Contract.Version != 6 || fresh.Contract.Subscription.Quote.TotalCents != 9200 || usage.Version != 6 {
			t.Fatal("contratto o quote non riallineati", fresh.Contract.Version, usage.Version)
		}
		if _, e = a.SaveSubscription(ctx, current.Domain, current.Reference, current.Contract, assign, 1); !errors.Is(e, shops.ErrDomain) {
			t.Fatal("scheda obsoleta accettata", e)
		}
		next, e := a.SaveSubscription(ctx, fresh.Domain, fresh.Reference, fresh.Contract, assign, 1)
		check(e)
		records, e = a.ContractHistory(ctx, fresh.Domain, fresh.Reference)
		check(e)
		if next.Version != 7 || next.Subscription.Quote.TotalCents != 9300 || len(records) != 7 || records[1].Contract.Operation != savedContract.Operation || records[0].Contract.Operation != next.Operation {
			t.Fatal("storico incoerente dopo il recupero")
		}
		// A version mismatch alone must also repair a stale cache at the first
		// write, even when no background recovery was scheduled.
		savedContract.Version = 8
		savedContract.Operation = "newer-registry-contract"
		_, e = db.Exec(ctx, `WITH changed AS (
 UPDATE managed_shops SET contract=$1 WHERE id=$2 AND contract->>'version'='7' RETURNING id,contract)
 INSERT INTO managed_contract_history(shop_id,contract) SELECT id,contract FROM changed`, savedContract, current.ID)
		check(e)
		_, e = a.SaveSubscription(ctx, fresh.Domain, fresh.Reference, next, assign, 1)
		if !errors.Is(e, shops.ErrDomain) || lookup(a).Contract.Operation != savedContract.Operation {
			t.Fatal("scheda obsoleta non riallineata", e)
		}
	}
	t.Run("Recovery", func(t *testing.T) {
		testLegacyPlacement(t, a, db, router)
		testRecovery(t, a, b, db, roots, &load, source, target, dsn, func(beforeStart func()) *shops.Network {
			closeA()
			closeA = nil
			a.Close()
			beforeStart()
			var err error
			a, err = shops.New(ctx, configs[0], load.open)
			if err != nil {
				t.Fatal(err)
			}
			a.UseRouter(router)
			closeA, err = a.Local().ListenAgent(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if err = a.MonitorAgents(map[string]shops.Remote{"second": target}); err != nil {
				t.Fatal(err)
			}
			return a
		})
	})

}

type testRouter struct{ fail, recovered, legacy atomic.Bool }

func (*testRouter) Has(string) bool                             { return true }
func (*testRouter) Check(context.Context, string, string) error { return nil }
func (r *testRouter) Switch(_ context.Context, domain, source, target string) error {
	if r.fail.Load() {
		return errors.New("reload simulato")
	}
	if domain == "legacy-off.test" && source == "local" && target == "" {
		r.legacy.Store(false)
	}
	if domain == "lost-plan.test" && source == "" && target == "second" {
		r.recovered.Store(true)
	}
	return nil
}

func (r *testRouter) Assigned(domain, id string) bool {
	if domain != "legacy-off.test" {
		return true
	}
	return id == "local" && r.legacy.Load() || id == "" && !r.legacy.Load()
}

func testLegacyPlacement(t *testing.T, a *shops.Network, db *pgx.Conn, r *testRouter) {
	t.Helper()
	ctx := t.Context()
	s, _, err := a.Create(ctx, shops.Store{Domain: "legacy-off.test", Name: "Prova", Email: "a@legacy-off.test"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.legacy.Store(true)
	if a.ReconcilePlacement(ctx, s.Domain, 1) == nil || !r.legacy.Load() {
		t.Fatal("rimossa rotta attiva")
	}
	r.fail.Store(true)
	_, err = a.Remove(ctx, s.Domain, s.Reference, "none")
	r.fail.Store(false)
	if !errors.Is(err, shops.ErrPlacement) || !r.legacy.Load() {
		t.Fatal("guasto gateway ignorato", err)
	}
	// Also cover failures left behind by releases predating the reservation fix.
	tag, err := db.Exec(ctx, "DELETE FROM managed_placements WHERE domain=$1", s.Domain)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatal("prenotazione non conservata", err)
	}
	_, err = db.Exec(ctx, "INSERT INTO managed_nodes(id,name) VALUES('missing','Offline')")
	if err != nil {
		t.Fatal(err)
	}
	if a.ReconcilePlacement(ctx, s.Domain, 1) == nil || !r.legacy.Load() {
		t.Fatal("rotta rimossa con nodo non verificato")
	}
	if _, err = db.Exec(ctx, "DELETE FROM managed_nodes WHERE id='missing'"); err != nil {
		t.Fatal(err)
	}
	if err = a.ReconcilePlacement(ctx, s.Domain, 1); err != nil || r.legacy.Load() {
		t.Fatal("rotta orfana", err)
	}
	created, err := a.Place(ctx, shops.Store{Domain: s.Domain, Name: "Nuovo", Email: s.Email}, "local", nil, 1)
	if err != nil {
		t.Fatal("dominio non riutilizzabile", err)
	}
	if _, err = a.Remove(ctx, s.Domain, created.Store.Reference, "none"); err != nil {
		t.Fatal(err)
	}
}

func testRecovery(t *testing.T, a, b *shops.Network, db *pgx.Conn, roots []string, load *moveLoad, source, target shops.Remote, dsn string, restart func(func()) *shops.Network) {
	t.Helper()
	ctx := t.Context()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	s := shops.Store{Domain: "recovery.test", Name: "Prova", Email: "a@recovery.test"}
	place := func() shops.Store {
		out, e := a.Place(ctx, s, "local", nil, 1)
		check(e)
		return *out.Store
	}
	load.failOpening.Store(true)
	if _, e := a.Place(ctx, s, "local", nil, 1); e == nil {
		t.Fatal("errore di apertura ignorato")
	}
	load.failOpening.Store(false)
	shop := place()
	check(a.ReconcilePlacement(ctx, s.Domain, 1))
	_, err := db.Exec(ctx, "INSERT INTO managed_backups(domain,kind,started_at,verified_at) VALUES($1,'full',now(),now())", s.Domain)
	check(err)
	_, e := a.Remove(ctx, s.Domain, shop.Reference, "none")
	check(e)
	shop = place()
	var stale bool
	check(db.QueryRow(ctx, "SELECT EXISTS(SELECT FROM managed_backups WHERE domain=$1)", s.Domain).Scan(&stale))
	if stale {
		t.Fatal("il nuovo negozio eredita i backup del precedente")
	}
	const lost = "release-lost-ack-001"
	check(a.Local().Hold(ctx, s.Domain, shop.Reference, lost, 1))
	_, e = db.Exec(ctx, `WITH released AS (UPDATE managed_operations SET finished_at=now() WHERE operation=$1 RETURNING shop_id)
 UPDATE managed_shops SET hold='',assignment_generation=assignment_generation+1 FROM released WHERE id=shop_id AND hold=$1`, lost)
	check(e)
	check(a.Local().Release(ctx, s.Domain, lost))
	if readiness(a, s.Domain) != 200 {
		t.Fatal("sblocco confermato nel registro non recuperato")
	}
	move := shops.Move{Source: "local", Target: "second", Actor: 1, Domain: s.Domain}
	check(a.SetNode(ctx, "second", "draining", 1899))
	if a.ScheduleMove(ctx, move) == nil {
		t.Fatal("destinazione in svuotamento")
	}
	var count int
	check(db.QueryRow(ctx, "SELECT count(*) FROM managed_transfers WHERE domain=$1", s.Domain).Scan(&count))
	if count != 0 {
		t.Fatal("prenotazione prima dei controlli")
	}
	check(a.SetNode(ctx, "second", "active", 1899))
	const op = "cancel-staged-001"
	check(a.Local().Hold(ctx, s.Domain, shop.Reference, op, 1))
	var data bytes.Buffer
	ticket, e := source.Call(ctx, shops.Command{Action: "export", Domain: s.Domain, Operation: op}, nil, &data)
	check(e)
	raw := bytes.Clone(data.Bytes())
	_, e = target.Call(ctx, shops.Command{Action: "stage", Ticket: ticket.Ticket, Actor: 1}, &data, nil)
	check(e)
	for _, root := range roots {
		for _, dir := range []string{"deleted-backups", ".move-archives"} {
			if _, e := os.Stat(filepath.Join(root, dir, ticket.Ticket.Archive)); !os.IsNotExist(e) {
				t.Fatal("archivio residuo", dir, e)
			}
		}
	}
	_, e = db.Exec(ctx, "INSERT INTO managed_transfers(id,domain,source,target,actor,step,paused) VALUES($1,$2,'local','second',1,'copy',true)", op, s.Domain)
	check(e)
	if a.ReconcilePlacement(ctx, s.Domain, 1) == nil {
		t.Fatal("assegnazione modificata durante il trasferimento")
	}
	sock := filepath.Join(roots[1], "control.sock")
	check(os.Rename(sock, sock+".offline"))
	check(a.ScheduleMove(ctx, shops.Move{ID: op, Actor: 1, Cancelled: true}))
	waitCleanup := func(pending bool) {
		t.Helper()
		for limit := time.Now().Add(20 * time.Second); ; {
			moves, err := a.Moves(ctx)
			check(err)
			for _, m := range moves {
				if m.ID != op {
					continue
				}
				if m.Paused {
					t.Fatal("annullamento sospeso", m)
				}
				if m.Step == "done" && m.Cancelled && m.CleanupPending == pending {
					return
				}
			}
			if time.Now().After(limit) {
				t.Fatal("pulizia copia", pending, moves)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	waitCleanup(true)
	if readiness(a, s.Domain) != 200 || readiness(b, s.Domain) != 503 || a.Local().Seal(ctx, s.Domain, op) == nil || b.Local().Release(ctx, s.Domain, op) == nil {
		t.Fatal("annullamento con destinazione fuori linea")
	}
	var blocked bool
	check(db.QueryRow(ctx, "SELECT EXISTS(SELECT FROM managed_aborted_operations WHERE operation=$1)", op).Scan(&blocked))
	if !blocked {
		t.Fatal("annullamento non persistito")
	}
	a = restart(func() {
		check(os.Rename(sock+".offline", sock))
		// Advance the persisted retry deadline while the coordinator is stopped.
		tag, err := db.Exec(ctx, "UPDATE managed_transfers SET cleanup_at=now() WHERE id=$1 AND cleanup_at IS NOT NULL", op)
		check(err)
		if tag.RowsAffected() != 1 {
			t.Fatal("richiesta di pulizia persa al riavvio")
		}
	})
	waitCleanup(false)
	for _, row := range a.Panel() {
		if row.Domain == s.Domain {
			shop = row
		}
	}
	if readiness(a, s.Domain) != 200 || slices.ContainsFunc(b.Panel(), func(row shops.Store) bool { return row.Domain == s.Domain }) {
		t.Fatal("copia rimasta o origine non attiva")
	}
	if _, err := target.Call(ctx, shops.Command{Action: "stage", Ticket: ticket.Ticket, Actor: 1}, bytes.NewReader(raw), nil); err == nil {
		t.Fatal("accettata copia tardiva")
	}
	const release = "recover-release-01"
	check(a.Local().Hold(ctx, s.Domain, shop.Reference, release, 1))
	// Reproduce the pre-upgrade layout with one unexpired transport archive.
	legacy, e := a.Local().Export(ctx, s.Domain, release)
	check(e)
	path, e := a.Local().ArchiveDir(legacy.Archive)
	check(e)
	dir := filepath.Join(roots[0], "deleted-backups")
	check(os.MkdirAll(dir, 0700))
	check(os.Rename(path, filepath.Join(dir, legacy.Archive)))
	load.failOpening.Store(true)
	if a.Local().Release(ctx, s.Domain, release) == nil {
		t.Fatal("errore di attivazione ignorato")
	}
	load.failOpening.Store(false)
	_, e = source.Call(ctx, shops.Command{Action: "recover-release", Domain: s.Domain, Operation: release}, nil, nil)
	check(e)
	if readiness(a, s.Domain) != 200 {
		t.Fatal("ripresa attivazione fallita")
	}
	load.failOpening.Store(true)
	name, e := a.Snapshot(ctx, s.Domain, shop.Reference, 1)
	load.failOpening.Store(false)
	if name == "" || !errors.Is(e, shops.ErrRestart) || readiness(a, s.Domain) != 503 {
		t.Fatal("guasto dopo backup non segnalato", e)
	}
	for deadline := time.Now().Add(48 * time.Second); readiness(a, s.Domain) != 200; {
		if time.Now().After(deadline) {
			t.Fatal("riavvio automatico assente")
		}
		time.Sleep(250 * time.Millisecond)
	}
	if _, e = shops.TransferRetention(ctx, dsn, roots[0], 30, legacy.Archive); e == nil {
		t.Fatal("archivio recente rimosso")
	}
	_, e = db.Exec(ctx, "UPDATE managed_operations SET finished_at=now()-interval '31 days' WHERE operation=$1", release)
	check(e)
	names, e := shops.TransferRetention(ctx, dsn, roots[0], 30, "")
	check(e)
	if !slices.Equal(names, []string{legacy.Archive}) {
		t.Fatal("anteprima archivi temporanei", names)
	}
	if _, e = shops.TransferRetention(ctx, dsn, roots[0], 30, name); e == nil {
		t.Fatal("backup volontario accettato")
	}
	check(a.PruneTransferArchives(ctx, 32))
	if _, err := os.Stat(filepath.Join(dir, legacy.Archive)); err != nil {
		t.Fatal("soglia personalizzata ignorata", err)
	}
	check(a.PruneTransferArchives(ctx, 30))
	check(a.PruneTransferArchives(ctx, 30))
	if _, e = os.Stat(filepath.Join(dir, legacy.Archive)); !os.IsNotExist(e) {
		t.Fatal("archivio ancora presente")
	}
	if _, e = os.Stat(filepath.Join(roots[0], "deleted-backups", name)); e != nil {
		t.Fatal("backup volontario rimosso", e)
	}
}
