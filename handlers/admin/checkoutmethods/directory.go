package checkoutmethods

import (
	"context"
	"errors"
	"slices"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/services"
	"app/support/adminaccess"
	"app/support/checkout"
	"app/support/fiscal"
)

type Family string

const (
	Shipping Family = "shipping"
	Payments Family = "payments"
)

func (f Family) ReadPermission() adminaccess.Permission {
	if f == Shipping {
		return adminaccess.ShippingRead
	}
	return adminaccess.PaymentMethodsRead
}
func (f Family) WritePermission() adminaccess.Permission {
	switch f {
	case Shipping:
		return adminaccess.ShippingWrite
	case Payments:
		return adminaccess.PaymentMethodsWrite
	}
	return adminaccess.SettingsWrite
}
func (f Family) Path() string { return "/admin/settings/" + string(f) }

func (f Family) kinds() []string {
	if f == Shipping {
		return []string{checkout.Courier, checkout.Pickup, checkout.FreeShipping}
	}
	return []string{checkout.BankTransfer, checkout.CashOnDelivery, checkout.OnlineCheckout}
}

func (f Family) includes(kind string) bool { return slices.Contains(f.kinds(), kind) }

func (f Family) editorPath(id int64, kind string) string {
	if id == 0 {
		return f.Path() + "/new?kind=" + kind
	}
	return f.Path() + "/" + strconv.FormatInt(id, 10)
}

func (f Family) Index(r *web.Request) *web.Response {
	settings, err := fiscal.Load(db.Writer(r))
	if err != nil {
		return web.Fail(err)
	}
	methods, err := checkout.All(db.Writer(r))
	if err != nil {
		return web.Fail(err)
	}
	type row struct {
		ProviderID     *string  `json:"provider_id,omitempty"`
		ID             int64    `json:"id"`
		Name           string   `json:"name"`
		Kind           string   `json:"kind"`
		Active         bool     `json:"active"`
		BankNeedsSetup bool     `json:"bank_needs_setup"`
		FeeKind        string   `json:"fee_kind"`
		FeeValue       int64    `json:"fee_value"`
		ThresholdCents int64    `json:"threshold_cents"`
		Countries      []string `json:"countries"`
	}
	rows := make([]row, 0, len(methods))
	for _, method := range methods {
		if f.includes(method.Kind) {
			rows = append(rows, row{ProviderID: method.ProviderID, ID: method.ID, Name: method.Name, Kind: method.Kind, Active: method.Active,
				BankNeedsSetup: method.Active && !method.ValidBankDetails(),
				FeeKind:        method.FeeKind, FeeValue: method.FeeValue, ThresholdCents: method.ThresholdCents, Countries: method.Countries})
		}
	}
	_, assisting := adminaccess.CurrentSupport(r)
	return inertia.Render("Admin/Checkout/MethodDirectory", inertia.Props{
		"ownerPayments": f == Payments && services.From(r).PaymentBridge != "" && adminaccess.Current(r).Owner() && !assisting,
		"family":        f, "path": f.Path(), "methods": rows, "currency": settings.Currency, "notice": r.Session().Get("checkout_notice"),
	})
}

func (f Family) Create(r *web.Request) *web.Response {
	kind, ok := f.newKind(r)
	if !ok {
		return web.Abort(404)
	}
	return f.renderEditor(r, 0, kind, nil, nil)
}

func (f Family) Edit(r *web.Request) *web.Response {
	id, err := r.PathInt("method")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	return f.renderEditor(r, id, "", nil, nil)
}

func (f Family) Store(r *web.Request) *web.Response {
	kind, ok := f.newKind(r)
	if !ok {
		return web.Abort(404)
	}
	return save(r, 0, f, kind)
}

func (f Family) Update(r *web.Request) *web.Response {
	id, err := r.PathInt("method")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	return save(r, id, f, "")
}

func (f Family) Destroy(r *web.Request) *web.Response { return destroy(r, f) }

func (f Family) newKind(r *web.Request) (string, bool) {
	query, err := r.Query[struct {
		Kind string `json:"kind"`
	}]()
	if query.Kind == "" {
		query.Kind = f.kinds()[0]
	}
	return query.Kind, err == nil && f.includes(query.Kind) && query.Kind != checkout.OnlineCheckout
}

func (f Family) renderEditor(r *web.Request, id int64, newKind string, draft *methodInput, issues validation.Errors) *web.Response {
	props, err := db.TransactionValue(db.Writer(r), func(ctx context.Context) (inertia.Props, error) {
		props, err := methodConfiguration(ctx)
		if err != nil {
			return nil, err
		}
		method := checkout.Method{Kind: newKind, FeeKind: checkout.Fixed}
		if id != 0 {
			method, err = checkout.Methods.WhereIn("kind", f.kinds()).Find[checkout.Method](ctx, id)
			if err != nil {
				return nil, err
			}
			method.Countries, err = checkout.Destinations.WhereEq("method_id", id).OrderBy("country").Pluck[string](ctx, "country")
			if err != nil {
				return nil, err
			}
		}
		props["method"], props["editorPath"] = method, f.editorPath(id, newKind)
		return props, nil
	})
	if err != nil {
		return web.Fail(err)
	}
	props["managedPayments"] = services.From(r).Managed
	props["path"], props["family"] = f.Path(), f
	props["canWrite"], props["csrfToken"] = adminaccess.Current(r).Has(f.WritePermission()), r.Session().Token()
	props["providerAvailability"], props["notice"] = providerAvailability(r), r.Session().Get("checkout_notice")
	props["draft"], props["issues"] = draft, issues
	response := inertia.Render("Admin/Checkout/MethodForm", props)
	if len(issues) != 0 {
		return response.WithStatus(422)
	}
	return response
}

func methodFailure(r *web.Request, family Family, id int64, kind string, draft *methodInput, err error) *web.Response {
	var invalid *web.InputError
	if family != "" && errors.As(err, &invalid) {
		return family.renderEditor(r, id, kind, draft, invalid.Fields)
	}
	return web.Fail(err)
}
