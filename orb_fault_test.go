package main

import (
	"app/internal/shops"
	"context"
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
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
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
	if os.Getenv("ORB_SIDE") == "target" {
		transferSSH(t, filepath.Join(root, "control.sock"))
		must(os.WriteFile(dir+"/ready", nil, 0600))
		for {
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
	must(os.WriteFile(dir+"/disconnect", nil, 0600))
	router.fail.Store(true)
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
	move("local", "second", "copy", "route")
	move("second", "local")
	raw, e := os.ReadFile(filepath.Join(root, s.ID, "media", "fixture"))
	must(e)
	if string(raw) != "prova" || n.Panel()[0].Generation != 3 {
		t.Fatal("rientro incoerente")
	}
}
