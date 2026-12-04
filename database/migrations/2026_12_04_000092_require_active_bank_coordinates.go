package migrations

import (
	"context"

	"go.laravel.com/db"
)

func requireActiveBankCoordinates(ctx context.Context) error {
	// Legacy methods remain editable, while every new or updated active transfer needs coordinates.
	_, err := db.Exec(ctx, `ALTER TABLE shop_checkout_methods
		DROP CONSTRAINT shop_method_bank_coordinates,
		ADD CONSTRAINT shop_method_bank_coordinates CHECK (
			kind = 'bank_transfer' OR (bank_beneficiary = '' AND bank_iban = '' AND bank_bic = '')
		),
		ADD CONSTRAINT shop_active_bank_transfer_coordinates CHECK (
			NOT active OR kind <> 'bank_transfer'
			OR (btrim(bank_beneficiary) <> '' AND bank_iban ~ '^[A-Z]{2}[0-9]{2}[A-Z0-9]{11,30}$')
		) NOT VALID`)
	return err
}
