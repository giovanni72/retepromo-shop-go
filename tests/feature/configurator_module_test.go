package feature_test

import (
	"app/support/shoplocale"
	"context"
	"fmt"
	"os"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	p "app/internal/configprotocol"
	"app/internal/shopmodules"
	"app/modules/product-configurator/rules"
	"app/services"
	"app/support/customization"
	"app/tests"
)

func rulesSocket(t *testing.T, evaluate func(p.Request) p.Result) (*shopmodules.ConfiguratorClient, context.CancelFunc) {
	t.Helper()
	return rulesSocketForDigest(t, shopmodules.Digest([]byte("rules")), evaluate)
}

func rulesSocketForDigest(t *testing.T, digest string, evaluate func(p.Request) p.Result) (*shopmodules.ConfiguratorClient, context.CancelFunc) {
	t.Helper()
	root, err := os.MkdirTemp("/tmp", "rp-rules-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	entry := shopmodules.Entry{ID: shopmodules.Configurator, Version: "4.0.0", Digest: digest, Enabled: true}
	if err := shopmodules.EnsureToken(root, entry.ID); err != nil {
		t.Fatal(err)
	}
	token, err := shopmodules.Token(root, entry.ID)
	if err != nil {
		t.Fatal(err)
	}
	client, err := shopmodules.NewConfiguratorClient(root, entry)
	if err != nil {
		t.Fatal(err)
	}
	js, css := []byte("export function mount(){}"), []byte(".pilot{}")
	contract := shopmodules.ExtensionContract{Descriptor: shopmodules.Descriptor{ID: entry.ID, Version: entry.Version, Protocol: shopmodules.Protocol, Capability: shopmodules.ProductExtension}, API: 1, UI: 2, Schema: 1, Rules: p.Version, JS: shopmodules.Digest(js), CSS: shopmodules.Digest(css)}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- shopmodules.ServeConfigurator(ctx, shopmodules.Socket(root, entry.ID), token, entry.Digest, contract, js, css, nil, evaluate)
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	deadline := time.Now().Add(3 * time.Second)
	for client.RulesReady(ctx) != nil && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if err := client.RulesReady(ctx); err != nil {
		t.Fatal(err)
	}
	return client, cancel
}

func TestConfiguratorModuleMatchesCatalog(t *testing.T) {
	var calls, nativeCalls atomic.Int64
	var failNative atomic.Bool
	var gate atomic.Pointer[chan struct{}]
	engine, stop := rulesSocket(t, func(in p.Request) p.Result {
		if in.Operation == "native" {
			nativeCalls.Add(1)
			if failNative.Load() {
				return p.Result{Version: p.Version}
			}
		} else {
			calls.Add(1)
		}
		if wait := gate.Swap(nil); wait != nil {
			select {
			case <-*wait:
			case <-time.After(time.Second):
			}
		}
		return rules.Evaluate(in)
	})
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	for _, client := range []*laraveltest.Client{shop, admin} {
		svc := services.From(client.Context())
		svc.ModuleConfigurator = engine
		svc.Configurator = customization.External(engine)
	}
	shop = withRulesVersion(shop)
	admin = withRulesVersion(admin)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	id := createPrintProduct(t, shop, admin, 100)
	ctx := shop.Context()
	path := fmt.Sprintf("%s/%d/customizations", productsPath, id)
	const product = "/products/maglia-stampa"
	large := catalogID(t, admin, "catalog_variants", "sku", "MAGLIA-L")
	medium := catalogID(t, admin, "catalog_variants", "sku", "MAGLIA-M")
	lines := []map[string]any{{"variant_id": large, "quantity": 30}, {"variant_id": medium, "quantity": 20}}
	quote := func() string {
		t.Helper()
		calls.Store(0)
		res := shop.PostJSON(product+"/quote", map[string]any{"lines": lines}).AssertOK().AssertJSONPath("goods_gross", "54000").AssertJSONPath("rules_version", 1)
		if calls.Load() != 1 {
			t.Fatalf("quote calls: %d", calls.Load())
		}
		return res.JSON[struct {
			Revision string `json:"revision"`
		}]().Revision
	}
	compare := func() p.Catalog {
		t.Helper()
		catalog, err := customization.Snapshot(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		old := reference{}
		minimum, err := old.Minimum(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		quantities := []int{1, 2, 3, 4, 5, 9, 10, 20, 30, 40, 49, 50, 100, 200, 500, 1000, 9000, 999999}
		for _, tier := range catalog.Tiers {
			if tier.Active {
				quantities = append(quantities, max(1, tier.Minimum-1), tier.Minimum, tier.Minimum+1)
			}
		}
		slices.Sort(quantities)
		for _, qty := range slices.Compact(quantities) {
			expected, err := old.Offers(ctx, id, qty)
			if err != nil {
				t.Fatal(err)
			}
			actual, err := engine.Evaluate(ctx, p.Request{Operation: "offers", Catalog: catalog, Runs: []p.Run{{Quantity: qty}}})
			if err != nil || !reflect.DeepEqual(minimum, actual.Minimum) || !reflect.DeepEqual(expected, actual.Offers) {
				t.Fatalf("code %d quantity %d: %v, expected %d offers, received %d", catalog.CodeID, qty, err, len(expected), len(actual.Offers))
			}
		}
		return catalog
	}
	compare()
	quote()
	var c p.Catalog
	for _, code := range []string{"A2", "A1"} {
		codeID := catalogID(t, admin, "print_codes", "code", code)
		admin.PutJSON(path, map[string]any{"code_id": codeID, "minimum": 3, "revision": admin.Get(path).Prop[int64]("revision")}).AssertRedirect(path)
		c = compare()
	}
	calls.Store(0)
	originalRevision := quote()
	if _, err := db.Exec(ctx, `UPDATE print_types SET localized_text='{"fr":{"name":"Broderie"}}'`); err != nil {
		t.Fatal(err)
	}
	admin.PutJSON(presentationPath+"/languages", map[string]any{"order": "it,en,fr", "primary": "it", "italian": true, "english": true, "revision": 0}).AssertRedirect(presentationPath)
	shop.PostJSON("/fr"+product+"/quote", map[string]any{"lines": lines}).AssertOK().AssertJSONPath("options.0.technique", "Broderie").AssertJSONPath("revision", originalRevision)
	if shoplocale.Current(ctx) != "it" {
		t.Fatal("request locale leaked")
	}
	calls.Store(0)
	nativeCalls.Store(0)
	shop.Get(product).AssertProp("configurator.examples.2.quantity", 100)
	if calls.Load() != 1 || nativeCalls.Load() != 1 {
		t.Fatalf("example calls: %d, HTML calls: %d", calls.Load(), nativeCalls.Load())
	}
	failNative.Store(true)
	shop.Get(product).AssertOK().AssertPropMissing("nativeQuote").AssertProp("configurator.examples.2.quantity", 100)
	shop.Get(product + "/configure/" + engine.Extension().Digest).AssertStatus(503)
	failNative.Store(false)
	input := map[string]any{"lines": lines, "product_id": id, "country": "IT", "currency": "EUR", "total_gross": "54000", "request_key": "0123456789abcdef0123456789abcdef", "prints": []any{}}
	stale := func(change func() error) {
		t.Helper()
		input["revision"] = quote()
		// Hold the module response while the administrator changes the catalog.
		before, err := customization.Snapshot(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		wait := make(chan struct{})
		gate.Store(&wait)
		done := make(chan error, 1)
		go func() {
			result, err := engine.Evaluate(t.Context(), p.Request{Operation: "offers", Catalog: before, Runs: []p.Run{{Quantity: 50}}})
			if err == nil && !reflect.DeepEqual(result, rules.Evaluate(p.Request{Operation: "offers", Catalog: before, Runs: []p.Run{{Quantity: 50}}})) {
				err = fmt.Errorf("inconsistent in-flight result")
			}
			done <- err
		}()
		deadline := time.Now().Add(time.Second)
		for gate.Load() != nil && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		if gate.Load() != nil {
			close(wait)
			t.Fatal("request did not reach module")
		}
		err = change()
		close(wait)
		if err != nil {
			t.Fatal(err)
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		shop.PostJSON("/cart/configurations", input).AssertUnprocessable().AssertInvalid("configuration")
		shop.AssertDatabaseCount("shop_cart_items", 0)
		compare()
	}
	combo := c.Combinations[0].Offer.ID
	if _, err := db.Table("print_combinations").WhereEq("id", combo).Update(ctx, db.Values{"guaranteed_quantity": 12, "guaranteed_cents": 700}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("print_prices").WhereEq("combination_id", combo).WhereEq("tier_id", c.Tiers[0].ID).Update(ctx, db.Values{"setup_cents": 105}); err != nil {
		t.Fatal(err)
	}
	compare()
	stale(func() error {
		_, err := db.Exec(ctx, "UPDATE catalog_variants SET revision=revision+1 WHERE id=?", medium)
		return err
	})
	stale(func() error {
		_, err := db.Table("print_prices").WhereEq("combination_id", combo).Update(ctx, db.Values{"unit_cents": 987})
		return err
	})
	stale(func() error {
		return db.Table("product_print_exclusions").Insert(ctx, db.Values{"combination_id": combo, "product_id": id, "code_id": c.CodeID})
	})
	stale(func() error {
		_, err := db.Table("print_tiers").WhereEq("minimum", 50).Update(ctx, db.Values{"active": false})
		return err
	})
	stale(func() error {
		_, err := db.Table("shop_checkout_settings").WhereEq("id", 1).Update(ctx, db.Values{"artwork_required": !c.ArtworkRequired})
		return err
	})
	input["revision"] = quote()
	shop.PostJSON("/cart/configurations", input).AssertRedirect("/cart?country=IT")
	stop()
	for deadline := time.Now().Add(time.Second); engine.Ready(ctx) == nil && time.Now().Before(deadline); {
		time.Sleep(5 * time.Millisecond)
	}
	shop.PostJSON(product+"/quote", map[string]any{"lines": lines}).AssertStatus(503)
	input["request_key"] = "11111111111111111111111111111111"
	shop.PostJSON("/cart/configurations", input).AssertStatus(503)
	shop.AssertDatabaseCount("shop_cart_items", 2)
	shop.Get("/cart").AssertProp("quote.lines.0.configuration_locked", true)
	ordinary := shop.NewBrowser()
	ordinary.PostJSON("/cart/items", map[string]any{"product_id": id, "variant_id": large, "quantity": 2}).AssertRedirect("/cart?country=IT")
	ordinary.Get("/cart").AssertProp("quote.totals.gross", "2000")
	enablePrintCheckout(t, admin)
	token := ordinary.Get(printCheckoutURL(t, ordinary, admin)).Prop[string]("reviewToken")
	ordinary.WithoutRedirects().PostJSON("/checkout/guest-orders", map[string]any{"review_token": token, "confirm": true}).AssertStatus(302)
	ordinary.AssertDatabaseHas("shop_orders", db.Values{"gross_cents": 2000}).AssertDatabaseCount("shop_cart_items", 2)
	shop.Get(product).AssertProp("configurator", nil).AssertProp("variants.0.available", true)
}

func useRulesSocket(t *testing.T, clients ...*laraveltest.Client) {
	t.Helper()
	engine, _ := rulesSocket(t, rules.Evaluate)
	for _, client := range clients {
		svc := services.From(client.Context())
		svc.ModuleConfigurator = engine
		svc.Configurator = customization.External(engine)
	}
}

func withRulesVersion(client *laraveltest.Client) *laraveltest.Client {
	return client.WithHeader("X-Configurator-Version", services.From(client.Context()).ModuleConfigurator.Extension().Digest)
}

type beforeEvaluation struct {
	customization.Engine
	run func()
}

func (e beforeEvaluation) Evaluate(ctx context.Context, in p.Request) (p.Result, error) {
	e.run()
	return e.Engine.Evaluate(ctx, in)
}

func interruptPrintCheckout(t *testing.T, shop *laraveltest.Client, token string) {
	t.Helper()
	client, cancel := rulesSocket(t, rules.Evaluate)
	svc := services.From(shop.Context())
	svc.ModuleConfigurator = client
	tier := db.Table("print_tiers").WhereEq("minimum", 10)
	revision, err := tier.Value[int64](shop.Context(), "revision")
	if err != nil {
		t.Fatal(err)
	}
	svc.Configurator = customization.External(beforeEvaluation{client, func() {
		if _, err := tier.Update(shop.Context(), db.Values{"revision": revision + 1}); err != nil {
			t.Fatal(err)
		}
	}})
	shop.PostJSON("/checkout/guest-orders", map[string]any{"review_token": token, "confirm": true}).AssertUnprocessable()
	shop.AssertDatabaseCount("shop_orders", 0).AssertDatabaseCount("shop_order_stock_movements", 0)
	if _, err := tier.Update(shop.Context(), db.Values{"revision": revision}); err != nil {
		t.Fatal(err)
	}
	stopped := false
	svc.Configurator = customization.External(beforeEvaluation{client, func() {
		stopped = true
		cancel()
		deadline := time.Now().Add(time.Second)
		for client.Ready(shop.Context()) == nil && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
	}})
	shop.PostJSON("/checkout/guest-orders", map[string]any{"review_token": token, "confirm": true}).AssertUnprocessable()
	if !stopped {
		t.Fatal("checkout did not reach the module")
	}
	shop.AssertDatabaseCount("shop_orders", 0).AssertDatabaseCount("shop_order_stock_movements", 0).AssertDatabaseCount("shop_cart_items", 4).AssertDatabaseCount("print_artworks", 1)
	shop.Get("/cart").AssertProp("quote.lines.0.configuration_locked", true).AssertProp("quote.lines.0.personalized", true)
	useRulesSocket(t, shop)
	shop.Get("/cart").AssertProp("quote.lines.0.prints.0.filename", "logo.png")
}

func configuredClients(t *testing.T) (*laraveltest.Client, *laraveltest.Client) {
	t.Helper()
	if root := os.Getenv("CONFIGURATOR_BENCH_ROOT"); root != "" && os.Getenv("CONFIGURATOR_BASELINE_DIR") != "" {
		env := laraveltest.Env(map[string]string{shopmodules.RootEnv: root, "SHOP_CONFIGURATOR": "auto"})
		shop := tests.New(t, env)
		admin := tests.AdminOnSharedDatabase(t, shop, env)
		for _, client := range []*laraveltest.Client{shop, admin} {
			runtime := services.From(client.Context())
			if runtime.ModuleConfigurator == nil || !runtime.Configurator.External() || runtime.ModuleConfigurator.ProbeDeployment(client.Context()) != nil {
				t.Fatal("benchmark package unavailable")
			}
		}
		return withRulesVersion(shop), withRulesVersion(admin)
	}
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	useRulesSocket(t, shop, admin)
	return withRulesVersion(shop), withRulesVersion(admin)
}

func quoteRevision(t *testing.T, shop *laraveltest.Client, lines any) string {
	t.Helper()
	return shop.PostJSON("/products/maglia-stampa/quote", map[string]any{"lines": lines}).AssertOK().JSON[struct {
		Revision string `json:"revision"`
	}]().Revision
}
