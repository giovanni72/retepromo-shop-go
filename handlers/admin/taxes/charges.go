package taxes

import (
	"context"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/support/catalog"
	"app/support/checkout"
	"app/support/fiscal"
)

type chargeClassesInput struct {
	fiscal.ChargeClasses
	fiscal.RevisionInput
}

func UpdateChargeClasses(r *web.Request) *web.Response { return updateChargeClasses(r, false) }

func SaveChargeClasses(r *web.Request) *web.Response { return updateChargeClasses(r, true) }

func updateChargeClasses(r *web.Request, dedicated bool) *web.Response {
	var input chargeClassesInput
	if err := r.BindInto(&input); err != nil {
		return savedPreferences(r, dedicated, input, err)
	}
	err := writeFiscal(r, input.FiscalRevision, func(ctx context.Context, _ fiscal.Settings) error {
		references := []struct {
			field string
			id    *int64
			kinds []string
		}{
			{"shipping_class_id", input.ShippingClassID, []string{checkout.Courier, checkout.Pickup}},
			{"payment_class_id", input.PaymentClassID, []string{checkout.BankTransfer, checkout.CashOnDelivery, checkout.OnlineCheckout}},
		}
		values := db.Values{}
		for _, ref := range references {
			if ref.id != nil {
				if err := requireActive(ctx, fiscal.Classes, *ref.id, ref.field); err != nil {
					return err
				}
			} else {
				inUse, err := checkout.Methods.WhereIn("kind", ref.kinds).WhereEq("active", true).
					WhereNull("tax_class_id").Where("fee_value", ">", 0).Exists(ctx)
				if err != nil {
					return err
				}
				if inUse {
					return catalog.Invalid(ref.field, lang.Get(r, "An active method with a fee uses this default class."))
				}
			}
			values[ref.field] = ref.id
		}
		return update(ctx, fiscal.SettingsTable, 1, values)
	})
	return savedPreferences(r, dedicated, input, err)
}

func chargePreview(r *web.Request, props inertia.Props) error {
	var input struct {
		Preview  bool   `json:"preview_charges"`
		Country  string `json:"charge_country" transform:"uppercase"`
		Shipping string `json:"shipping"`
		Payment  string `json:"payment"`
	}
	if err := r.QueryInto(&input); err != nil {
		return err
	}
	if !input.Preview {
		return nil
	}
	props["chargeInput"] = input
	shipping, validShipping := catalog.PriceCents(input.Shipping)
	payment, validPayment := catalog.PriceCents(input.Payment)
	if !validShipping || !validPayment {
		props["chargeError"] = lang.Get(r, "Enter two valid amounts. Use 0 for a free item.")
		return nil
	}
	quote, err := fiscal.QuoteCharges(r, input.Country, shipping, payment)
	var invalid *web.InputError
	if errors.As(err, &invalid) && len(invalid.Fields) > 0 && len(invalid.Fields[0].Messages) > 0 {
		props["chargeError"] = invalid.Fields[0].Messages[0]
		return nil
	}
	if err != nil {
		return err
	}
	props["chargeQuote"] = quote
	return nil
}
