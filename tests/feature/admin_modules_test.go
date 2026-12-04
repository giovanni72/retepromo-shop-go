package feature_test

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"go.laravel.com/factory"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/internal/releaseagent"
	"app/internal/shopmodules"
	"app/models"
	"app/tests"
)

func TestAdminModuleInventoryRequiresOperationsAccess(t *testing.T) {
	client := tests.NewAdmin(t, laraveltest.Env(map[string]string{shopmodules.RootEnv: ""}))
	const path = "/admin/modules"

	client.Get(path).AssertRedirect("/admin/login")
	owner := client.Create(factories.User.State(factories.Admin))
	admin := client.NewBrowser().ActingAs(&owner)
	admin.Get(path).AssertOK().AssertInertia("Admin/Modules").
		AssertHeader("Cache-Control", "no-store").
		AssertProp("inventory.registry", "unconfigured").
		AssertProp("inventory.modules.0.id", shopmodules.Stripe).
		AssertProp("inventory.modules.0.state", "not_installed").
		AssertProp("inventory.modules.1.id", shopmodules.Koala).
		AssertProp("inventory.modules.1.state", "not_installed")

	admin.PostJSON("/admin/settings/roles", map[string]any{
		"name": "Solo catalogo", "permissions": []string{"products.write"},
	}).AssertRedirect("/admin/settings/roles")
	role := catalogID(t, admin, "admin_roles", "name", "Solo catalogo")
	operator := client.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &role
	}))
	catalog := client.NewBrowser().ActingAs(&operator)
	catalog.Get(path).AssertForbidden()
	const importPath = productsPath + "/import/koala"
	catalog.Get(importPath).AssertProp("moduleEnabled", false)
	catalog.PostJSON(importPath+"/brands", nil).AssertUnprocessable().
		AssertJSONPath("errors.brand_id.0", "Abilita il modulo Importazione Koala per leggere la sorgente.")
}

func TestKoalaModuleInventoryReportsLiveInstalledVersion(t *testing.T) {
	localKoalaFixture(t, "KOALA_TEST_FILE", "koala_reader")
	env := laraveltest.Env(map[string]string{shopmodules.RootEnv: koalaModuleRoot(t)})
	shop := tests.New(t, env)
	shop.Get("/health/ready").AssertOK()
	admin := tests.AdminOnSharedDatabase(t, shop, env)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin.ActingAs(&owner).Get("/admin/modules").AssertOK().AssertInertia("Admin/Modules").
		AssertProp("inventory.registry", "ready").
		AssertProp("inventory.modules.1.id", shopmodules.Koala).
		AssertProp("inventory.modules.1.state", "ready").
		AssertPropMissing("inventory.modules.1.settings")
}

