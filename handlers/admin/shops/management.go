package shops

import (
	"errors"

	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/internal/shopmodules"
	"app/internal/shops"
	"app/models"
	"app/services"
	"app/support/adminaccess"
)

type Modules struct{}
type Deletions struct{}
type moduleAssignment struct {
	PayPal       *shopmodules.TenantPayPal `json:"paypal"`
	VerifyPayPal bool                      `json:"verifyPaypal"`
	Remove       []string                  `json:"remove"`
	Revision     *int64                    `json:"revision"`
	Stripe       *shopmodules.TenantStripe `json:"stripe"`
	Domain       string                    `json:"domain"`
	Reference    string                    `json:"reference"`
	Password     string                    `json:"password"`
	Modules      []string                  `json:"modules"`
}
type deletion struct {
	Domain       string `json:"domain"`
	Reference    string `json:"reference"`
	Password     string `json:"password"`
	Confirmation string `json:"confirmation"`
	Backup       string `json:"backup"`
	EraseCopies  bool   `json:"eraseCopies"`
}

func (Modules) Store(r *web.Request) *web.Response {
	svc := services.From(r)
	if svc.Network == nil {
		return web.Abort(404)
	}
	f, err := r.Bind[moduleAssignment]()
	if err != nil {
		return web.Fail(err)
	}
	if f.Revision == nil || !shopmodules.ValidSelection(f.Modules, f.Remove) || len(f.Domain) > 253 || len(f.Reference) != 32 || len(f.Password) > 1024 {
		return web.Invalid("modules", lang.Get(r, "Check the selected store and modules."))
	}
	if err = adminaccess.ConfirmOwner(r, models.CurrentUser(r), f.Password); err != nil {
		return web.Fail(err)
	}
	if f.VerifyPayPal {
		if err = svc.Network.VerifyPayPal(r, f.Domain, f.Reference, f.PayPal); err != nil {
			return web.Invalid("modules", shops.ErrPayPal.Error())
		}
		return web.JSON(map[string]bool{"verified": true}).WithHeader("Cache-Control", "no-store")
	}
	for _, id := range f.Modules {
		if !canAssignModule(r, id) {
			return web.Invalid("modules", lang.Get(r, "Select only available modules in the central panel."))
		}
	}
	shop, err := svc.Network.ChangeCentralModules(r, f.Domain, f.Reference, shops.ModuleChange{Add: f.Modules, Remove: f.Remove, Revision: f.Revision, Stripe: f.Stripe, PayPal: f.PayPal, Actor: models.CurrentUser(r).ID})
	for _, known := range []error{shops.ErrPlanMinimum, shops.ErrOrders, shops.ErrPlanRuntime, shops.ErrSubscriptionModules, shops.ErrRevision, shops.ErrImports, shops.ErrPayments, shops.ErrCarts, shops.ErrStripe, shops.ErrPayPal, shops.ErrHandover} {
		if errors.Is(err, known) {
			return web.Invalid("modules", known.Error())
		}
	}
	if err != nil {
		return web.Invalid("modules", lang.Get(r, "Unsuccessful assignment. Reload the list of shops."))
	}
	return web.JSON(map[string]any{"modules": shop.Modules, "revision": shop.Revision, "paypalConfigured": shop.PayPalConfigured, "paypalUnavailable": shop.PayPalUnavailable, "paypalPackageBlocked": shop.PayPalPackageBlocked, "stripeConfigured": shop.StripeConfigured, "stripeUnavailable": shop.StripeUnavailable, "stripePackageBlocked": shop.StripePackageBlocked}).WithHeader("Cache-Control", "no-store")
}

func (Deletions) Store(r *web.Request) *web.Response {
	svc := services.From(r)
	if svc.Network == nil {
		return web.Abort(404)
	}
	f, err := r.Bind[deletion]()
	if err != nil {
		return web.Fail(err)
	}
	if f.Domain == "" || len(f.Domain) > 253 || len(f.Reference) != 32 || f.Domain != f.Confirmation || len(f.Password) > 1024 {
		return web.Invalid("confirmation", lang.Get(r, "Type the exact domain of the store."))
	}
	if err = adminaccess.ConfirmOwner(r, models.CurrentUser(r), f.Password); err != nil {
		return web.Fail(err)
	}
	if f.Backup == "none" && !f.EraseCopies {
		return web.Invalid("backup", lang.Get(r, "Reload the page to confirm the cancellation of previous copies."))
	}
	backup, err := svc.Network.Remove(r, f.Domain, f.Reference, f.Backup)
	if errors.Is(err, shops.ErrBackup) {
		return web.Invalid("backup", lang.Get(r, "Unfinished backup. Deleted. Check space, files and PostgreSQL tools."))
	}
	if errors.Is(err, shops.ErrDamagedArchive) {
		return web.Invalid("backup", lang.Get(r, "Backup missing or modified. Restore the original copy before continuing."))
	}
	if errors.Is(err, shops.ErrPlacement) {
		return web.Invalid("domain", lang.Get(r, "Store deleted. Check domain assignment in the management of nodes."))
	}
	if errors.Is(err, shops.ErrPending) {
		return web.Invalid("domain", lang.Get(r, "Unfinished removal. Reload the list and resume the operation."))
	}
	if err != nil {
		return web.Invalid("domain", lang.Get(r, "Do not delete the store. Reload the list and check the data."))
	}
	svc.Network.Record(f.Domain, models.CurrentUser(r).ID, "Negozio eliminato", f.Backup+" "+backup)
	return web.JSON(map[string]string{"backup": backup}).WithHeader("Cache-Control", "no-store")
}

func (Modules) Index(r *web.Request) *web.Response {
	n := services.From(r).Network
	if n == nil {
		return web.Abort(404)
	}
	f, err := r.Query[struct {
		Domain    string `json:"domain"`
		Reference string `json:"reference"`
		Before    int64  `json:"before"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	rows, err := n.ModuleHistory(r, f.Domain, f.Reference, f.Before)
	if err != nil {
		return web.Invalid("domain", lang.Get(r, "Historic not available. Reload the page."))
	}
	return web.JSON(rows).WithHeader("Cache-Control", "no-store")
}
