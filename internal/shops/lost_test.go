package shops

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestWithdrawLost(t *testing.T) {
	dir := t.TempDir()
	g := Gateway{Path: filepath.Join(dir, "nodes.conf"), Reload: "/usr/bin/false", Addresses: map[string]string{"local": "10.0.0.1:18444", "lost": "10.0.0.2:18444"}}
	raw := "map $domain $node {\n    default 127.0.0.1:1;\n    local.test 10.0.0.1:18444;\n    a.test 10.0.0.2:18444;\n    b.test 10.0.0.2:18444;\n}\nserver {\n}\n"
	if e := os.WriteFile(g.Path, []byte(raw), 0600); e != nil {
		t.Fatal(e)
	}
	if g.withdraw("lost") == nil || !g.Assigned("a.test", "lost") {
		t.Fatal("failed reload did not preserve map")
	}
	g.Reload = "/usr/bin/true"
	if g.withdraw("local") == nil || g.withdraw("lost") != nil || !g.Assigned("a.test", "") || !g.Assigned("b.test", "") || !g.Assigned("local.test", "local") {
		t.Fatal("withdrawal")
	}
}

func TestLostReservation(t *testing.T) {
	dsn := os.Getenv("NETWORK_SOURCE_URL")
	if dsn == "" {
		t.Skip("scripts/test-transfer.sh")
	}
	u, err := url.Parse(dsn)
	if err != nil || u.Hostname() != "127.0.0.1" || u.Path != "/shop_network_test" {
		t.Fatal("temporary database required")
	}
	ctx := t.Context()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	const id = "vps-123456abcdef"
	if _, err = pool.Exec(ctx, "insert into managed_nodes(id,name) values($1,'Lost test')", id); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "delete from managed_nodes where id=$1", id)
	if _, err = pool.Exec(ctx, "insert into managed_placements(domain,node_id) values('lost-reserved.test',$1)", id); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "delete from managed_placements where node_id=$1", id)
	g := &Gateway{Path: filepath.Join(t.TempDir(), "map"), Reload: "/usr/bin/true"}
	g.installed.Store(id, "10.0.0.2:18444")
	if err = os.WriteFile(g.Path, []byte("map $domain $node {\n    lost-reserved.test 10.0.0.2:18444;\n}\nserver {\n}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	n := Network{gateway: g, registry: pool, provision: u}
	peers := map[string]Remote{id: {Alias: id, Socket: filepath.Join(t.TempDir(), "offline.sock")}}
	n.members.Store(&peers)
	if !n.DisconnectLost(ctx, id) || !n.DisconnectLost(ctx, id) || n.activePeers()[id].Alias != "" || !g.Assigned("lost-reserved.test", "") || n.Detached(ctx, id) {
		t.Fatal("lost node not isolated")
	}
	var reserved bool
	if err = pool.QueryRow(ctx, "select exists(select from managed_placements where node_id=$1 and domain='lost-reserved.test')", id).Scan(&reserved); err != nil || !reserved {
		t.Fatal("lost reservation")
	}
}
