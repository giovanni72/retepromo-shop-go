package paymentconnections

import (
	"context"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/internal/shopmodules"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/checkout"
	"app/support/fiscal"
	"app/support/operationlog"
)

func directOwner(r *web.Request) bool {
	svc := services.From(r)
	_, support := adminaccess.CurrentSupport(r)
	return svc.Managed && svc.PaymentBridge != "" && r.Header.Get("X-Shop-Payment-Bridge") == svc.PaymentBridge && !support && adminaccess.Current(r).Owner()
}
func Index(r *web.Request) *web.Response {
	if !directOwner(r) {
		return web.Abort(403)
	}
	return identity(r, "view")
}
func identity(r *web.Request, proof string) *web.Response {
	user := models.CurrentUser(r)
	state := map[string]any{"actor": user.ID, "version": user.AdminAccessVersion}
	for _, provider := range []string{shopmodules.Stripe, shopmodules.PayPal} {
		if g, ok := services.From(r).PaymentGateways[provider].(*shopmodules.PaymentClient); ok {
			state[provider] = g.LastSignedEvent()
		}
	}
	return web.JSON(state).WithHeader("X-Shop-Payment-Owner", proof).WithHeader("Cache-Control", "no-store")
}

type proposal struct {
	Password string `json:"password"`
	Active   *bool  `json:"active"`
	Provider string `json:"provider"`
	Webhook  string `json:"webhook"`
}

func Store(r *web.Request) *web.Response {
	if !directOwner(r) {
		return web.Abort(403)
	}
	input, err := r.Bind[proposal]()
	if err != nil || len(input.Password) > 1024 {
		return web.Abort(422)
	}
	if err = adminaccess.ConfirmOwner(r, models.CurrentUser(r), input.Password); err != nil {
		return web.Fail(err)
	}
	if input.Active != nil {
		if err = activate(r, input); err != nil {
			return web.Fail(err)
		}
	}
	return identity(r, "confirmed")
}
func activate(r *web.Request, in proposal) error {
	if in.Provider != shopmodules.Stripe && in.Provider != shopmodules.PayPal {
		return catalog.Invalid("provider", lang.Get(r, "Provider not available."))
	}
	var gateway *shopmodules.PaymentClient
	if *in.Active {
		gateway, _ = checkout.OnlineGateway(r, in.Provider).(*shopmodules.PaymentClient)
		if gateway == nil || gateway.Verify(r, in.Webhook) != nil {
			return catalog.Invalid("provider", lang.Get(r, "Check the provider's connection and package."))
		}
		if err := checkout.RegisterPaymentMethods(r); err != nil {
			return err
		}
	}
	return operationlog.Transaction(r, func(ctx context.Context) error {
		role, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.PaymentMethodsWrite)
		if err != nil {
			return err
		}
		if !role.Owner() {
			return catalog.Invalid("provider", lang.Get(r, "Operation reserved to the owner."))
		}
		settings, err := fiscal.Lock(ctx)
		if err != nil {
			return err
		}
		q := checkout.Methods.WhereEq("provider_id", in.Provider)
		method, err := q.LockForUpdate().First[checkout.Method](ctx)
		if err != nil {
			return err
		}
		if *in.Active && (!gateway.SupportsCurrency(settings.Currency) || method.FeeValue != 0 && (in.Provider == shopmodules.PayPal || method.Class(settings) == nil)) {
			return catalog.Invalid("provider", lang.Get(r, "Check currency and commissions of the method."))
		}
		if *in.Active {
			if class := method.Class(settings); class != nil {
				valid, e := fiscal.Classes.WhereEq("id", *class).WhereEq("active", true).Exists(ctx)
				if e != nil {
					return e
				}
				if !valid {
					return catalog.Invalid("provider", lang.Get(r, "Check the VAT class."))
				}
			}
		}
		operationlog.Observe(ctx, "payments.activation", method.ID)
		_, err = q.Update(ctx, db.Values{"active": *in.Active})
		return err
	})
}
