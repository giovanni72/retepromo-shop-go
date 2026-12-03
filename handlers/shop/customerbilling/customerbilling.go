package customerbilling

import (
	"context"
	"database/sql"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/support/customerfields"
)

var billingTable = db.Table("customer_billing")

type billing struct {
	Revision         *int64                  `json:"revision"`
	InvoiceRequested bool                    `json:"invoiceRequested"`
	Data             db.JSON[map[string]any] `json:"-"`
}

func Edit(r *web.Request) *web.Response {
	customer := models.CurrentCustomer(r)
	stored, err := billingTable.WhereEq("customer_id", customer.ID).
		Select("revision", "invoice_requested").SelectRaw("to_jsonb(customer_billing) AS data").First[billing](r)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return web.Fail(err)
	}
	policy, err := customerfields.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	values := policy.Visible(customerfields.Billing, customer.CustomerType, stored.Data.V)
	if stored.Revision == nil {
		values["billing_country"] = "IT"
	}
	return inertia.Render("Shop/Customer/Billing", inertia.Props{
		"billing": stored, "values": values, "customerType": customer.CustomerType,
		"fieldSettings": customerfields.FormProps(policy, customerfields.Billing, customer.CustomerType),
	})
}

func Update(r *web.Request) *web.Response {
	var form struct {
		Revision         *int64            `json:"revision"`
		InvoiceRequested bool              `json:"invoice_requested"`
		Values           map[string]string `json:"values"`
	}
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	customerID := models.CurrentCustomer(r).ID
	err := db.Transaction(r, func(ctx context.Context) error {
		kind, err := db.Table("customers").WhereEq("id", customerID).WhereEq("active", true).
			LockForUpdate().Value[models.CustomerType](ctx, "customer_type")
		if err != nil {
			return err
		}
		owned := billingTable.WhereEq("customer_id", customerID)
		revision, err := owned.Value[int64](ctx, "revision")
		creating := errors.Is(err, sql.ErrNoRows)
		if err != nil && !creating {
			return err
		}
		if (creating && form.Revision != nil) || (!creating && (form.Revision == nil || *form.Revision != revision)) {
			return &web.InputError{Fields: validation.Errors{{Field: "revision", Messages: []string{"I dati di fatturazione sono cambiati. Ricarica la pagina prima di riprovare."}}}}
		}
		policy, err := customerfields.Load(ctx)
		if err != nil {
			return err
		}
		values, invalid := policy.Values(customerfields.Billing, kind, form.Values)
		if len(invalid) != 0 {
			return &web.InputError{Fields: invalid}
		}
		values["invoice_requested"] = form.InvoiceRequested || kind == models.BusinessCustomer
		if creating {
			values["customer_id"] = customerID
			return billingTable.Insert(ctx, values)
		}
		values["revision"] = revision + 1
		_, err = owned.Update(ctx, values)
		return err
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Dati di fatturazione salvati.")
	return web.RedirectRoute("dashboard")
}
