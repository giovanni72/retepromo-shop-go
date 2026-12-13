package main

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/internal/releaseagent"
	"app/internal/releasecontrol"
	"app/internal/shopmodules"
	"app/models"
	"app/services"
	"app/tests"
)

// tests/configurator-pilot.sh builds native signed packages. The test drives the
// panel routes and supervisor primitives, launching local processes without systemd.
func TestConfiguratorPilot(t *testing.T) {
	dir := os.Getenv("CONFIGURATOR_PILOT_DIR")
	if dir == "" {
		t.Skip("run tests/configurator-pilot.sh")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	root := shortModuleRoot(t)
	modules := filepath.Join(root, "modules")
	lock, err := shopmodules.Init(modules)
	check(err)
	lock.Close()
	lease, err := releasecontrol.Acquire(root, true, true)
	check(err)
	lease.Close()
	digest := strings.Repeat("a", 64)
	active := releasecontrol.Release{Directory: "release", Version: "1.0.0", Channel: "stable", Sequence: 1, FeedSHA256: digest, ManifestSHA256: digest, BinarySHA256: digest}
	check(releasecontrol.Save(root, releasecontrol.State{Format: 1, ConfigSHA256: digest, Active: active}))
	check(os.Symlink(linkTarget(active), filepath.Join(root, "current")))
	s := &updateSupervisor{root: root, env: filepath.Join(root, "shop.env"), channel: "stable", wake: make(chan struct{}, 1), units: managedServices{moduleRoot: modules, managedModules: map[string]string{shopmodules.Configurator: "pilot.service"}}}
	settings := fmt.Sprintf("APP_KEY=fixture\nCATALOG_MEDIA_ROOT=%s\nDATABASE_URL=postgres://fixture\nSHOP_MODULE_ROOT=%s\nSHOP_MODULE_PUBLISHERS_DIR=%s\n", filepath.Join(root, "media"), modules, filepath.Join(dir, "publishers"))
	check(os.WriteFile(s.env, []byte(settings), 0600))
	socket := filepath.Join(root, "control.sock")
	listener, err := net.Listen("unix", socket)
	check(err)
	check(os.Chmod(socket, 0600))
	server := &http.Server{Handler: s.routes()}
	go server.Serve(listener)
	t.Cleanup(func() { server.Close() })
	env := laraveltest.Env(map[string]string{shopmodules.RootEnv: modules, "RELEASE_UPDATE_SOCKET": socket, "SHOP_CONFIGURATOR": "absent"})
	shop := tests.New(t, env)
	client := tests.AdminOnSharedDatabase(t, shop, env)
	const password = "signed-module-test-password"
	hashed, err := hash.Make(client.Context(), password)
	check(err)
	account := client.Create(factories.User.State(factories.Admin).State(func(_ *factory.Faker, user *models.User) { user.Password = hashed }))
	admin := client.NewBrowser().ActingAs(&account)
	const panel = "/admin/modules"
	admin.Get(panel).AssertProp("inventory.packages", true)
	ctx := shop.Context()
	insert := func(table string, data db.Values) int64 {
		t.Helper()
		id, err := db.Table(table).InsertGetID(ctx, data)
		check(err)
		return id
	}
	tax, err := db.Table("catalog_tax_classes").WhereEq("name", "IVA 22% · IT").Value[int64](ctx, "id")
	check(err)
	now := date.Now(ctx)
	id := insert("catalog_products", db.Values{"name": "Polo", "model": "TEST", "slug": "polo", "status": "published", "stock": 5, "tax_class_id": tax, "created_at": now, "updated_at": now})
	axis := insert("catalog_options", db.Values{"name": "Colore"})
	val := insert("catalog_option_values", db.Values{"name": "Nero", "option_id": axis})
	check(db.Table("catalog_product_options").Insert(ctx, db.Values{"option_id": axis, "product_id": id, "position": 1}))
	variant := insert("catalog_variants", db.Values{"product_id": id, "sku": "NER", "price_cents": 1200, "stock": 100, "value_ids": db.NewJSON([]int64{val}), "created_at": now, "updated_at": now})
	product := fmt.Sprintf("/products/polo?value_1=%d", val)
	job := func() moduleJournal {
		t.Helper()
		j, err := readModuleJournal(root)
		check(err)
		if j == nil {
			t.Fatal("missing job")
		}
		return *j
	}
	upload := func(version string) moduleJournal {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(dir, "product-configurator-"+version+"-"+runtime.GOOS+"-"+runtime.GOARCH+".rpmodule"))
		check(err)
		preview := admin.WithHeader("Accept", "application/json").Upload(panel+"/packages", nil, webtest.File{Field: "package", Name: "pilot.rpmodule", Content: raw}).AssertOK().JSON[releaseagent.PackagePreview]()
		admin.PostJSON(panel+"/packages/approval", map[string]string{"password": password, "token": preview.Token}).AssertStatus(202)
		return job()
	}
	activate := func(j moduleJournal) *shopmodules.Entry {
		t.Helper()
		var stage string
		var err error
		if j.Package != nil {
			stage, err = s.stageApprovedPackage(j)
		} else {
			_, err = s.prepareInstalledModule(j)
		}
		check(err)
		check(s.activateModule(active, j, stage))
		check(s.recordModule(j, releaseagent.Succeeded))
		return j.after()
	}
	start := func(entry *shopmodules.Entry) func() {
		t.Helper()
		cmd := exec.Command(filepath.Join(dir, "shop-module"), "run", "--root", modules, "--id", shopmodules.Configurator)
		cmd.Stderr = os.Stderr
		check(cmd.Start())
		stop := func() {
			if cmd.ProcessState == nil {
				cmd.Process.Signal(os.Interrupt)
				cmd.Wait()
			}
		}
		t.Cleanup(stop)
		probes, err := s.units.moduleProbes([]shopmodules.Entry{*entry})
		check(err)
		deadline := time.Now().Add(8 * time.Second)
		for !checkModuleProbes(t.Context(), probes) && time.Now().Before(deadline) {
			time.Sleep(50 * time.Millisecond)
		}
		if len(probes) != 1 || !checkModuleProbes(t.Context(), probes) {
			t.Fatal("module not ready")
		}
		settings := map[string]string{shopmodules.RootEnv: modules}
		if strings.HasPrefix(entry.Version, "1.") {
			settings["SHOP_CONFIGURATOR"] = "absent"
		}
		fresh := services.New(config.NewEnv(settings), nil)
		if !fresh.ModulesReady(ctx) || fresh.ModuleConfigurator == nil {
			t.Fatal("missing module on startup")
		}
		module := fresh.ModuleConfigurator
		services.From(ctx).ModuleConfigurator = module
		services.From(client.Context()).ModuleConfigurator = module
		if strings.HasPrefix(entry.Version, "1.") {
			page := shop.Get(product).AssertProp("productExtension.version", entry.Version).AssertProp("configurator", nil)
			inventory := admin.Get(panel).AssertProp("inventory.modules.2.state", "ready").AssertProp("inventory.modules.2.extension.digest", entry.Digest)
			check(os.WriteFile(filepath.Join(dir, entry.Version+"-product.html"), []byte(page.Body), 0600))
			check(os.WriteFile(filepath.Join(dir, entry.Version+"-admin.html"), []byte(inventory.Body), 0600))
		}
		if strings.HasPrefix(entry.Version, "3.") {
			if fresh.ConfiguratorState(ctx) != "ready" {
				t.Fatal("enabled configuration was not auto-detected")
			}
			for _, surface := range []*laraveltest.Client{shop, admin} {
				services.From(surface.Context()).Configurator = fresh.Configurator
			}
		}
		check(os.MkdirAll(filepath.Join(dir, entry.Digest), 0700))
		base := "/module-assets/product-configurator/" + entry.Digest + "/"
		shop.Get(base + "unknown").AssertNotFound()
		for _, file := range []string{"pilot.js", "pilot.css"} {
			asset := shop.Get(base+file).AssertOK().AssertHeader("Cache-Control", "private, max-age=31536000, immutable")
			adminAsset := admin.Get("/admin" + base + file).AssertOK()
			if (asset.Body == adminAsset.Body) != strings.HasPrefix(entry.Version, "1.") {
				t.Fatal("asset mismatch")
			}
			if file == "pilot.js" && strings.HasPrefix(entry.Version, "3.") {
				if len(asset.Body) > 90000 || strings.Contains(asset.Body, "data:image/") {
					t.Fatal("storefront bundle budget exceeded")
				}
				shop.Get(base + "admin.js").AssertNotFound()
				shop.Get(base+"003.webp").AssertOK().AssertHeader("Content-Type", "image/webp")
			}
			check(os.WriteFile(filepath.Join(dir, entry.Digest, file), []byte(asset.Body), 0600))
		}
		return stop
	}
	installed := activate(upload("1.0.0"))
	operate := func(entry *shopmodules.Entry, action string) *shopmodules.Entry {
		t.Helper()
		admin.PostJSON(panel+"/operations", map[string]any{"id": entry.ID, "digest": entry.Digest, "enabled": entry.Enabled, "action": action, "password": password}).AssertStatus(202)
		return activate(job())
	}
	a := operate(installed, releaseagent.ModuleEnable)
	stop := start(a)
	check(os.WriteFile(filepath.Join(dir, "catalog.html"), []byte(shop.Get("/products").AssertOK().Body), 0600))
	stop()
	shop.Get(product).AssertProp("productExtension", nil).AssertProp("variants.0.available", true)
	shop.Get("/module-assets/product-configurator/" + a.Digest + "/pilot.js").AssertStatus(503)
	shop.PostJSON("/cart/items", map[string]any{"product_id": id, "variant_id": variant, "quantity": 1}).AssertRedirect("/cart?country=IT").AssertProp("cartQuantity", 1)
	admin.Get(panel).AssertProp("inventory.modules.2.state", "unavailable")
	b := activate(upload("1.1.0"))
	stop = start(b)
	shop.Get("/module-assets/product-configurator/" + a.Digest + "/pilot.js").AssertNotFound()
	bad := upload("1.2.0")
	_, err = s.stageApprovedPackage(bad)
	if !errors.Is(err, shopmodules.ErrContract) {
		t.Fatalf("expected incompatible package, got %v", err)
	}
	check(s.finishModule(bad, releaseagent.Failed, err))
	admin.Get(panel).AssertProp("inventory.job.incompatible", true)
	shop.Get(product).AssertProp("productExtension.version", b.Version)
	stop()
	check(s.changeModule(active, b, a, ""))
	stop = start(a)
	stop()
	rulesEntry := activate(upload("3.0.0"))
	stop = start(rulesEntry)
	runtime := services.New(config.NewEnv(map[string]string{shopmodules.RootEnv: modules, "SHOP_CONFIGURATOR": "module"}), nil)
	if !runtime.ModulesReady(ctx) || !runtime.Configurator.External() {
		t.Fatal("rules not available after restart")
	}
	services.From(ctx).Configurator = runtime.Configurator
	services.From(client.Context()).Configurator = runtime.Configurator
	admin.Get(panel).AssertProp("inventory.modules.2.pricing_engine", true).AssertPropMissing("inventory.modules.2.extension")
	shop.Get(product).AssertProp("productExtension", nil).AssertProp("configurator.sample_sku", "NER")
	lines := []map[string]any{{"variant_id": variant, "quantity": 2}}
	shop.WithHeader("X-Configurator-Version", a.Digest).PostJSON("/products/polo/quote", map[string]any{"lines": lines}).AssertStatus(409)
	shop.PostJSON("/cart/configurations", map[string]any{}).AssertStatus(409)
	admin.WithHeader("X-Configurator-Version", b.Digest).PostJSON("/admin/catalog/customizations/codes", map[string]any{}).AssertStatus(409)
	admin.WithHeader("X-Configurator-Version", b.Digest).PutJSON("/admin/settings/artwork", map[string]any{}).AssertStatus(409)
	shop.Get("/module-assets/product-configurator/" + rulesEntry.Digest + "/current").AssertOK()
	browserConfigurator(t, shop.NewBrowser(), admin, id, product)
	shop = shop.WithHeader("X-Configurator-Version", rulesEntry.Digest)
	response := shop.PostJSON("/products/polo/quote", map[string]any{"lines": lines}).AssertOK().AssertJSONPath("goods_gross", "2400").AssertJSONPath("rules_version", 1)
	revision := response.JSON[struct {
		Revision string `json:"revision"`
	}]().Revision
	if revision == "" {
		t.Fatal("missing quote revision")
	}
	shop.PostJSON("/cart/configurations", map[string]any{"lines": lines, "revision": revision, "product_id": id, "country": "IT", "currency": "EUR", "total_gross": "2400", "request_key": "0123456789abcdef0123456789abcdef"}).AssertRedirect("/cart?country=IT")
	var orders []int64
	if os.Getenv("CONFIGURATOR_BROWSER") == "1" {
		path := configuratorCheckout(t, admin)
		orders = append(orders, configuratorOrder(t, shop, path, rulesEntry.Digest, id, variant, 300))
		admin.PutJSON(panel+"/readiness", map[string]any{"id": rulesEntry.ID, "digest": rulesEntry.Digest, "installation": rulesEntry.InstallationID(), "required": false, "password": password}).AssertStatus(204)
		stop()
		if !runtime.ModulesReady(ctx) || runtime.ConfiguratorState(ctx) == "ready" {
			t.Fatal("optional outage")
		}
		admin.Travel(2 * time.Minute)
		upgrade := activate(upload("3.1.0"))
		stop = start(upgrade)
		browserConfigurator(t, shop.NewBrowser(), admin, id, product, "Preventivo di prova B")
		shop.PostJSON("/products/polo/quote", map[string]any{"lines": lines}).AssertStatus(409)
		orders = append(orders, configuratorOrder(t, shop, path, upgrade.Digest, id, variant, 400))
		stop()
		check(s.changeModule(active, upgrade, rulesEntry, ""))
		stop = start(rulesEntry)
		browserConfigurator(t, shop.NewBrowser(), admin, id, product, "Calcola preventivo")
		shop.PostJSON("/products/polo/quote", map[string]any{"lines": lines}).AssertOK().AssertJSONPath("options.0.gross", "300")
	}
	stop()
	disabled := operate(rulesEntry, releaseagent.ModuleDisable)
	admin.Get(panel).AssertProp("inventory.modules.2.state", "disabled")
	operate(disabled, releaseagent.ModuleRemove)
	admin.Get(panel).AssertProp("inventory.modules.2.state", "not_installed")
	fresh := services.New(config.NewEnv(map[string]string{shopmodules.RootEnv: modules}), nil)
	if fresh.ModuleConfigurator != nil || !fresh.ModulesReady(ctx) {
		t.Fatal("unexpected services after removal")
	}
	for _, surface := range []*laraveltest.Client{shop, admin} {
		svc := services.From(surface.Context())
		svc.ModuleConfigurator = nil
		svc.Configurator = fresh.Configurator
	}
	shop.Get(product).AssertProp("configurator", nil)
	for i, order := range orders {
		admin.Get(fmt.Sprintf("/admin/orders/%d", order)).AssertProp("order.snapshot.lines.0.prints.0.gross", fmt.Sprint(300+i*100)).AssertProp("order.snapshot.lines.0.prints.0.position", "Fronte")
	}
	reinstalled := operate(activate(upload("3.0.0")), releaseagent.ModuleEnable)
	if reinstalled.InstallationID() == rulesEntry.InstallationID() {
		t.Fatal("reused installation")
	}
	stop = start(reinstalled)
	if len(orders) > 0 {
		shop.PostJSON("/products/polo/quote", map[string]any{"lines": lines}).AssertOK().AssertJSONPath("options.0.gross", "300")
		admin.Get(panel).AssertProp("inventory.modules.2.required", true)
	}
	stop()
}
