package customerrecords

import (
	"context"
	"database/sql"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/models"
	"app/support/customerfields"
)

var billingTable = db.Table("customer_billing")

type Billing struct {
	Revision         *int64                  `json:"revision"`
	InvoiceRequested bool                    `json:"invoiceRequested"`
	Data             db.JSON[map[string]any] `json:"-"`
}

type BillingForm struct {
	Revision         *int64                         `json:"revision"`
	InvoiceRequested bool                           `json:"invoice_requested"`
	Values           customerfields.SubmittedValues `json:"values"`
}

func (editor Editor) Billing(ctx context.Context) (Billing, error) {
	stored, err := billingTable.WhereEq("customer_id", editor.CustomerID).
		Select("revision", "invoice_requested").SelectRaw("to_jsonb(customer_billing) AS data").First[Billing](ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return Billing{}, nil
	}
	return stored, err
}

func (editor Editor) SaveBilling(ctx context.Context, form BillingForm) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		customer, err := editor.lock(ctx)
		if err != nil {
			return err
		}
		owned := billingTable.WhereEq("customer_id", editor.CustomerID)
		revision, err := owned.Value[int64](ctx, "revision")
		creating := errors.Is(err, sql.ErrNoRows)
		if err != nil && !creating {
			return err
		}
		if (creating && form.Revision != nil) || (!creating && (form.Revision == nil || *form.Revision != revision)) {
			return staleBilling(ctx)
		}
		policy, err := editor.Policy(ctx)
		if err != nil {
			return err
		}
		values, failures := policy.Values(customerfields.Billing, customer.CustomerType, form.Values.Strings())
		if len(failures) != 0 {
			return &web.InputError{Fields: failures}
		}
		values["invoice_requested"] = form.InvoiceRequested || customer.CustomerType == models.BusinessCustomer
		if creating {
			values["customer_id"] = editor.CustomerID
			values["revision"] = customer.BillingRevisionFloor
			return billingTable.Insert(ctx, values)
		}
		values["revision"] = revision + 1
		_, err = owned.Update(ctx, values)
		return err
	})
}

func (editor Editor) DeleteBilling(ctx context.Context, expected *int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := editor.lock(ctx); err != nil {
			return err
		}
		owned := billingTable.WhereEq("customer_id", editor.CustomerID)
		revision, err := owned.Value[int64](ctx, "revision")
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if errors.Is(err, sql.ErrNoRows) || expected == nil || *expected != revision {
			return staleBilling(ctx)
		}
		if _, err := owned.Delete(ctx); err != nil {
			return err
		}
		// A replacement must have a different revision from the removed row.
		_, err = db.Table("customers").WhereEq("id", editor.CustomerID).
			Update(ctx, db.Values{"billing_revision_floor": revision + 1})
		return err
	})
}

func staleBilling(ctx context.Context) error {
	return invalid("revision", lang.Get(ctx, "The billing details changed. Reload the page before trying again."))
}
