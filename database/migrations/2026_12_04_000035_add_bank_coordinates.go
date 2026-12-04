package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addBankCoordinates(ctx context.Context) error {
	return schema.Alter(ctx, "shop_checkout_methods", func(t *schema.Blueprint) {
		t.String("bank_beneficiary").Length(160).Default("")
		t.String("bank_iban").Length(34).Default("")
		t.String("bank_bic").Length(11).Default("")
		t.Check("shop_method_bank_coordinates", `(bank_beneficiary='' AND bank_iban='' AND bank_bic='')
			OR (kind='bank_transfer' AND bank_beneficiary<>'' AND bank_iban<>'')`)
	})
}
