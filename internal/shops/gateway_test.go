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
	g := Gateway{Path: path, Reload: "/usr/bin/false"}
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
}
