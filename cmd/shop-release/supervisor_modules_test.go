package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"app/internal/releaseagent"
	"app/internal/releasecontrol"
	"app/internal/shopmodules"
)

func TestSupervisorSerializesModuleOperationsWithReleaseUpdates(t *testing.T) {
	root := t.TempDir()
	moduleRoot := shortModuleRoot(t)
	lock, err := shopmodules.Init(moduleRoot)
	if err != nil {
		t.Fatal(err)
	}
	lock.Close()
	digest := strings.Repeat("a", 64)
	state := releasecontrol.State{Format: 1, ConfigSHA256: digest, Active: releasecontrol.Release{
		Directory: "release", Version: "1.0.0", Channel: "stable", Sequence: 1,
		FeedSHA256: digest, ManifestSHA256: digest, BinarySHA256: digest,
	}}
	if err := releasecontrol.Save(root, state); err != nil {
		t.Fatal(err)
	}
	entry := shopmodules.Entry{ID: shopmodules.Koala, Version: "1.0.0", Digest: digest}
	if err := shopmodules.Save(moduleRoot, []shopmodules.Entry{entry}); err != nil {
		t.Fatal(err)
	}
	s := &updateSupervisor{root: root, channel: "stable", wake: make(chan struct{}, 1),
		units: managedServices{moduleRoot: moduleRoot, managedModules: map[string]string{shopmodules.Koala: "koala.service"}}}
	handler := s.routes()
	post := func(route string, input any) int {
		t.Helper()
		raw, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, route, bytes.NewReader(raw)))
		return response.Code
	}
	stale := releaseagent.ModuleProposal{ID: entry.ID, Action: releaseagent.ModuleEnable, Digest: strings.Repeat("z", 64)}
	if code := post("/module-operations", stale); code != http.StatusBadRequest {
		t.Fatalf("malformed digest status %d", code)
	}
	stale.Digest = strings.Repeat("b", 64)
	if code := post("/module-operations", stale); code != http.StatusConflict {
		t.Fatalf("stale digest status %d", code)
	}
	proposal := releaseagent.ModuleProposal{ID: entry.ID, Action: releaseagent.ModuleEnable, Digest: entry.Digest}
	if post("/module-operations", proposal) != http.StatusAccepted || post("/module-operations", proposal) != http.StatusAccepted || len(s.wake) != 1 {
		t.Fatal("duplicate module request did not keep one durable operation")
	}
	pendingRelease := releaseagent.Proposal{Version: "1.1.0", Sequence: 2, Digest: strings.Repeat("b", 64)}
	if post("/requests", pendingRelease) != http.StatusConflict {
		t.Fatal("an application release could overlap a module operation")
	}
	job, err := readModuleJournal(root)
	if err != nil || job == nil || job.Proposal != proposal || job.Phase != releaseagent.Queued {
		t.Fatalf("queued operation was not recovered from disk: %+v, %v", job, err)
	}
	job.Before = &entry
	if err := s.recordModule(*job, releaseagent.Recovery); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/module-operations", nil))
	var status releaseagent.ModuleStatus
	if err := json.Unmarshal(response.Body.Bytes(), &status); err != nil || status.Accepting || status.Job.Phase != releaseagent.Recovery ||
		strings.Contains(response.Body.String(), "before") {
		t.Fatalf("invalid public status in recovery: %s (%v)", response.Body.String(), err)
	}
}

