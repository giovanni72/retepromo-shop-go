package checkout

import (
	"context"
	"fmt"
	"slices"

	"go.laravel.com/db"

	"app/internal/shopmodules"
	"app/services"
	"app/support/fiscal"
)

func RegisterPaymentMethods(ctx context.Context) error {
	providers := services.From(ctx).PaymentModules()
	if len(providers) == 0 {
		return nil
	}
	registered, err := Methods.WhereIn("provider_id", providers).Pluck[string](db.Writer(ctx), "provider_id")
	if err != nil || len(registered) == len(providers) {
		return err
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := fiscal.Lock(ctx); err != nil {
			return err
		}
		for _, provider := range providers {
			if slices.Contains(registered, provider) {
				continue
			}
			names := Methods.WhereEq("kind", OnlineCheckout)
			name := "Pagamento online (" + provider + ")"
			nameEN := "Online payment (" + provider + ")"
			if provider == shopmodules.PayPal {
				name, nameEN = "PayPal", "PayPal"
			}
			for suffix := 2; ; suffix++ {
				exists, err := names.WhereEq("name", name).Exists(ctx)
				if err != nil {
					return err
				}
				if !exists {
					break
				}
				name = fmt.Sprintf("Pagamento online (%s) %d", provider, suffix)
			}
			if _, err := Methods.InsertOrIgnore(ctx, db.Values{"name": name, "name_en": nameEN, "kind": OnlineCheckout, "provider_id": provider,
				"fee_kind": Fixed, "active": false, "sort_order": 50}); err != nil {
				return err
			}
		}
		return nil
	})
}
