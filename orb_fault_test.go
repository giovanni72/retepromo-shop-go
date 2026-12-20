package main

import (
	"app/internal/shops"
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"github.com/jackc/pgx/v5"
	"image"
	"image/png"
	"math/rand"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
)

func TestOrbFault(t *testing.T) {
	dir := os.Getenv("ORB_FAULT_DIR")
	if dir == "" {
		t.Skip("scripts/test-orb-fault.sh")
	}
	for _, key := range []string{"ORB_URL", "ORB_PROVISION"} {
		u, err := url.Parse(os.Getenv(key))
		if err != nil || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.Path != "/shop_network_test" {
			t.Fatal("richiesto cluster effimero locale")
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Minute)
	defer cancel()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	root := t.TempDir() + "/private"
	env := config.NewEnv(map[string]string{"APP_ENV": "production", "APP_URL": "http://central.test", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "DATABASE_URL": os.Getenv("ORB_URL"), "SHOPS_PROVISION_URL": os.Getenv("ORB_PROVISION"), "SHOPS_KEY": crypt.GenerateKey(crypt.AES256CBC), "SHOPS_ROOT": root, "SHOP_MODULE_ROOT": t.TempDir(), "SHOPS_ISOLATION": "development", "RELEASE_PROXY_CONFIG": "test"})
	n, e := shops.New(ctx, env, openShop)
	must(e)
	defer n.Close()
	stop, e := n.Local().ListenAgent(ctx)
	must(e)
	defer stop()
	large := os.Getenv("ORB_MODE") == "--large"
	if os.Getenv("ORB_SIDE") == "target" {
		transferSSH(t, filepath.Join(root, "control.sock"))
		must(os.WriteFile(dir+"/ready", nil, 0600))
		for {
			if large {
				if _, err := os.Stat(dir + "/verify"); err == nil {
					stores := n.Panel()
					if len(stores) != 1 {
						t.Fatal("negozio remoto assente")
					}
					if len(stores) == 1 && stores[0].Domain != "fault.test" {
						t.Fatal("dominio inatteso")
					}
					got := largeCatalog(t, ctx, root, stores[0].ID, false)
					must(os.WriteFile(dir+"/result", got, 0600))
					must(os.WriteFile(dir+"/verified", nil, 0600))
					large = false
				}
			}
			if _, err := os.Stat(dir + "/stop"); err == nil {
				return
			}
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case <-time.After(200 * time.Millisecond):
			}
		}
	}
	t.Setenv("TEST_OPENSSH", "/usr/bin/ssh")
	t.Setenv("TEST_CONFIG", dir+"/config")
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	peer := shops.Remote{Alias: "second"}
	must(n.MonitorAgents(map[string]shops.Remote{"second": peer}))
	for {
		nodes, err := n.Nodes(ctx)
		must(err)
		if len(nodes) == 2 && nodes[1].Online {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
	router := &testRouter{}
	n.UseRouter(router)
	const domain = "fault.test"
	s, _, e := n.Create(ctx, shops.Store{Domain: domain, Name: "Fault", Email: "fault@example.test"}, nil)
	must(e)
	must(os.WriteFile(filepath.Join(root, s.ID, "media", "fixture"), []byte("prova"), 0600))
	var before []byte
	if large {
		before = largeCatalog(t, ctx, root, s.ID, true)
	} else {
		must(os.WriteFile(dir+"/disconnect", nil, 0600))
		router.fail.Store(true)
	}
	move := func(source, target string, failures ...string) {
		t.Helper()
		must(n.ScheduleMove(ctx, shops.Move{Source: source, Target: target, Domain: domain, Actor: 1}))
		for {
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case <-time.After(150 * time.Millisecond):
			}
			list, e := n.Moves(ctx)
			must(e)
			if len(list) == 0 || list[0].Source != source || list[0].Target != target {
				t.Fatal("operazione non registrata")
			}
			m := list[0]
			if m.Paused {
				if len(failures) == 0 || m.Step != failures[0] {
					t.Fatalf("sospensione inattesa %+v", m)
				}
				if m.Step == "copy" {
					_, err := os.Stat(dir + "/interrupted")
					must(err)
				} else {
					router.fail.Store(false)
				}
				for _, p := range []shops.Remote{peer, {Socket: filepath.Join(root, "control.sock")}} {
					state, e := p.Call(ctx, shops.Command{Action: "state", Domain: domain}, nil, nil)
					must(e)
					if state.Active {
						t.Fatal("scritture consentite durante sospensione")
					}
				}
				proposal, e := n.Suggest(ctx)
				must(e)
				if proposal != nil {
					t.Fatal("proposta durante la pausa")
				}
				t.Log("sospensione verificata", m.Step)
				failures = failures[1:]
				must(n.ScheduleMove(ctx, shops.Move{ID: m.ID, Actor: 1}))
			}
			if m.Step == "done" {
				if len(failures) > 0 || m.ArchiveBytes == 0 {
					t.Fatal("prova incompleta")
				}
				for id, p := range map[string]shops.Remote{"second": peer, "local": {Socket: filepath.Join(root, "control.sock")}} {
					state, err := p.Call(ctx, shops.Command{Action: "state", Domain: domain}, nil, nil)
					must(err)
					if state.Active != (id == target) {
						t.Fatal("assegnazione errata", id)
					}
				}
				t.Log(source, target, m.ElapsedMS, m.ArchiveBytes)
				return
			}
		}
	}
	if large {
		move("local", "second")
		must(os.WriteFile(dir+"/verify", nil, 0600))
		for {
			if _, err := os.Stat(dir + "/verified"); err == nil {
				break
			}
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case <-time.After(100 * time.Millisecond):
			}
		}
		remote, err := os.ReadFile(dir + "/result")
		must(err)
		if !bytes.Equal(before, remote) {
			t.Fatal("catalogo diverso a destinazione")
		}
	} else {
		move("local", "second", "copy", "route")
	}
	must(n.SetNode(ctx, "second", "draining", 0))
	proposal, e := n.Suggest(ctx)
	must(e)
	if proposal == nil || proposal.Source != "second" || proposal.Target != "local" || proposal.Domain != domain || proposal.SizeMiB == 0 {
		nodes, _ := n.Nodes(ctx)
		t.Fatalf("proposta inattesa %+v, nodi %+v", proposal, nodes)
	}
	moves, e := n.Moves(ctx)
	must(e)
	if len(moves) != 1 {
		t.Fatal("trasferimento avviato senza conferma")
	}
	t.Log("proposta verificata", proposal)
	must(n.SetNode(ctx, "second", "active", 0))
	move("second", "local")
	if large && !bytes.Equal(before, largeCatalog(t, ctx, root, s.ID, false)) {
		t.Fatal("catalogo diverso al rientro")
	}
	raw, e := os.ReadFile(filepath.Join(root, s.ID, "media", "fixture"))
	must(e)
	if string(raw) != "prova" || n.Panel()[0].Generation != 3 {
		t.Fatal("rientro incoerente")
	}
}

