package shops

import (
	"context"
	"errors"
	"fmt"
	"io"
	neturl "net/url"
	"os"
	"strings"
	"testing"
	"time"

	"app/internal/shopmodules"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPlanRegistry(t *testing.T) {
	url := os.Getenv("PLAN_TEST_POSTGRES")
	if url == "" {
		t.Skip("PLAN_TEST_POSTGRES requires a test server with CREATEDB")
	}
	ctx := t.Context()
	admin, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(context.Background())
	for _, legacy := range []bool{false, true} {
		t.Run(fmt.Sprintf("legacy=%t", legacy), func(t *testing.T) {
			db := fmt.Sprintf("test_plans_%d", time.Now().UnixNano())
			if _, err := admin.Exec(ctx, "CREATE DATABASE "+db); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if _, err := admin.Exec(context.Background(), "DROP DATABASE "+db); err != nil {
					t.Error(err)
				}
			}()
			cfg, err := pgxpool.ParseConfig(url)
			if err != nil {
				t.Fatal(err)
			}
			cfg.ConnConfig.Database = db
			pool, err := pgxpool.NewWithConfig(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()
			n := Network{registry: pool}
			exec := func(sql string) {
				t.Helper()
				if _, err := pool.Exec(ctx, sql); err != nil {
					t.Fatal(err)
				}
			}
			for _, migration := range registryMigrations {
				if migration == planSchema && legacy {
					exec(`INSERT INTO public.managed_shops(domain,id,name,email,modules,contract) VALUES('shop.test','x','Shop','a@shop.test','{}','{"plan":"Custom","version":2}')`)
				}
				exec(migration)
			}
			if legacy {
				var ok bool
				if err := pool.QueryRow(ctx, `SELECT contract='{"plan":"Custom","version":2}'::jsonb FROM public.managed_shops WHERE id='x'`).Scan(&ok); err != nil || !ok {
					t.Fatal(err, ok)
				}
			}
			t.Run("ai_per_store", func(t *testing.T) {
				provision, err := neturl.Parse(url)
				if err != nil {
					t.Fatal(err)
				}
				provision.Path = "/" + db
				network := Network{provision: provision, registry: pool, stores: map[string]Store{}}
				if got, e := network.CatalogAISettings(ctx); e != nil || got.Model != "" {
					t.Fatal("catalog default", got, e)
				}
				network.catalogModel = shopmodules.Qwen4
				if got, e := network.CatalogAISettings(ctx); e != nil || got.Model != shopmodules.Qwen4 {
					t.Fatal(got, e)
				}
				central, err := network.SaveCatalogAI(ctx, AISettings{Model: shopmodules.Mistral}, 1)
				if err != nil || central.Version != 1 {
					t.Fatal(central, err)
				}
				if _, e := network.SaveCatalogAI(ctx, AISettings{Model: shopmodules.Qwen4}, 1); !errors.Is(e, ErrRevision) {
					t.Fatal("catalog stale write", e)
				}
				for _, name := range []string{"a", "b", "c"} {
					id := "shop_" + strings.Repeat(name, 24)
					mods := []string{shopmodules.Assistant}
					if name == "c" {
						mods = []string{}
					}
					s := Store{ID: id, Domain: name + ".test", Reference: strings.Repeat(name, 32), Modules: mods, Generation: 1}
					if _, err = pool.Exec(ctx, "INSERT INTO managed_shops(domain,id,name,email,modules) VALUES($1,$2,'test','test@example.test',$3)", s.Domain, id, mods); err != nil {
						t.Fatal(err)
					}
					network.stores[s.Domain] = s
				}
				a, b, c := network.stores["a.test"], network.stores["b.test"], network.stores["c.test"]
				if _, err = network.AISettings(ctx, c.Domain, c.Reference); !errors.Is(err, ErrDomain) {
					t.Fatal("unassigned", err)
				}
				if _, err = network.AISettings(ctx, a.Domain, b.Reference); !errors.Is(err, ErrDomain) {
					t.Fatal("cross store", err)
				}
				policy := shopmodules.InferencePolicy{}.Defaults()
				policy.Backend = "local-a"
				policy.Parallel = 3
				saved, err := network.SaveAI(ctx, a.Domain, a.Reference, AISettings{Model: shopmodules.Qwen4, Policy: policy}, 1)
				if err != nil || saved.Version != 1 || saved.Policy != policy || saved.Scope != a.ID || central.Scope != CatalogAI {
					t.Fatal(saved, err)
				}
				if _, err = network.SaveAI(ctx, a.Domain, a.Reference, AISettings{Model: shopmodules.Mistral}, 1); !errors.Is(err, ErrRevision) {
					t.Fatal("stale", err)
				}
				if _, err = network.SaveAI(ctx, b.Domain, b.Reference, AISettings{Model: shopmodules.Mistral}, 1); err != nil {
					t.Fatal(err)
				}
				if got, e := network.CatalogAISettings(ctx); e != nil || got != central {
					t.Fatal("catalog isolation", got, e)
				}
				offline, err := network.runLocalAI(ctx, a.Domain, a.Reference, AICommand{Operation: "load"}, 1)
				if err != nil || offline.Settings != saved {
					t.Fatal("offline settings", err)
				}
				if _, err := network.runLocalAI(ctx, a.Domain, a.Reference, AICommand{Operation: "preview"}, 1); err != ErrRevision {
					t.Fatal(err)
				}
				if got, e := network.AISettings(ctx, a.Domain, a.Reference); e != nil || got != saved {
					t.Fatal(got, e)
				}
				if _, err = network.SaveAI(ctx, c.Domain, c.Reference, AISettings{Model: shopmodules.Qwen4}, 1); !errors.Is(err, ErrDomain) {
					t.Fatal(err)
				}
				if _, err = network.SaveAI(ctx, a.Domain, a.Reference, AISettings{Model: "external"}, 1); !errors.Is(err, ErrDomain) {
					t.Fatal(err)
				}
				exec("UPDATE managed_shops SET modules='{}',module_revision=1 WHERE domain='a.test'")
				if _, err = network.AISettings(ctx, a.Domain, a.Reference); err == nil {
					t.Fatal("removed module")
				}
				exec("DELETE FROM managed_shops WHERE domain IN ('a.test','b.test','c.test')")
			})
			t.Run("delivery_replay", func(t *testing.T) {
				shop := Store{ID: "delivery", Domain: "delivery.test", AssistedOwnerID: 42}
				exec("INSERT INTO managed_shops(domain,id,name,email,modules,assisted_owner_id) VALUES('delivery.test','delivery','Shop','test@example.test','{}',42)")
				stale := shop
				stale.AssistedOwnerID++
				if _, err := n.recordDelivery(ctx, stale); !errors.Is(err, pgx.ErrNoRows) {
					t.Fatal(err)
				}
				first, err := n.recordDelivery(ctx, shop)
				if err != nil {
					t.Fatal(err)
				}
				next, err := n.recordDelivery(ctx, shop)
				if err != nil || !next.Equal(first) {
					t.Fatal(next, first, err)
				}
				var total int
				if err := pool.QueryRow(ctx, "SELECT count(*) FROM managed_activity WHERE domain='delivery.test'").Scan(&total); err != nil || total != 1 {
					t.Fatal(total, err)
				}
				exec("DELETE FROM managed_shops WHERE id='delivery'")
			})
			t.Run("commit_reply", func(t *testing.T) { checkRegistryReply(t, pool) })
			d := PlanDraft{Terms: proTerms(), Visible: true}
			d.Terms.Description = "Descrizione visibile esempio"
			checkLanding := func(visible bool) {
				t.Helper()
				page, e := n.renderLanding(ctx)
				if e != nil || strings.Contains(string(page.html), "Descrizione visibile esempio") != visible {
					t.Fatal("visibilità listino", visible, e)
				}
			}
			id, err := n.SavePlanDraft(ctx, "pro", 0, d, 1)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = n.SavePlanDraft(ctx, "pro", 0, d, 1); !errors.Is(err, ErrPlanConflict) {
				t.Fatal(err)
			}
			checkLanding(false)
			results := make(chan error, 2)
			for range 2 {
				go func() { results <- n.PublishPlan(ctx, id, 1, 1) }()
			}
			a, b := <-results, <-results
			if a != nil {
				a, b = b, a
			}
			if a != nil || !errors.Is(b, ErrPlanConflict) {
				t.Fatal(a, b)
			}
			checkLanding(true)
			if legacy {
				exec(`UPDATE managed_plan_revisions SET terms=jsonb_set(terms,'{modules,koala-import}','{"mode":"excluded"}') || '{"features":{"koalaImport":false}}'::jsonb WHERE revision=1`)
				sub, e := n.PreviewOffer(ctx, Offer{PlanID: id, Revision: 1, Selection: PlanSelection{Period: Monthly, Starts: "2026-12-22"}})
				if e != nil || sub.Quote.TotalCents != 9900 || len(sub.Terms.Features) != 0 || len(sub.Terms.Modules) != 2 {
					t.Fatal("vecchia revisione", e, sub)
				}
				plans, e := n.Plans(ctx)
				if e != nil || len(plans) != 1 || len(plans[0].Current.Terms.Modules) != 2 {
					t.Fatal("listino precedente", e)
				}
				history, e := n.PlanHistory(ctx, id)
				if e != nil || len(history) != 1 || history[0].Terms.Modules[shopmodules.Koala].Mode != "excluded" {
					t.Fatal("storico alterato", e)
				}
			}
			d.Terms.Modules[shopmodules.CentralCatalog] = PlanModule{Mode: "included"}
			if _, err = n.SavePlanDraft(ctx, "pro", 2, d, 2); err != nil {
				t.Fatal(err)
			}
			if err = n.PublishPlan(ctx, id, 3, 2); !errors.Is(err, ErrPlanMinimum) {
				t.Fatal(err)
			}
			plans, err := n.Plans(ctx)
			if err != nil || len(plans) != 1 || plans[0].Published != 1 || plans[0].Draft == nil {
				t.Fatal(err, plans)
			}
			d.Visible = false
			d.Terms = proTerms()
			d.Terms.Description = "Descrizione visibile esempio"
			d.Terms.Rates[Monthly] = PlanRate{Mode: "fixed", Cents: 11900}
			if _, err = n.SavePlanDraft(ctx, "pro", 3, d, 2); err != nil {
				t.Fatal(err)
			}
			if err = n.PublishPlan(ctx, id, 4, 2); err != nil {
				t.Fatal(err)
			}
			checkLanding(false)
			history, err := n.PlanHistory(ctx, id)
			if err != nil || len(history) != 2 || history[1].Terms.Rates[Monthly].Cents != 9900 || history[0].Terms.Rates[Monthly].Cents != 11900 {
				t.Fatal(err, history)
			}
			settings, err := n.PlanSettings(ctx)
			if err != nil || settings.MinimumCents != BundleMinimumCents {
				t.Fatal(settings, err)
			}
			settings.DefaultPlan = &id
			settings.MinimumCents = 20500
			if err = n.SavePlanSettings(ctx, settings, 2); err != nil {
				t.Fatal(err)
			}
			if err = n.SavePlanSettings(ctx, settings, 2); !errors.Is(err, ErrPlanConflict) {
				t.Fatal(err)
			}
			if err = n.ArchivePlan(ctx, id, 5, 2); err != nil {
				t.Fatal(err)
			}
			settings, err = n.PlanSettings(ctx)
			if err != nil || settings.DefaultPlan != nil || settings.MinimumCents != 20500 {
				t.Fatal(settings, err)
			}
			business, err := n.SavePlanDraft(ctx, "business", 0, InitialPlanDrafts()["business"], 2)
			if err != nil {
				t.Fatal(err)
			}
			if err = n.PublishPlan(ctx, business, 1, 2); err != nil {
				t.Fatal(err)
			}
			settings.MinimumCents = 21000
			if err = n.SavePlanSettings(ctx, settings, 2); !errors.Is(err, ErrPlanMinimum) {
				t.Fatal(err)
			}
			settings, err = n.PlanSettings(ctx)
			if err != nil || settings.MinimumCents != 20500 {
				t.Fatal(settings, err)
			}
			n.surfaces = &centralSites{base: "site.test", scheme: "https://"}
			n.life = ctx
			live := InitialPlanDrafts()["start"]
			live.Visible = true
			live.Terms.Description = "Nuova offerta in evidenza"
			publicID, err := n.SavePlanDraft(ctx, "public", 0, live, 1)
			if err != nil {
				t.Fatal(err)
			}
			if err = n.PublishPlan(ctx, publicID, 1, 1); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(n.surfaces.landing.Load().html), live.Terms.Description) {
				t.Fatal("offerta non pubblicata")
			}
			dead, stop := context.WithCancel(ctx)
			stop()
			n.life = dead
			if err = n.ArchivePlan(ctx, publicID, 2, 1); err != nil {
				t.Fatal(err)
			}
			page := string(n.surfaces.landing.Load().html)
			if !n.PublicPlansPending() || strings.Contains(page, live.Terms.Description) || !strings.Contains(page, landingEmail) {
				t.Fatal("contenuti persi o prezzo archiviato visibile")
			}
			n.life = ctx
			n.refreshPublicPlans()
			if n.PublicPlansPending() || strings.Contains(string(n.surfaces.landing.Load().html), live.Terms.Description) {
				t.Fatal("riallineamento sito fallito")
			}

		})
	}
}

type missingPlanReply struct {
	pgx.Tx
	abort bool
}

func (tx missingPlanReply) Commit(ctx context.Context) error {
	var err error
	if tx.abort {
		err = tx.Tx.Rollback(ctx)
	} else {
		err = tx.Tx.Commit(ctx)
	}
	if err != nil {
		return err
	}
	return io.ErrUnexpectedEOF
}

func checkRegistryReply(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := t.Context()
	if _, err := pool.Exec(ctx, "CREATE TABLE plan_probe(n integer)"); err != nil {
		t.Fatal(err)
	}
	for _, abort := range []bool{false, true} {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if _, err := tx.Exec(ctx, "INSERT INTO plan_probe VALUES(1)"); err != nil {
			t.Fatal(err)
		}
		err = commitPlan(ctx, pool, missingPlanReply{tx, abort}, "plans.draft")
		if abort && !errors.Is(err, io.ErrUnexpectedEOF) || !abort && err != nil {
			t.Fatalf("abort=%t error=%v", abort, err)
		}
		var count int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM plan_probe").Scan(&count); err != nil || count != 1 {
			t.Fatalf("rows=%d err=%v", count, err)
		}
	}
}
