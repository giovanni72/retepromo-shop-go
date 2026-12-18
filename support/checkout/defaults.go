package checkout

import (
	"context"
	"fmt"

	"go.laravel.com/db"
)

func InitializeDefaults(ctx context.Context) error {
	const country = "IT"
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := AllowedCountries.Insert(ctx, db.Values{"country": country}); err != nil {
			return fmt.Errorf("impostare l'Italia nel checkout: %w", err)
		}
		for _, method := range []struct {
			kind, name, englishName string
			order                   int
		}{
			{Courier, "Corriere", "Courier", 10},
			{Pickup, "Ritiro in sede", "Local pickup", 20},
			{FreeShipping, "Spedizione gratuita", "Free shipping", 30},
			{BankTransfer, "Bonifico bancario", "Bank transfer", 10},
			{CashOnDelivery, "Contrassegno", "Cash on delivery", 20},
		} {
			id, err := Methods.InsertGetID(ctx, db.Values{
				"kind": method.kind, "name": method.name, "name_en": method.englishName,
				"active": false, "fee_kind": Fixed, "sort_order": method.order,
			})
			if err != nil {
				return fmt.Errorf("creare il metodo %s: %w", method.kind, err)
			}
			if IsShipping(method.kind) {
				if err := Destinations.Insert(ctx, db.Values{"method_id": id, "country": country}); err != nil {
					return fmt.Errorf("impostare l'Italia per il metodo %s: %w", method.kind, err)
				}
			}
		}
		return nil
	})
}
