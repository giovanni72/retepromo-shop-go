package feature_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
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

func TestAdminPublisherChangesRequireTheOwnerAndCurrentPassword(t *testing.T) {
	root, err := os.MkdirTemp("/tmp", "rp-publishers-")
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
	socket := filepath.Join(root, "control.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(socket, 0o600); err != nil {
		listener.Close()
		t.Fatal(err)
	}
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	key := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: raw}))
	fingerprint := shopmodules.Digest(public)
	var authorized atomic.Bool
	var calls atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("GET /module-operations", func(w http.ResponseWriter, _ *http.Request) {
		list := []string{}
		if authorized.Load() {
			list = append(list, fingerprint)
		}
		_ = json.NewEncoder(w).Encode(releaseagent.ModuleStatus{Managed: []string{shopmodules.Koala},
			Accepting: true, Publishers: &releaseagent.PublisherStatus{Fingerprints: list, Editable: true}})
	})
	mux.HandleFunc("POST /module-publishers", func(w http.ResponseWriter, r *http.Request) {
		var input releaseagent.PublisherKey
		if err := releaseagent.Decode(r.Body, &input); err != nil || strings.TrimSpace(input.PublicKey) != strings.TrimSpace(key) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		calls.Add(1)
		authorized.Store(true)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("DELETE /module-publishers", func(w http.ResponseWriter, r *http.Request) {
		var input releaseagent.PublisherFingerprint
		if err := releaseagent.Decode(r.Body, &input); err != nil || input.Fingerprint != fingerprint {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		calls.Add(1)
		authorized.Store(false)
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
	client := tests.NewAdmin(t, laraveltest.Env(map[string]string{
		shopmodules.RootEnv: moduleRoot, "RELEASE_UPDATE_SOCKET": socket,
	}))

	const path = "/admin/modules/publishers"
	const password = "publisher-fixture-password"
	input := map[string]string{"public_key": key, "password": password}
	client.PostJSON(path, input).AssertUnauthorized()
	hashed, err := hash.Make(client.Context(), password)
	if err != nil {
		t.Fatal(err)
	}
	account := client.Create(factories.User.State(factories.Admin).State(func(_ *factory.Faker, user *models.User) {
		user.Password = hashed
	}))
	admin := client.NewBrowser().ActingAs(&account)
	admin.Get("/admin/modules").AssertInertia("Admin/Modules").AssertProp("inventory.publishers.editable", true)
	admin.PostJSON("/admin/settings/roles", map[string]any{
		"name": "Monitoraggio", "permissions": []string{"operations.read"},
	}).AssertRedirect("/admin/settings/roles")
	role := catalogID(t, admin, "admin_roles", "name", "Monitoraggio")
	operator := client.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &role
	}))
	reader := client.NewBrowser().ActingAs(&operator)
	reader.Get("/admin/modules").AssertInertia("Admin/Modules").AssertPropMissing("inventory.publishers")
	reader.PostJSON(path, input).AssertForbidden()
	reader.DeleteJSON(path+"/"+fingerprint, map[string]string{"password": password}).AssertForbidden()
	admin.PostJSON(path, map[string]string{"public_key": "not a public key", "password": password}).
		AssertUnprocessable().AssertJSONPath("errors.public_key.0", "Incolla una chiave pubblica Ed25519 in formato PEM.")
	admin.PostJSON(path, map[string]string{"public_key": key, "password": "incorretta"}).
		AssertUnprocessable().AssertJSONPath("errors.password.0", "Password non corretta.")
	if calls.Load() != 0 {
		t.Fatal("an unauthorized mutation reached the supervisor")
	}

	admin.PostJSON(path, input).AssertNoContent()
	admin.GetJSON("/admin/modules").AssertOK().AssertJSONPath("publishers.fingerprints.0", fingerprint)
	admin.DeleteJSON(path+"/"+fingerprint, map[string]string{"password": password}).AssertNoContent()
	if authorized.Load() || calls.Load() != 2 {
		t.Fatal("authorization and revocation were not applied")
	}
}
