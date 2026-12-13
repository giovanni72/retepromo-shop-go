package checkout

import (
	"context"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/support/cart"
	"app/support/catalog"
	"app/support/fiscal"
	"app/support/shoplocale"
)

func SaveMethods(ctx context.Context, owner cart.Owner, selection Selection, revision *int64) (bool, error) {
	before, err := owner.Find(db.Writer(ctx), false)
	if err != nil {
		return false, err
	}
	plan, err := cart.PrepareCart(ctx, before.ID, nil)
	if err != nil {
		return false, err
	}
	return retryCommercialTransaction(ctx, db.TransactionValue, func(ctx context.Context) (bool, error) {
		settings, err := fiscal.SettingsTable.SharedLock().Find[fiscal.Settings](ctx, 1)
		if err != nil {
			return false, err
		}
		if err := requireGuestCheckout(ctx, owner.CustomerID); err != nil {
			return false, err
		}
		current, err := owner.Find(ctx, true)
		if err != nil {
			return false, err
		}
		if err := requireCartRevision(ctx, current, revision); err != nil {
			return false, err
		}
		draft, err := LoadDraft(ctx, current.ID)
		if err != nil {
			return false, err
		}
		if draft == nil {
			return false, incompleteDetails(ctx)
		}
		details := draft.Details.V
		if err := details.useAccountType(ctx, owner.CustomerID); err != nil {
			return false, err
		}
		clean, err := details.Validated(ctx)
		if err != nil {
			var invalid *web.InputError
			if errors.As(err, &invalid) {
				return false, incompleteDetails(ctx)
			}
			return false, err
		}
		quote, err := quoteCart(ctx, current, clean.Shipping["shipping_country"], settings, methodPricing{Selection: selection, defaults: true}, plan)
		if err != nil {
			return false, err
		}
		if len(quote.Cart.Lines) == 0 {
			return false, catalog.Invalid("methods", quote.Issue)
		}
		if quote.Selection != draft.Selection() {
			values := db.Values{"shipping_method_id": nil, "payment_method_id": nil}
			if quote.Selection.ShippingID != 0 {
				values["shipping_method_id"] = quote.Selection.ShippingID
			}
			if quote.Selection.PaymentID != 0 {
				values["payment_method_id"] = quote.Selection.PaymentID
			}
			if _, err := cart.CheckoutDrafts.WhereEq("cart_id", current.ID).Update(ctx, values); err != nil {
				return false, err
			}
			if err := current.Change(ctx); err != nil {
				return false, err
			}
		}
		return quote.MethodsChanged, nil
	})
}

func incompleteDetails(ctx context.Context) error {
	return catalog.Invalid("methods", shoplocale.Text(ctx, "Verifica e salva i dati dell’ordine prima di scegliere i metodi.", "Check and save the order details before choosing shipping and payment."))
}
