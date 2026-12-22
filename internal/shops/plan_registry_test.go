package shops

import (
	"context"
	"errors"
	"fmt"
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
			d := PlanDraft{Terms: proTerms(), Visible: true}
			d.Terms.Description = "Descrizione visibile esempio"
			checkLanding := func(visible bool) {
				t.Helper()
				page, e := n.renderLanding(ctx, LandingDefaults(), false)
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
			state, err := n.Landing(ctx)
			if err != nil {
				t.Fatal(err)
			}
			state.Published.Text["email"] = "custom@site.test"
			if err = n.SaveLanding(ctx, state.Published, state.Revision, 1, true); err != nil {
				t.Fatal(err)
			}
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
			if !n.PublicPlansPending() || strings.Contains(page, live.Terms.Description) || !strings.Contains(page, "custom@site.test") {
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
