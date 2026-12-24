package main

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"app/internal/shopmodules"
)

func moduleInstallFixture(t *testing.T, extra string) firstInstall {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "rp-inst-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	var i firstInstall
	i.root = filepath.Join(dir, "control")
	i.env = filepath.Join(dir, "store.env")
	i.tool = filepath.Join(dir, "shop-release")
	i.media = filepath.Join(dir, "media")
	i.unitDir = filepath.Join(dir, "units")
	i.supervisorRoot = filepath.Join(dir, "supervisor")
	i.services = initialServices()
	i.services.probe = &url.URL{Scheme: "http", Host: "localhost"}
	if err = os.Mkdir(i.supervisorRoot, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(i.env, []byte("APP_KEY=example\nDATABASE_URL=postgres://localhost/shop\nCATALOG_MEDIA_ROOT="+i.media+"\n"+extra), 0600); err != nil {
		t.Fatal(err)
	}
	i.spec, err = readDeploymentEnv(i.env)
	if err != nil {
		t.Fatal(err)
	}
	return i
}

func TestFirstInstallModuleRegistry(t *testing.T) {
	i := moduleInstallFixture(t, "")
	digest := i.spec.digest
	if err := i.planModules(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(i.services.moduleRoot); !os.IsNotExist(err) {
		t.Fatal("dry run wrote registry")
	}
	if err := i.prepareModules(); err != nil {
		t.Fatal(err)
	}
	if i.spec.digest != digest || i.spec.values[modulePublisherEditsEnv] != "true" {
		t.Fatal("unexpected configuration")
	}
	if entries, err := shopmodules.Load(i.spec.values[shopmodules.RootEnv]); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
	publishers, err := (&updateSupervisor{env: i.env, root: i.root, units: i.services}).modulePublishers()
	if err != nil || !publishers.editable || len(publishers.keys) != 0 {
		t.Fatal(publishers, err)
	}
	config, err := i.writeLauncherConfig()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(config)
	var launcher struct {
		Managed map[string]string `json:"managed_modules"`
	}
	if err != nil || json.Unmarshal(raw, &launcher) != nil {
		t.Fatal("launcher config")
	}
	if _, err := i.writeUnits(config); err != nil {
		t.Fatal(err)
	}
	for _, def := range shopmodules.Builtins() {
		raw, err := os.ReadFile(filepath.Join(i.unitDir, launcher.Managed[def.ID]))
		if err != nil || !strings.Contains(string(raw), "ExecCondition=") || !strings.Contains(string(raw), def.ID) || !strings.Contains(string(raw), "--release-root") {
			t.Fatal(def.ID, err)
		}
	}
	if slices.Contains(i.enabledUnits(), installKoalaQueueUnit) || slices.Contains(i.services.writers, installKoalaQueueUnit) {
		t.Fatal("Koala worker must not be started independently")
	}
	koalaUnit := launcher.Managed["koala-import"]
	module, err := os.ReadFile(filepath.Join(i.unitDir, koalaUnit))
	if err != nil || !strings.Contains(string(module), "Wants="+installKoalaQueueUnit+"\n") {
		t.Fatal("Koala must start the dedicated worker", err)
	}
	worker, err := os.ReadFile(filepath.Join(i.unitDir, installKoalaQueueUnit))
	if err != nil || !strings.Contains(string(worker), "After="+koalaUnit+"\n") ||
		!strings.Contains(string(worker), "BindsTo="+koalaUnit+"\n") || !strings.Contains(string(worker), "PartOf="+koalaUnit+"\n") ||
		!strings.Contains(string(worker), `"--queue=koala"`) {
		t.Fatal("Koala worker must follow the module lifecycle and consume the Koala queue", err)
	}
	if slices.Contains(i.enabledUnits(), installSupplierQueueUnit) || slices.Contains(i.services.writers, installSupplierQueueUnit) {
		t.Fatal("Supplier worker must not be started independently")
	}
	supplierUnit := launcher.Managed["suppliers"]
	module, err = os.ReadFile(filepath.Join(i.unitDir, supplierUnit))
	if err != nil || !strings.Contains(string(module), "Wants="+installSupplierQueueUnit+"\n") {
		t.Fatal("Supplier must start the dedicated worker", err)
	}
	worker, err = os.ReadFile(filepath.Join(i.unitDir, installSupplierQueueUnit))
	if err != nil || !strings.Contains(string(worker), "After="+supplierUnit+"\n") ||
		!strings.Contains(string(worker), "BindsTo="+supplierUnit+"\n") || !strings.Contains(string(worker), "PartOf="+supplierUnit+"\n") ||
		!strings.Contains(string(worker), `"--queue=suppliers"`) {
		t.Fatal("Supplier worker must follow the module lifecycle and consume the Supplier queue", err)
	}
	if err := i.planModules(); err == nil {
		t.Fatal("existing registry accepted")
	}
}

func TestFirstInstallModulesRespectPolicyAndChanges(t *testing.T) {
	i := moduleInstallFixture(t, "SHOP_MODULE_MANAGE_PUBLISHERS=false")
	if err := i.planModules(); err != nil {
		t.Fatal(err)
	}
	if err := i.prepareModules(); err != nil {
		t.Fatal(err)
	}
	if i.spec.values[modulePublisherEditsEnv] != "false" {
		t.Fatal("policy changed")
	}
	i = moduleInstallFixture(t, "")
	if err := i.planModules(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(i.env, append(i.spec.raw, []byte("OTHER=value")...), 0600); err != nil {
		t.Fatal(err)
	}
	if err := i.prepareModules(); err == nil {
		t.Fatal("concurrent change lost")
	}
}

func TestFirstInstallDoesNotTrustExistingPublisherDirectoryByDefault(t *testing.T) {
	i := moduleInstallFixture(t, "")
	dir := filepath.Join(filepath.Dir(i.root), "module-publishers")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := i.planModules(); err == nil {
		t.Fatal("pre-existing publisher directory accepted without explicit configuration")
	}
	i.spec.values[modulePublishersEnv] = dir
	if err := i.planModules(); err != nil {
		t.Fatal(err)
	}
	i.spec.values[shopmodules.RootEnv] = i.media
	if err := i.planModules(); err == nil {
		t.Fatal("media directory accepted as module registry")
	}
}
