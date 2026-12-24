package shops

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGatewaySwitch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nodes.conf")
	start := "map $ssl_preread_server_name $retepromo_node {\n    a.test 10.1.1.1:443;\n}\nserver {\n}\n"
	if e := os.WriteFile(path, []byte(start), 0600); e != nil {
		t.Fatal(e)
	}
	g := Gateway{Addresses: map[string]string{"local": "10.1.1.1:443", "second": "10.1.1.2:443"}, Path: path, Reload: "/usr/bin/false"}
	if !g.Assigned("a.test", "local") || g.Assigned("a.test", "second") || g.Assigned("a.test", "") || !g.Assigned("b.test", "") {
		t.Fatal("preflight")
	}
	if g.update("a.test", "10.1.1.1:443", "10.1.1.2:443") == nil {
		t.Fatal("reload")
	}
	if data, _ := os.ReadFile(path); string(data) != start {
		t.Fatal("rollback")
	}
	g.Reload = "/usr/bin/true"
	if g.update("a.test", "wrong", "10.1.1.2:443") == nil {
		t.Fatal("stale")
	}
	if e := g.update("a.test", "10.1.1.1:443", "10.1.1.2:443"); e != nil {
		t.Fatal(e)
	}
	if e := g.update("b.test", "", "10.1.1.1:443"); e != nil {
		t.Fatal(e)
	}
	if data, _ := os.ReadFile(path); !strings.Contains(string(data), "a.test 10.1.1.2:443;\n    b.test 10.1.1.1:443;") {
		t.Fatal(string(data))
	}

	if g.Switch(t.Context(), "a.test", "local", "") == nil {
		t.Fatal("rimozione nodo errato")
	}
	g.Reload = "/usr/bin/false"
	if g.Switch(t.Context(), "a.test", "second", "") == nil || !g.Assigned("a.test", "second") {
		t.Fatal("rollback eliminazione")
	}
	g.Reload = "/usr/bin/true"
	for range 2 {
		if err := g.Switch(t.Context(), "a.test", "second", ""); err != nil || !g.Assigned("a.test", "") || !g.Assigned("b.test", "local") {
			t.Fatal("rimozione", err)
		}
	}
}

func TestGatewayAfterLastRemoteProfileRemoval(t *testing.T) {
	var n Network
	if err := n.ConfigureGateway("/srv/nodes.conf", "/srv/reload", `{"local":"10.1.1.1:443"}`); err != nil {
		t.Fatal(err)
	}
	if !n.FleetEnabled() || !n.gateway.Has("local") || len(n.NodeCandidates()) != 0 {
		t.Fatal("gateway locale non disponibile")
	}
}

func TestInstalledGateway(t *testing.T) {
	g := &Gateway{Addresses: map[string]string{"local": "10.0.0.2:18444"}}
	if g.attach("new", "8.8.8.8:18444") || g.attach("new", "10.0.0.2:18444") || !g.attach("new", "10.0.0.3:18444") || !g.Has("new") || g.attach("duplicate", "10.0.0.3:18444") || g.attach("new", "10.0.0.4:18444") {
		t.Fatal("route isolation")
	}
}
