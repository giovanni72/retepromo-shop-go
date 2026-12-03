package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createCustomerAddresses(ctx context.Context) error {
	if err := schema.Create(ctx, "customer_addresses", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("customer_id").Constrained().CascadeOnDelete()
		table.Index("customer_id")
		table.String("label").Length(80)
		table.Boolean("is_default").Default(false)
		table.BigInteger("revision").Default(0)
		table.String("recipient_first_name").Length(100).Default("")
		table.String("recipient_last_name").Length(100).Default("")
		table.String("shipping_company").Length(160).Default("")
		table.String("phone").Length(40).Default("")
		table.String("shipping_country").Length(2)
		table.String("shipping_street").Length(160).Default("")
		table.String("shipping_number").Length(20).Default("")
		table.String("shipping_extra").Length(160).Default("")
		table.String("shipping_postal").Length(20).Default("")
		table.String("shipping_city").Length(100).Default("")
		table.String("shipping_region").Length(100).Default("")
		table.Text("delivery_notes").Default("")
	}); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `CREATE UNIQUE INDEX customer_addresses_one_default ON customer_addresses (customer_id) WHERE is_default`)
	return err
}