func TestStoppedModuleRemovalCanRestoreRegistryWithoutTouchingOtherModules(t *testing.T) {
	root := shortModuleRoot(t)
	lease, err := shopmodules.Init(root)
	if err != nil {
		t.Fatal(err)
	}
	lease.Close()
	for _, id := range []string{shopmodules.Koala, shopmodules.Stripe} {
		if err := os.Mkdir(filepath.Join(root, id), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	koala := shopmodules.Entry{ID: shopmodules.Koala, Version: "1.0.0", Digest: strings.Repeat("a", 64)}
	stripe := shopmodules.Entry{ID: shopmodules.Stripe, Version: "1.1.0", Digest: strings.Repeat("b", 64)}
	if err := shopmodules.Save(root, []shopmodules.Entry{koala, stripe}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := replaceModule(root, &koala, nil, ""); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := shopmodules.Load(root)
	if err != nil || !reflect.DeepEqual(entries, []shopmodules.Entry{stripe}) {
		t.Fatalf("registry after removal: %+v (%v)", entries, err)
	}
	if err := replaceModule(root, nil, &koala, ""); err != nil {
		t.Fatal(err)
	}
	entries, err = shopmodules.Load(root)
	if err != nil || !reflect.DeepEqual(entries, []shopmodules.Entry{stripe, koala}) {
		t.Fatalf("registry after rollback: %+v (%v)", entries, err)
	}
	replacement := koala
	replacement.Installation = strings.Repeat("c", 64)
	if err := shopmodules.Save(root, []shopmodules.Entry{stripe, replacement}); err != nil {
		t.Fatal(err)
	}
	if err := replaceModule(root, nil, &koala, ""); err == nil {
		t.Fatal("rollback replaced a new installation")
	}
	entries, err = shopmodules.Load(root)
	if err != nil || !reflect.DeepEqual(entries, []shopmodules.Entry{stripe, replacement}) {
		t.Fatalf("registry after rejected rollback: %+v (%v)", entries, err)
	}
}

func TestManagedModuleStartupDistinguishesEnabledAndDisabledUnits(t *testing.T) {
	root := shortModuleRoot(t)
	lease, err := shopmodules.Init(root)
	if err != nil {
		t.Fatal(err)
	}
	lease.Close()
	modules := []shopmodules.Entry{
		{ID: shopmodules.Koala, Version: "1.0.0", Digest: strings.Repeat("a", 64), Enabled: true},
		{ID: shopmodules.Stripe, Version: "1.0.0", Digest: strings.Repeat("b", 64)},
	}
	if err := shopmodules.Save(root, modules); err != nil {
		t.Fatal(err)
	}
	s := managedServices{moduleRoot: root, modules: []string{"legacy.service"},
		managedModules: map[string]string{shopmodules.Koala: "koala.service", shopmodules.Stripe: "stripe.service"}}
	plan, err := s.planModules(true, "")
	if err != nil || !reflect.DeepEqual(plan.required, []string{"legacy.service", "koala.service"}) ||
		!reflect.DeepEqual(plan.inactive, []string{"stripe.service"}) {
		t.Fatalf("starts %v, stops %v, err %v", plan.required, plan.inactive, err)
	}
	koala := modules[0]
	if err := shopmodules.SetRequired(root, releaseagent.ModuleReadinessChange{
		ID: koala.ID, Digest: koala.Digest, Installation: koala.InstallationID(), Required: new(false),
	}); err != nil {
		t.Fatal(err)
	}
	plan, err = s.planModules(false, "")
	if err != nil || !reflect.DeepEqual(plan.optional, []string{"koala.service"}) || len(plan.checks) != 0 {
		t.Fatalf("optional unavailable module would block ordinary restart: %+v (%v)", plan, err)
	}
	for _, scope := range []struct {
		strict bool
		id     string
	}{{strict: true}, {id: koala.ID}} {
		plan, err = s.planModules(scope.strict, scope.id)
		if err != nil || !reflect.DeepEqual(plan.required, []string{"legacy.service", "koala.service"}) ||
			!reflect.DeepEqual(plan.checks, []shopmodules.Entry{koala}) {
			t.Fatalf("update or module restart would skip the required probe: %+v (%v)", plan, err)
		}
	}
}

func shortModuleRoot(t *testing.T) string {
	t.Helper()
	root, err := os.MkdirTemp("/tmp", "rp-module-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	return root
}
