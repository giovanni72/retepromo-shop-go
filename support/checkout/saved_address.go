package checkout

import (
	"context"
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/models"
	"app/support/cart"
	"app/support/catalog"
	"app/support/customerfields"
	"app/support/fiscal"
	"app/support/shoplocale"
)

func UseSavedAddress(ctx context.Context, actor models.Customer, addressID int64, revision *int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := fiscal.SettingsTable.SharedLock().Find[fiscal.Settings](ctx, 1); err != nil {
			return err
		}
		current, err := (cart.Owner{CustomerID: actor.ID}).Find(ctx, true)
		if err != nil {
			return err
		}
		if err := requireCartRevision(ctx, current, revision); err != nil {
			return err
		}
		customer, err := db.Table("customers").SharedLock().Find[models.Customer](ctx, actor.ID)
		if err != nil {
			return err
		}
		if !customer.Active || !customer.CanUseAccount() || customer.AccessVersion != actor.AccessVersion {
			return &web.Error{Status: http.StatusForbidden}
		}
		address, err := db.Table("customer_addresses").WhereEq("customer_id", customer.ID).
			SelectRaw("to_jsonb(customer_addresses)").SharedLock().Find[db.JSON[map[string]any]](ctx, addressID)
		if err != nil {
			return err
		}
		allowed, err := AllowedCountries.WhereEq("country", address.V["shipping_country"]).Exists(ctx)
		if err != nil {
			return err
		}
		if !allowed {
			return catalog.Invalid("address", shoplocale.Text(ctx, "La destinazione di questo indirizzo non è abilitata.", "This address is in an unavailable shipping country."))
		}
		hasItems, err := cart.Items.WhereEq("cart_id", current.ID).Exists(ctx)
		if err != nil {
			return err
		}
		if !hasItems {
			return catalog.Invalid("cart", shoplocale.Text(ctx, "Il carrello è vuoto.", "Your cart is empty."))
		}
		policy, err := customerfields.Load(ctx)
		if err != nil {
			return err
		}
		draft, err := LoadDraft(ctx, current.ID)
		if err != nil {
			return err
		}
		var details Details
		if draft == nil {
			details, err = profileDetails(ctx, customer, policy)
			if err != nil {
				return err
			}
		} else {
			details = draft.Details.V
			details.Kind = customer.CustomerType
			if details.Contact == nil {
				details.Contact = make(map[string]string)
			}
			for field, value := range map[string]string{
				"email": customer.Email, "first_name": customer.FirstName, "last_name": customer.LastName,
			} {
				if details.Contact[field] == "" {
					details.Contact[field] = value
				}
			}
		}
		details.ApplyShipping(policy.Visible(customerfields.Shipping, details.Kind, address.V))
		return saveCartDetails(ctx, current, details)
	})
}

func (details *Details) ApplyShipping(address map[string]string) {
	address["delivery_notes"] = details.Shipping["delivery_notes"]
	details.Shipping = address
	if phone, exists := address["phone"]; exists {
		if details.Contact == nil {
			details.Contact = make(map[string]string)
		}
		details.Contact["account_phone"] = phone
	}
}

func MatchingAddress(addresses []Address, policy customerfields.Policy, details Details) int64 {
	for _, address := range addresses {
		if address.Country == "" || address.Country != details.Shipping["shipping_country"] {
			continue
		}
		shipping := policy.Visible(customerfields.Shipping, details.Kind, address.Data.V)
		matches := true
		for field, value := range shipping {
			if field != "delivery_notes" && details.Shipping[field] != value {
				matches = false
				break
			}
		}
		if matches {
			return address.ID
		}
	}
	return 0
}
