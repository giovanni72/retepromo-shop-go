package feature_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/bootstrap"
	"app/database/factories"
	"app/internal/releaseagent"
	"app/internal/releasefeed"
	"app/internal/shopmodules"
	"app/models"
	"app/tests"
)

func TestMountedAdminModuleUploadLimit(t *testing.T) {
	admin := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	client := tests.New(t, laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		bootstrap.MountAdmin(options, admin)
	}))
	const path = "/admin/modules/packages"
	client.Upload(path, nil, webtest.FakeFile("package", "module.rpmodule", 128*1024)).AssertNoContent()
	client.Upload(path, nil, webtest.FakeFile("package", "module.rpmodule", 129*1024)).AssertStatus(413)
	client.PostBody(path, "application/octet-stream", make([]byte, (2<<20)+1)).AssertStatus(413)
	client.Upload("/admin/suppliers", nil, webtest.FakeFile("file", "catalog.zip", 17*1024)).AssertNoContent()
	client.Upload("/admin/files", nil, webtest.FakeFile("file", "other.bin", 3*1024)).AssertNoContent()
	client.Upload("/admin/files", nil, webtest.FakeFile("file", "other.bin", 17*1024)).AssertStatus(413)
}

func TestAdminPackageApprovalRequiresOwnerSessionAndPassword(t *testing.T) {
	root, err := os.MkdirTemp("/tmp", "rp-module-upload-")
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

	preview := releaseagent.PackagePreview{
		Token: strings.Repeat("a", 64), Version: "1.1.0", Platform: "linux/arm64", Signer: strings.Repeat("b", 64),
		Proposal: releaseagent.ModuleProposal{ID: shopmodules.Koala, Action: releaseagent.ModuleInstall, Digest: strings.Repeat("c", 64)},
	}
	var mutex sync.Mutex
	var owner string
	var approved, uploads, retries int
	retry := releaseagent.ModuleRetry{Attempt: strings.Repeat("d", 64)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /module-operations", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(releaseagent.ModuleStatus{Managed: []string{shopmodules.Koala}, Accepting: true, Packages: true,
			Job: &releaseagent.ModuleJob{Proposal: preview.Proposal, Phase: releaseagent.Failed}, Retry: &retry})
	})
	mux.HandleFunc("POST /module-packages/preview", func(w http.ResponseWriter, r *http.Request) {
		mutex.Lock()
		defer mutex.Unlock()
		size, err := io.Copy(io.Discard, r.Body)
		if err != nil || (size != 1024 && size != 128<<20) || r.Header.Get("Content-Type") != "application/octet-stream" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		owner = r.Header.Get(releaseagent.ModuleOwnerHeader)
		if !releasefeed.ValidDigest(owner) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		uploads++
		_ = json.NewEncoder(w).Encode(preview)
	})
	mux.HandleFunc("POST /module-operations/retry", func(w http.ResponseWriter, _ *http.Request) {
		mutex.Lock()
		defer mutex.Unlock()
		retries++
		w.WriteHeader(http.StatusAccepted)
	})
	mux.HandleFunc("POST /module-packages/approval", func(w http.ResponseWriter, r *http.Request) {
		mutex.Lock()
		defer mutex.Unlock()
		var approval releaseagent.PackageApproval
		if releaseagent.Decode(r.Body, &approval) != nil || approval.Token != preview.Token || approval.Owner != owner {
			w.WriteHeader(http.StatusConflict)
			return
		}
		approved++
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

	const upload = "/admin/modules/packages"
	const approvalPath = upload + "/approval"
	const password = "signed-module-test-password"
	payload := map[string]string{"token": preview.Token, "password": password}
	client.PostJSON(approvalPath, payload).AssertUnauthorized()

	hashed, err := hash.Make(client.Context(), password)
	if err != nil {
		t.Fatal(err)
	}
	account := client.Create(factories.User.State(factories.Admin).State(func(_ *factory.Faker, user *models.User) {
		user.Password = hashed
	}))
	admin := client.NewBrowser().ActingAs(&account)
	admin.Get("/admin/modules").AssertInertia("Admin/Modules").AssertProp("inventory.packages", true)
	admin.WithHeader("Accept", "application/json").Upload(upload, nil, webtest.FakeFile("package", "koala.rpmodule", 128*1024)).
		AssertOK().AssertJSONPath("token", preview.Token).AssertJSONPath("proposal.action", releaseagent.ModuleInstall).
		AssertJSONPath("signer_sha256", preview.Signer)

	admin.WithHeader("Accept", "application/json").Upload(upload, nil, webtest.FakeFile("package", "large.rpmodule", 128*1024+1)).
		AssertUnprocessable().AssertJSONPath("errors.package.0", "Seleziona un pacchetto modulo firmato fino a 128 MB.")

	payload["password"] = "wrong-package-password"
	admin.PostJSON(approvalPath, payload).AssertUnprocessable().AssertJSONPath("errors.password.0", "Password non corretta.")
	payload["password"] = password
	client.NewBrowser().ActingAs(&account).PostJSON(approvalPath, payload).AssertUnprocessable()

	const settings = "/admin/settings"
	const settingsTab = settings + "?section=modules"
	baseline := admin.Get(settingsTab).AssertProp("current.module_install.mode", "panel").AssertProp("current.module_install.revision", 0)
	form := url.Values{
		"_method": {"PUT"}, "section": {"modules"}, "module_install[mode]": {"cli"}, "module_install[revision]": {"0"},
		"module_install[password]": {"wrong-package-password"}, "identity[name]": {"Bozza modalità moduli"},
		"identity[revision]": {fmt.Sprint(baseline.Prop[int64]("current.identity.revision"))},
	}
	admin.Post(settings, form).AssertUnprocessable().AssertProp("pending.module_install.mode", "cli").
		AssertPropMissing("pending.module_install.password").AssertDontSee("wrong-package-password").
		AssertProp("issues", map[string][]string{"module_install.password": {"Password non corretta."}})
	admin.Get(settingsTab).AssertProp("current.identity.name", baseline.Prop[string]("current.identity.name")).
		AssertProp("current.module_install.mode", "panel")
	form.Set("module_install[password]", password)
	admin.Post(settings, form).AssertRedirect(settingsTab)
	admin.Get(settingsTab).AssertProp("current.module_install.mode", "cli").AssertProp("current.module_install.revision", 1).
		AssertProp("current.identity.name", "Bozza modalità moduli")
	admin.AssertDatabaseHas("operation_events", db.Values{"resource": "store_identity", "action": "UPDATE", "administrator_id": account.ID})
	admin.Get("/admin/modules").AssertProp("inventory.installation", "cli").AssertProp("inventory.packages", false).AssertPropMissing("inventory.retry")
	admin.WithHeader("Accept", "application/json").Upload(upload, nil, webtest.FakeFile("package", "koala.rpmodule", 1)).AssertForbidden()
	admin.PostJSON(approvalPath, payload).AssertForbidden()
	admin.PostJSON("/admin/modules/operations/retry", map[string]string{"attempt": retry.Attempt, "password": password}).AssertForbidden()
	form.Del("identity[name]")
	form.Del("identity[revision]")
	form.Set("module_install[mode]", "panel")
	admin.Post(settings, form).AssertUnprocessable().
		AssertProp("issues", map[string][]string{"module_install.revision": {"La modalità di installazione è cambiata. Riapri le impostazioni."}})
	form.Set("module_install[revision]", "1")
	admin.Post(settings, form).AssertRedirect(settingsTab)
	admin.PostJSON(approvalPath, payload).AssertUnprocessable().
		AssertJSONPath("errors.token.0", "L’anteprima è scaduta, il modulo è cambiato o c’è già un’operazione in corso.")
	admin.WithHeader("Accept", "application/json").Upload(upload, nil, webtest.FakeFile("package", "koala.rpmodule", 1)).AssertOK()
	admin.PostJSON(approvalPath, payload).AssertStatus(http.StatusAccepted).AssertJSONPath("phase", releaseagent.Queued)

	mutex.Lock()
	defer mutex.Unlock()
	if approved != 1 || uploads != 2 || retries != 0 {
		t.Fatalf("unexpected supervisor requests: %d approvals, %d uploads, %d retries", approved, uploads, retries)
	}
}
