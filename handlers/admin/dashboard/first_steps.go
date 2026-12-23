package dashboard

import (
	"context"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/support/checkout"
	"app/support/operationlog"
	"app/support/storecontent"
)

type FirstSteps struct{}

func (FirstSteps) Show(r *web.Request) *web.Response {
	steps, err := services.LoadFirstSteps(r)
	if err != nil {
		return web.Fail(err)
	}
	if steps == nil {
		return web.Abort(404)
	}
	progress, err := loadProgress(db.Writer(r), steps.DemoThrough)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"state": steps, "progress": progress}).WithHeader("Cache-Control", "no-store")
}

func (FirstSteps) Store(r *web.Request) *web.Response {
	steps, err := services.LoadFirstSteps(r)
	if err != nil {
		return web.Fail(err)
	}
	if steps == nil {
		return web.Abort(404)
	}
	input, err := r.Validate[struct {
		Action string `json:"action"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if steps.Operator && slices.Contains([]string{"welcome", "hide", "show"}, input.Action) {
		return web.Abort(403)
	}
	query := db.Table("shop_first_steps").WhereEq("owner_id", models.CurrentUser(r).ID)
	var changes db.Values
	switch input.Action {
	case "welcome":
		query = query.WhereEq("welcomed", false)
		changes = db.Values{"welcomed": true}
	case "hide", "show":
		changes = db.Values{"hidden": input.Action == "hide"}
	case "skip-logo", "restore-logo":
		changes = db.Values{"logo_skipped": input.Action == "skip-logo"}
	case "verify-taxes", "review-taxes":
		changes = db.Values{"taxes_verified": input.Action == "verify-taxes"}
	default:
		return web.Invalid("action", lang.Get(r, "Operation not valid."))
	}
	count, err := operationlog.UpdateOne(r, query, changes)
	if err != nil {
		return web.Fail(err)
	}
	if count == 0 && input.Action != "welcome" {
		return web.Abort(404)
	}
	return web.JSON(map[string]bool{"changed": count == 1}).WithHeader("Cache-Control", "no-store")
}

type productDraft struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type progress struct {
	Draft        *productDraft `json:"draft"`
	EmailPending bool          `json:"emailPending"`
	Identity     bool          `json:"identity"`
	Logo         bool          `json:"logo"`
	Email        bool          `json:"email"`
	Shipping     bool          `json:"shipping"`
	Payment      bool          `json:"payment"`
	Product      bool          `json:"product"`
}

func loadProgress(ctx context.Context, demoThrough int64) (progress, error) {
	var p progress
	identity, err := storecontent.LoadIdentity(ctx)
	if err != nil {
		return p, err
	}
	p.Identity = strings.TrimSpace(identity.Name) != "" && strings.TrimSpace(identity.LegalName) != "" && strings.TrimSpace(identity.ContactEmail) != ""
	p.Logo = identity.LogoMediaID != nil
	products := db.Table("catalog_products").WhereGt("id", demoThrough)
	p.Product, err = products.WhereEq("status", models.CatalogPublished).Exists(ctx)
	if err != nil {
		return p, err
	}
	if !p.Product {
		draft, err := products.WhereEq("status", models.CatalogDraft).Select("id", "name").
			OrderByRaw("COALESCE(updated_at, created_at) DESC NULLS LAST").OrderByDesc("id").First[productDraft](ctx)
		if err == nil {
			p.Draft = &draft
		} else if !db.IsNotFound(err) {
			return p, err
		}
	}
	tests := checkout.Receipts.WhereEq("kind", checkout.EmailTestKind).
		WhereRaw("payload->>'SMTPRevision' = (SELECT revision::text FROM store_smtp_settings WHERE id=1 AND (enabled OR revision=0))")
	p.Email, err = tests.WhereNotNull("sent_at").Exists(ctx)
	if err != nil {
		return p, err
	}
	if !p.Email {
		p.EmailPending, err = tests.WhereNull("sent_at").WhereNull("discarded_at").
			WhereRaw("(attempts < attempt_limit OR lease_until > ?)", date.Now(ctx)).Exists(ctx)
		if err != nil {
			return p, err
		}
	}
	countries, err := checkout.AllowedCountries.Pluck[string](ctx, "country")
	if err != nil {
		return p, err
	}
	methods, err := checkout.All(ctx)
	if err != nil {
		return p, err
	}
	for _, country := range countries {
		shipping := false
		for _, m := range methods {
			if m.Active && checkout.IsShipping(m.Kind) && slices.Contains(m.Countries, country) {
				shipping = true
				break
			}
		}
		if !shipping {
			continue
		}
		p.Shipping = true
		for _, m := range methods {
			if !m.Active || !m.ValidBankDetails() || len(m.Countries) > 0 && !slices.Contains(m.Countries, country) {
				continue
			}
			if checkout.IsPayment(m.Kind) || m.Kind == checkout.OnlineCheckout && m.ProviderID != nil && checkout.OnlineGateway(ctx, *m.ProviderID) != nil {
				p.Payment = true
				return p, nil
			}
		}
	}
	return p, nil
}