func largeCatalog(t *testing.T, ctx context.Context, root, id string, seed bool) []byte {
	t.Helper()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	u, err := url.Parse(os.Getenv("ORB_URL"))
	check(err)
	u.Path = "/" + id
	db, err := pgx.Connect(ctx, u.String())
	check(err)
	defer db.Close(ctx)
	const count = 5000
	if seed {
		_, err = db.Exec(ctx, `INSERT INTO catalog_products(name,model,slug,status,tax_class_id,image_key,price_cents,stock)
 SELECT 'Prodotto '||i,'P'||i,'articolo-'||i,'published',(SELECT min(id) FROM catalog_tax_classes),'/foto-'||i||'.png',100+i,i FROM generate_series(1,$1::integer) i`, count)
		check(err)
	}
	rows, err := db.Query(ctx, "SELECT image_key,to_jsonb(p)::text FROM catalog_products p ORDER BY id")
	check(err)
	defer rows.Close()
	h := sha256.New()
	rng := rand.New(rand.NewSource(216))
	pic := image.NewRGBA(image.Rect(0, 0, 112, 112))
	encoder := png.Encoder{CompressionLevel: png.NoCompression}
	var files int
	var size int64
	for rows.Next() {
		var key, record string
		check(rows.Scan(&key, &record))
		files++
		if key != fmt.Sprintf("/foto-%d.png", files) {
			t.Fatal("chiave immagine inattesa")
		}
		path := filepath.Join(root, id, "media", filepath.Base(key))
		if seed {
			for i := 0; i < len(pic.Pix); i += 4 {
				v := rng.Uint32()
				pic.Pix[i] = byte(v)
				pic.Pix[i+1] = byte(v >> 8)
				pic.Pix[i+2] = byte(v >> 16)
				pic.Pix[i+3] = 255
			}
			var buf bytes.Buffer
			check(encoder.Encode(&buf, pic))
			check(os.WriteFile(path, buf.Bytes(), 0600))
		}
		data, err := os.ReadFile(path)
		check(err)
		size += int64(len(data))
		fmt.Fprintf(h, "%s %x\n", record, sha256.Sum256(data))
	}
	check(rows.Err())
	if files != count {
		t.Fatal("prodotti mancanti", files)
	}
	t.Logf("%d prodotti e PNG, %d byte, SHA256 %x", files, size, h.Sum(nil))
	return h.Sum(nil)
}
