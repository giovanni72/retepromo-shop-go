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
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/internal/releaseagent"
	"app/internal/shopmodules"
	"app/internal/shops"
	"app/models"
	"app/services"
	"app/tests"
)

func TestCentralAISettings(t *testing.T) {
	client := tests.NewAdmin(t)
	owner := client.Create(factories.User.State(factories.Admin))
	admin := client.ActingAs(&owner)
	services.From(admin.Context()).Network = &shops.Network{}
	admin.Get("/admin/shops/ai?domain=a.test&reference=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa").AssertNotFound()
	admin.PutJSON("/admin/shops/ai", map[string]any{"model": "external", "revision": 0, "version": 0}).AssertUnprocessable()
	admin.PostJSON("/admin/shops/ai/preview", map[string]any{"domain": "a.test", "reference": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}).AssertNotFound()
	admin.Get("/admin/settings/ai").AssertOK().AssertInertia("Admin/Settings/AI").
		AssertHeader("Cache-Control", "no-store").AssertProp("shopNetwork", true)
	admin.Get("/admin/ai-lab").AssertNotFound()
	services.From(admin.Context()).Managed = true
	admin.Get("/admin/settings/ai").AssertNotFound()
}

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
		AssertProp("inventory.modules.1.state", "not_installed").
		AssertProp("inventory.modules.4.id", shopmodules.PayPal)

	admin.PostJSON("/admin/settings/roles", map[string]any{
		"name": "Solo catalogo", "permissions": []string{"products.write"},
	}).AssertRedirect("/admin/settings/roles")
	role := catalogID(t, admin, "admin_roles", "name", "Solo catalogo")
	operator := client.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &role
	}))
	catalog := client.NewBrowser().ActingAs(&operator)
	catalog.Get(path).AssertForbidden()
	catalog.Get("/admin/shops/ai").AssertForbidden()
	catalog.PutJSON("/admin/shops/ai", map[string]any{}).AssertForbidden()
	catalog.PostJSON("/admin/shops/ai/preview", map[string]any{}).AssertForbidden()
	catalog.Get("/admin/shops").AssertForbidden()
	catalog.PostJSON("/admin/shops/nodes", nil).AssertForbidden()
	catalog.DeleteJSON("/admin/shops/nodes", nil).AssertForbidden()
	for _, url := range []string{"/admin/settings/ai", "/admin/plans", "/admin/plans/history", "/admin/shops/contract-history", "/admin/shops/resources"} {
		client.Get(url).AssertRedirect("/admin/login")
		catalog.Get(url).AssertForbidden()
		admin.Get(url).AssertNotFound()
	}
	for _, url := range []string{"/admin/shops/offer", "/admin/shops/contracts"} {
		catalog.PostJSON(url, map[string]any{}).AssertForbidden()
		admin.PostJSON(url, map[string]any{}).AssertNotFound()
	}
	catalog.PostJSON("/admin/plans", map[string]any{}).AssertForbidden()
	admin.PostJSON("/admin/plans", map[string]any{}).AssertNotFound()
	catalog.Get("/admin/shops/guide").AssertForbidden()
	catalog.Get("/admin/shops/database-history").AssertForbidden()
	catalog.PostJSON("/admin/shops/handovers", nil).AssertForbidden()
	catalog.PostJSON("/admin/shops/support", nil).AssertForbidden()
	catalog.PostJSON("/admin/shops/setup-access", nil).AssertForbidden()
	catalog.Get("/admin/shops/modules").AssertForbidden()
	catalog.PostJSON("/admin/shops/modules", nil).AssertForbidden()
	catalog.PostJSON("/admin/shops/deletions", nil).AssertForbidden()
	catalog.PostJSON("/admin/shops/setup-codes", nil).AssertForbidden()
	catalog.PostJSON("/admin/shops", nil).AssertForbidden()
	admin.Get("/admin/shops").AssertNotFound()
	admin.Get("/admin/shops/guide").AssertNotFound()
	const importPath = productsPath + "/import/koala"
	catalog.Get(importPath).AssertNotFound()
	catalog.PostJSON(importPath+"/brands", nil).AssertNotFound()
	admin.Get("/admin").AssertProp("koalaEnabled", false)
	for _, path := range []string{"/admin/catalog/import/koala", "/admin/settings/koala", "/admin/catalog/references/import/koala"} {
		admin.Get(path).AssertNotFound()
	}
	admin.PutJSON("/admin/settings/koala", nil).AssertNotFound()
	admin.PutJSON("/admin/settings/koala/ftp", nil).AssertNotFound()
	admin.PostJSON(importPath, nil).AssertNotFound()
	admin.PostJSON("/admin/catalog/references/import/koala", nil).AssertNotFound()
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
	var paymentRetry atomic.Bool
	attempt := strings.Repeat("b", 64)
	expected := releaseagent.ModuleProposal{ID: entry.ID, Action: releaseagent.ModuleEnable, Digest: entry.Digest}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /module-operations", func(w http.ResponseWriter, _ *http.Request) {
		proposal := expected
		if paymentRetry.Load() {
			proposal = releaseagent.ModuleProposal{ID: shopmodules.Stripe, Action: releaseagent.ModuleDisable, Enabled: true, Digest: entry.Digest}
		}
		_ = json.NewEncoder(w).Encode(releaseagent.ModuleStatus{Managed: []string{proposal.ID}, Accepting: true,
			Job:   &releaseagent.ModuleJob{Proposal: proposal, Phase: releaseagent.Failed},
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
	admin.Travel(2 * time.Minute)
	paymentRetry.Store(true)
	ctx := client.Context()
	now := date.Now(ctx)
	order, err := db.Table("shop_orders").InsertGetID(ctx, db.Values{"cart_id": 1, "cart_revision": 1, "created_at": now, "gross_cents": 1220, "snapshot": db.NewJSON(map[string]any{})})
	if err != nil {
		t.Fatal(err)
	}
	payment, err := db.Table("shop_payment_attempts").InsertGetID(ctx, db.Values{"order_id": order, "provider_id": shopmodules.Stripe,
		"provider_scope": "acct_fixture:test", "reference": "test-reference", "return_url": "https://example.test/receipt", "label": "Test", "currency": "EUR",
		"amount_cents": 1220, "expires_at": now.Add(time.Hour), "created_at": now})
	if err != nil {
		t.Fatal(err)
	}
	assertBlocked := func() {
		t.Helper()
		for _, action := range []string{releaseagent.ModuleDisable, releaseagent.ModuleRemove} {
			admin.PostJSON(operation, map[string]any{"id": shopmodules.Stripe, "action": action, "digest": entry.Digest,
				"enabled": action == releaseagent.ModuleDisable, "password": password}).AssertUnprocessable().AssertJSONPath("errors.action.0", "Completa i pagamenti e i rimborsi in corso prima di disabilitare o rimuovere il modulo.")
		}
		admin.PostJSON(retryPath, retry).AssertUnprocessable().AssertInvalid("attempt")
		if requests.Load() != 1 || retries.Load() != 2 {
			t.Fatal("operazione inoltrata con pagamenti o rimborsi aperti")
		}
	}
	assertBlocked()
	if _, err := db.Table("shop_payment_attempts").WhereEq("id", payment).Update(ctx, db.Values{"state": "paid", "intent_id": "pi_fixture", "session_id": "cs_fixture"}); err != nil {
		t.Fatal(err)
	}
	if err := db.Table("shop_payment_refunds").Insert(ctx, db.Values{"attempt_id": payment, "intent_id": "pi_fixture", "state": "review", "reference": "refund-fixture"}); err != nil {
		t.Fatal(err)
	}
	admin.PutJSON("/admin/settings", map[string]any{"module_install": map[string]any{"mode": "panel", "revision": 1, "password": password}}).AssertRedirect("/admin/settings")
	assertBlocked()
	if _, err := db.Table("shop_payment_refunds").WhereEq("attempt_id", payment).Update(ctx, db.Values{"state": "succeeded"}); err != nil {
		t.Fatal(err)
	}
	admin.PostJSON(retryPath, retry).AssertStatus(http.StatusAccepted)
	if retries.Load() != 3 {
		t.Fatal("il supervisore deve ricevere il nuovo tentativo dopo la chiusura del rimborso")
	}
}

func TestNodeMembershipRequiresOwnerPassword(t *testing.T) {
	client := tests.NewAdmin(t)
	const password = "test-node-password"
	hashed, err := hash.Make(client.Context(), password)
	if err != nil {
		t.Fatal(err)
	}
	owner := client.Create(factories.User.State(factories.Admin).State(func(_ *factory.Faker, user *models.User) {
		user.Password = hashed
	}))
	admin := client.ActingAs(&owner)
	services.From(admin.Context()).Network = &shops.Network{}
	payload := map[string]any{"id": "second", "name": "Nodo", "password": "errata"}
	admin.PostJSON("/admin/shops/nodes", payload).AssertUnprocessable().AssertJSONPath("errors.password.0", "Password non corretta.")
	admin.DeleteJSON("/admin/shops/nodes", payload).AssertUnprocessable().AssertJSONPath("errors.password.0", "Password non corretta.")
	payload["password"] = password
	admin.PostJSON("/admin/shops/nodes", payload).AssertUnprocessable().AssertJSONPath("errors.id.0", "Verifica profilo del nodo, versione dell’agente, instradamento, negozi e trasferimenti in sospeso.")
	admin.DeleteJSON("/admin/shops/nodes", payload).AssertUnprocessable().AssertJSONPath("errors.id.0", "Verifica profilo del nodo, versione dell’agente, instradamento, negozi e trasferimenti in sospeso.")
}
