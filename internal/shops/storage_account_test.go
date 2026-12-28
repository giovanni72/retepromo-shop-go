package shops

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"app/internal/storagebox"
)

func TestStorageAccountAgent(t *testing.T) {
	id := "vps-one"
	node := LocalNode{&Network{root: t.TempDir(), satellite: true}}
	closeAgent, e := node.ListenAgent(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	defer closeAgent()
	peer := Remote{Alias: id, Socket: filepath.Join(node.root, "control.sock")}
	center := Network{root: t.TempDir()}
	center.members.Store(&map[string]Remote{id: peer})
	a := storagebox.Action{Operation: "test", ID: strings.Repeat("a", 24)}
	if _, e = center.StorageAccount(t.Context(), id, a, 0); e == nil {
		t.Fatal("missing actor")
	}
	if _, e = center.StorageAccount(t.Context(), "unregistered", a, 1); e == nil {
		t.Fatal("unregistered")
	}
	if _, e = center.StorageAccount(t.Context(), id, a, 1); e == nil {
		t.Fatal("node identity mismatch")
	}
	if _, e = node.StorageAccount(t.Context(), "local", a, 1); e == nil {
		t.Fatal("satellite cannot coordinate")
	}
	if s, e := center.StorageAccount(t.Context(), "local", a, 1); e != nil || s.Error != "unmanaged" {
		t.Fatal(s, e)
	}
}

// The fixture is a disposable application root with an already authorised profile.
func TestStorageAccountLiveAgent(t *testing.T) {
	home := os.Getenv("RP_STORAGE_AGENT_LAB")
	if home == "" {
		t.Skip("requires an isolated Storage Box lab")
	}
	id := os.Getenv("RP_STORAGE_AGENT_ID")
	if !strings.HasPrefix(id, "vps-") {
		t.Fatal("missing agent ID")
	}
	manager := storagebox.Manager{Home: home, Node: id}
	active, v, e := manager.Active()
	if e != nil || active == nil || manager.Status().Pending != nil {
		t.Fatal("lab account", e)
	}
	node := LocalNode{&Network{root: t.TempDir(), satellite: true, account: manager, repository: v}}
	stop, e := node.ListenAgent(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	defer stop()
	center := Network{root: t.TempDir()}
	center.members.Store(&map[string]Remote{id: {Alias: id, Socket: filepath.Join(node.root, "control.sock")}})
	probe := storagebox.Action{Operation: "test", ID: active.ID}
	state, e := center.StorageAccount(t.Context(), id, probe, 1)
	if e != nil || state.Error != "" || state.Active == nil || state.Active.Tested == nil {
		t.Fatal("remote probe", state, e)
	}
	local := Network{root: t.TempDir(), account: manager, repository: v}
	if s, e := local.StorageAccount(t.Context(), "local", probe, 1); e != nil || s.Error != "" {
		t.Fatal("central probe", s, e)
	}
	pending, e := center.StorageAccount(t.Context(), id, storagebox.Action{Operation: "prepare", Account: active.Account}, 1)
	if e != nil || pending.Pending == nil || pending.Pending.PublicKey == active.PublicKey {
		t.Fatal("remote preparation", e)
	}
	probe.ID = pending.Pending.ID
	if s, e := center.StorageAccount(t.Context(), id, probe, 1); e != nil || s.Error != "sftp" {
		t.Fatal("unapproved identity", e)
	}
	if s, e := center.StorageAccount(t.Context(), id, storagebox.Action{Operation: "discard", ID: probe.ID}, 1); e != nil || s.Pending != nil || s.Active == nil || s.Active.ID != active.ID {
		t.Fatal("cancel", e)
	}
	if node.currentVault() != v {
		t.Fatal("live profile changed")
	}
}
func TestCurrentStorageDestination(t *testing.T) {
	n := Network{root: t.TempDir(), repository: vault{URL: "old"}}
	p := DefaultBackupPolicy()
	p.Bandwidth = 32
	if e := n.SetBackupPolicy(p); e != nil {
		t.Fatal(e)
	}
	first := n.destination()
	n.managedVault.Store(&vault{URL: "new"})
	if first.URL != "old" || n.destination().URL != "new" || n.destination().Bandwidth != 32 {
		t.Fatal("policy or in-flight destination lost")
	}
}