func TestAdminModuleChangesAndRetriesRequireOwnerAndCurrentPassword(t *testing.T) {
	root, err := os.MkdirTemp("/tmp", "rp-admin-module-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	moduleRoot := filepath.Join(root, "modules")
	lease, err := shopmodules.Init(moduleRoot)
	if err != nil {
		t.Fatal(err)
	}
	lease.Close()
	entry := shopmodules.Entry{ID: shopmodules.Koala, Version: "1.0.0", Digest: strings.Repeat("a", 64)}
	if err := shopmodules.Save(moduleRoot, []shopmodules.Entry{entry}); err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(root, "control.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(socket, 0o600); err != nil {
		listener.Close()
		t.Fatal(err)
	}
	var requests, retries atomic.Int32
	attempt := strings.Repeat("b", 64)
	expected := releaseagent.ModuleProposal{ID: entry.ID, Action: releaseagent.ModuleEnable, Digest: entry.Digest}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /module-operations", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(releaseagent.ModuleStatus{Managed: []string{entry.ID}, Accepting: true,
			Job:   &releaseagent.ModuleJob{Proposal: expected, Phase: releaseagent.Failed},
			Retry: &releaseagent.ModuleRetry{Attempt: attempt}})
	})
	mux.HandleFunc("POST /module-operations", func(w http.ResponseWriter, r *http.Request) {
		var proposal releaseagent.ModuleProposal
		if err := releaseagent.Decode(r.Body, &proposal); err != nil || proposal != expected {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		requests.Add(1)
		w.WriteHeader(http.StatusAccepted)
	})
	mux.HandleFunc("POST /module-operations/retry", func(w http.ResponseWriter, r *http.Request) {
		var input releaseagent.ModuleRetry
		if releaseagent.Decode(r.Body, &input) != nil || input.Attempt != attempt {
			w.WriteHeader(http.StatusConflict)
			return
		}
		retries.Add(1)
		w.WriteHeader(http.StatusAccepted)
	})
	server := &http.Server{Handler: mux}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = server.Serve(listener)
	}()
	t.Cleanup(func() {
		_ = server.Close()
		<-done
	})
	client := tests.NewAdmin(t, laraveltest.Env(map[string]string{
		shopmodules.RootEnv: moduleRoot, "RELEASE_UPDATE_SOCKET": socket,
	}))

	const operation = "/admin/modules/operations"
	const password = "module-test-password"
	const inventory = "/admin/modules"
	payload := map[string]any{"id": entry.ID, "action": releaseagent.ModuleEnable, "digest": entry.Digest, "enabled": false, "password": password}
	const retryPath = operation + "/retry"
	retry := map[string]string{"attempt": attempt, "password": password}
	client.PostJSON(retryPath, retry).AssertUnauthorized()
	client.PostJSON(operation, payload).AssertUnauthorized()

	hashed, err := hash.Make(client.Context(), password)
	if err != nil {
		t.Fatal(err)
	}
	owner := client.Create(factories.User.State(factories.Admin).State(func(_ *factory.Faker, user *models.User) {
		user.Password = hashed
	}))
	admin := client.NewBrowser().ActingAs(&owner)
	admin.Get(inventory).AssertInertia("Admin/Modules").
		AssertProp("inventory.modules.1.actions.0.action", releaseagent.ModuleEnable).
		AssertProp("inventory.modules.1.actions.0.digest", entry.Digest).
		AssertProp("inventory.retry.attempt", attempt)
	admin.GetJSON(inventory).AssertOK().AssertJSONPath("modules.1.actions.0.action", releaseagent.ModuleEnable)

	admin.PostJSON("/admin/settings/roles", map[string]any{
		"name": "Monitoraggio", "permissions": []string{"operations.read"},
	}).AssertRedirect("/admin/settings/roles")
	role := catalogID(t, admin, "admin_roles", "name", "Monitoraggio")
	operator := client.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &role
	}))
	reader := client.NewBrowser().ActingAs(&operator)
	reader.Get(inventory).AssertInertia("Admin/Modules").AssertPropMissing("inventory.modules.1.actions").
		AssertPropMissing("inventory.retry")
	reader.PostJSON(retryPath, retry).AssertForbidden()
	admin.PostJSON(retryPath, map[string]string{"attempt": attempt, "password": "wrong-password"}).
		AssertUnprocessable().AssertJSONPath("errors.password.0", "Password non corretta.")
	reader.PostJSON(operation, payload).AssertForbidden()
	payload["password"] = "wrong-password"
	admin.PostJSON(operation, payload).AssertUnprocessable().AssertJSONPath("errors.password.0", "Password non corretta.")
	if requests.Load() != 0 || retries.Load() != 0 {
		t.Fatal("an unauthenticated operation reached the supervisor")
	}

	payload["password"] = password
	admin.PostJSON(operation, payload).AssertStatus(http.StatusAccepted).AssertJSONPath("phase", releaseagent.Queued)
	admin.PostJSON(retryPath, map[string]string{"attempt": strings.Repeat("c", 64), "password": password}).
		AssertUnprocessable().AssertJSONPath("errors.attempt.0", "L’operazione non può più essere riprovata. Aggiorna lo stato dei moduli.")
	admin.PostJSON(retryPath, retry).AssertStatus(http.StatusAccepted).AssertJSONPath("phase", releaseagent.Queued)
	admin.PutJSON("/admin/settings", map[string]any{"module_install": map[string]any{"mode": "cli", "revision": 0, "password": password}}).
		AssertRedirect("/admin/settings")
	admin.Get(inventory).AssertProp("inventory.installation", "cli").AssertProp("inventory.retry.attempt", attempt)
	admin.PostJSON(retryPath, retry).AssertStatus(http.StatusAccepted)
	if requests.Load() != 1 || retries.Load() != 2 {
		t.Fatal("the supervisor did not accept exactly the confirmed operation and retry")
	}
}
