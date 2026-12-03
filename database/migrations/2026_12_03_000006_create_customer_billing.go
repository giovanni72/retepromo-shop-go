package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCustomerBilling(ctx context.Context) error {
	return schema.Create(ctx, "customer_billing", func(table *schema.Blueprint) {
		table.ForeignID("customer_id").Primary()
		table.Foreign("customer_id").References("customers", "id").CascadeOnDelete()
		table.BigInteger("revision").Default(0)
		table.Boolean("invoice_requested").Default(false)
		table.String("billing_first_name").Length(100).Default("")
		table.String("billing_last_name").Length(100).Default("")
		table.String("billing_company").Length(160).Default("")
		table.String("billing_country").Length(2)
		table.String("billing_street").Length(160).Default("")
		table.String("billing_number").Length(20).Default("")
		table.String("billing_extra").Length(160).Default("")
		table.String("billing_postal").Length(20).Default("")
		table.String("billing_city").Length(100).Default("")
		table.String("billing_region").Length(100).Default("")
		table.String("vat_id").Length(40).Default("")
		table.String("tax_id").Length(40).Default("")
		table.String("recipient_code").Length(7).Default("")
		table.String("pec").Length(254).Default("")
	})
}
