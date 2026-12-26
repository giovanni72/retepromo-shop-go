package diagnostics

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/services"
	"app/support/adminaccess"
	"app/support/checkout"
	"app/support/customergroups"
	"app/support/fiscal"
	"app/support/operations"
)

func canSimulate(actor adminaccess.Role) bool {
	return actor.Has(adminaccess.ProductsRead) && actor.Has(adminaccess.PaymentMethodsRead) && actor.Has(adminaccess.ShippingRead)
}

func visible(ctx context.Context, report operations.PurchaseReport) operations.PurchaseReport {
	actor := adminaccess.Current(ctx)
	if report.Details != nil {
		if !canSimulate(actor) {
			report.Details.Probes = nil
			report.Details.Samples = nil
		}
		for i, f := range report.Details.Findings {
			switch f.Code {
			case "stock", "visible":
				if !actor.Has(adminaccess.ProductsRead) {
					report.Details.Findings[i].Detail = ""
				}
			case "pricing":
				if !actor.Has(adminaccess.GroupsRead) || !actor.Has(adminaccess.PromotionsRead) {
					report.Details.Findings[i].Detail = ""
				}
			case "queue":
				if !actor.Has(adminaccess.EmailRead) {
					report.Details.Findings[i].Detail = ""
				}
			case "private", "business":
				if !actor.Has(adminaccess.RegistrationRead) {
					report.Details.Findings[i].Detail = ""
				}
			}
		}
	}
	return report
}

func Show(r *web.Request) *web.Response {
	report := operations.Inspect(r)
	props := inertia.Props{"report": report}
	if services.From(r).Network == nil && !operations.Blocked(report.Infrastructure[:min(len(report.Infrastructure), 2)]) {
		props["purchaseCheck"] = inertia.Lazy(func(ctx context.Context) (operations.PurchaseReport, error) {
			check, err := operations.LastPurchaseCheck(ctx, true)
			return visible(ctx, check), err
		})
		if canSimulate(adminaccess.Current(r)) {
			props["simulation"] = inertia.Lazy(options)
		}
	}
	return inertia.Render("Admin/Diagnostics", props)
}

type method struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	Shipping  bool     `json:"shipping"`
	Countries []string `json:"countries"`
}

type choices struct {
	Countries []string               `json:"countries"`
	Country   string                 `json:"country"`
	Groups    []customergroups.Group `json:"groups"`
	Methods   []method               `json:"methods"`
}

func options(ctx context.Context) (choices, error) {
	var o choices
	settings, err := fiscal.Load(ctx)
	if err != nil {
		return o, err
	}
	o.Country = settings.Country
	o.Countries, err = checkout.AllowedCountries.OrderBy("country").Pluck[string](ctx, "country")
	if err != nil {
		return o, err
	}
	if adminaccess.Current(ctx).Has(adminaccess.GroupsRead) {
		o.Groups, err = customergroups.Groups.Select("id", "name_it", "name_en").OrderBy("name_it").Get[customergroups.Group](ctx)
		if err != nil {
			return o, err
		}
	}
	methods, err := checkout.All(ctx)
	if err != nil {
		return o, err
	}
	for _, m := range methods {
		if m.Active {
			o.Methods = append(o.Methods, method{m.ID, m.Name, checkout.IsShipping(m.Kind), m.Countries})
		}
	}
	return o, nil
}

type Purchases struct{}

func (Purchases) Store(r *web.Request) *web.Response {
	if services.From(r).Network != nil {
		return web.Abort(404)
	}
	result, err := operations.RunPurchaseCheck(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(visible(r, result)).WithHeader("Cache-Control", "no-store")
}

type Products struct{}

func (Products) Index(r *web.Request) *web.Response {
	if services.From(r).Network != nil {
		return web.Abort(404)
	}
	if !canSimulate(adminaccess.Current(r)) {
		return web.Abort(403)
	}
	var filter struct {
		Search string `json:"q"`
	}
	if err := r.QueryInto(&filter); err != nil {
		return web.Fail(err)
	}
	if len([]rune(filter.Search)) > 120 {
		return web.Abort(400)
	}
	products, err := operations.SearchChoices(db.Writer(r), strings.TrimSpace(filter.Search))
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(products).WithHeader("Cache-Control", "no-store")
}

type Preview struct{}

func (Preview) Store(r *web.Request) *web.Response {
	if services.From(r).Network != nil {
		return web.Abort(404)
	}
	actor := adminaccess.Current(r)
	if !canSimulate(actor) {
		return web.Abort(403)
	}
	in, err := r.Validate[operations.PreviewInput]()
	if err != nil {
		return web.Fail(err)
	}
	if in.GroupID != 0 && !actor.Has(adminaccess.GroupsRead) || in.Coupon != "" && !actor.Has(adminaccess.PromotionsRead) {
		return web.Abort(403)
	}
	result, err := operations.PreviewPurchase(r, in)
	if err != nil {
		return web.Fail(err)
	}
	if !actor.Has(adminaccess.RegistrationRead) {
		result.Required = nil
	}
	return web.JSON(result).WithHeader("Cache-Control", "no-store")
}
