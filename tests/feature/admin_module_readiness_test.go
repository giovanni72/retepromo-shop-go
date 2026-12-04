package feature_test

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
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

func TestAdminCanChangeModuleReadinessWithoutRestart(t *testing.T) {
	root, err := os.MkdirTemp("/tmp", "rp-module-readiness-")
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
	entry := shopmodules.Entry{ID: shopmodules.Koala, Version: "1.0.0", Digest: strings.Repeat("a", 64), Enabled: true}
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
	mux := http.NewServeMux()
	mux.HandleFunc("GET /module-operations", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(releaseagent.ModuleStatus{Managed: []string{entry.ID}, Accepting: true})
	})
	mux.HandleFunc("PUT /module-readiness", func(w http.ResponseWriter, r *http.Request) {
		var change releaseagent.ModuleReadinessChange
		if err := releaseagent.Decode(r.Body, &change); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if err := shopmodules.SetRequired(moduleRoot, change); err != nil {
			w.WriteHeader(http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusNoContent)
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

	env := laraveltest.Env(map[string]string{shopmodules.RootEnv: moduleRoot, "RELEASE_UPDATE_SOCKET": socket})
	shop := tests.New(t, env)
	client := tests.AdminOnSharedDatabase(t, shop, env)
	const health = "/health/ready"
	const modules = "/admin/modules"
	const path = "/admin/modules/readiness"
	const password = "test-module-readiness-password"
	payload := map[string]any{"id": entry.ID, "digest": entry.Digest, "installation": entry.InstallationID(), "required": false, "password": password}

	shop.Get(health).AssertStatus(http.StatusServiceUnavailable)
	client.PutJSON(path, payload).AssertUnauthorized()
	hashed, err := hash.Make(client.Context(), password)
	if err != nil {
		t.Fatal(err)
	}
	owner := client.Create(factories.User.State(factories.Admin).State(func(_ *factory.Faker, user *models.User) {
		user.Password = hashed
	}))
	admin := client.NewBrowser().ActingAs(&owner)
	admin.Get(modules).AssertInertia("Admin/Modules").
		AssertProp("inventory.modules.1.state", "unavailable").
		AssertProp("inventory.modules.1.required", true).
		AssertProp("inventory.modules.1.readiness.installation", entry.InstallationID())
	admin.PostJSON("/admin/settings/roles", map[string]any{
		"name": "Monitoraggio", "permissions": []string{"operations.read"},
	}).AssertRedirect("/admin/settings/roles")
	role := catalogID(t, admin, "admin_roles", "name", "Monitoraggio")
	operator := client.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &role
	}))
	reader := client.NewBrowser().ActingAs(&operator)
	reader.Get(modules).AssertInertia("Admin/Modules").AssertPropMissing("inventory.modules.1.readiness")
	reader.PutJSON(path, payload).AssertForbidden()
	payload["password"] = "wrong-password"
	admin.PutJSON(path, payload).AssertUnprocessable().AssertJSONPath("errors.password.0", "Password non corretta.")
	shop.Get(health).AssertStatus(http.StatusServiceUnavailable)

	payload["password"] = password
	admin.PutJSON(path, payload).AssertNoContent()
	shop.Get(health).AssertOK().AssertSee("ready")
	admin.GetJSON(modules).AssertOK().AssertJSONPath("modules.1.required", false).AssertJSONPath("modules.1.state", "unavailable")

	payload["required"] = true
	admin.PutJSON(path, payload).AssertNoContent()
	shop.Get(health).AssertStatus(http.StatusServiceUnavailable)
}
