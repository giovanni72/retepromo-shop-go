package checkout

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/support/cart"
	"app/support/catalog"
	"app/support/customerfields"
	"app/support/fiscal"
	"app/support/shoplocale"
)

type Details struct {
	Contact          map[string]string   `json:"contact"`
	Shipping         map[string]string   `json:"shipping"`
	Billing          map[string]string   `json:"billing"`
	Kind             models.CustomerType `json:"kind"`
	InvoiceRequested bool                `json:"invoice_requested"`
	BillingSame      bool                `json:"billing_same,omitzero"`
}

// DetailsInput accepts blank form fields, which request binding converts to null.
type DetailsInput struct {
	Details
	Contact  customerfields.SubmittedValues `json:"contact"`
	Shipping customerfields.SubmittedValues `json:"shipping"`
	Billing  customerfields.SubmittedValues `json:"billing"`
}

func (input DetailsInput) Value() Details {
	details := input.Details
	details.Contact, details.Shipping, details.Billing = input.Contact.Strings(), input.Shipping.Strings(), input.Billing.Strings()
	return details
}

var billingAddressParts = [...]string{"country", "street", "number", "extra", "postal", "city", "region"}

type Draft struct {
	Details    db.JSON[Details]
	ShippingID *int64 `db:"shipping_method_id"`
	PaymentID  *int64 `db:"payment_method_id"`
}

func (draft Draft) Selection() Selection {
	selection := Selection{}
	if draft.ShippingID != nil {
		selection.ShippingID = *draft.ShippingID
	}
	if draft.PaymentID != nil {
		selection.PaymentID = *draft.PaymentID
	}
	return selection
}

func (details Details) Validated(ctx context.Context) (Details, error) {
	if details.Kind != models.PrivateCustomer && details.Kind != models.BusinessCustomer {
		return Details{}, catalog.Invalid("kind", shoplocale.Text(ctx, "Scegli Privato o Azienda.", "Select Individual or Business."))
	}
	policy, err := customerfields.Load(ctx)
	if err != nil {
		return Details{}, err
	}
	var invalid validation.Errors
	clean := func(scope customerfields.Scope, input map[string]string, prefix string) map[string]string {
		values, issues := policy.Values(scope, details.Kind, input)
		for _, issue := range issues {
			for _, message := range issue.Messages {
				invalid.Add(prefix+"."+issue.Field, message)
			}
		}
		result := make(map[string]string, len(values))
		for key, value := range values {
			result[key], _ = value.(string)
		}
		return result
	}
	details.Contact = clean(customerfields.Account, details.Contact, "contact")
	details.Shipping = clean(customerfields.Shipping, details.Shipping, "shipping")
	details.InvoiceRequested = details.InvoiceRequested || details.Kind == models.BusinessCustomer
	if details.InvoiceRequested {
		if details.BillingSame {
			details.Billing = billingFromShipping(details.Billing, details.Shipping)
		}
		details.Billing = clean(customerfields.Billing, details.Billing, "billing")
		if details.BillingSame && billingNeedsSeparateAddress(policy, details, invalid) {
			invalid.Add("billing_same", shoplocale.Text(ctx,
				"Completa separatamente l’indirizzo di fatturazione.",
				"Complete the billing address separately."))
		}
	} else {
		details.Billing = nil
	}
	if len(invalid) > 0 {
		return Details{}, &web.InputError{Fields: invalid}
	}
	valid, err := AllowedCountries.WhereEq("country", details.Shipping["shipping_country"]).Exists(ctx)
	if err != nil {
		return Details{}, err
	}
	if !valid {
		return Details{}, catalog.Invalid("shipping.shipping_country", shoplocale.Text(ctx, "La destinazione non è abilitata.", "The destination is unavailable."))
	}
	return details, nil
}

func billingFromShipping(billing, shipping map[string]string) map[string]string {
	address := make(map[string]string, len(billing)+len(billingAddressParts))
	maps.Copy(address, billing)
	for _, part := range billingAddressParts {
		if value := shipping["shipping_"+part]; value != "" {
			address["billing_"+part] = value
		} else {
			delete(address, "billing_"+part)
		}
	}
	return address
}

func billingNeedsSeparateAddress(policy customerfields.Policy, details Details, fields validation.Errors) bool {
	if len(fields) == 0 {
		return false
	}
	modes := policy.Choices(customerfields.Shipping)[details.Kind]
	for _, part := range billingAddressParts {
		key := "shipping_" + part
		if modes[key] != customerfields.Required && details.Shipping[key] == "" &&
			slices.ContainsFunc(fields, func(field validation.FieldError) bool { return field.Field == "billing.billing_"+part }) {
			return true
		}
	}
	return false
}

// SeparateBillingForEdit only changes the form when a shared address lacks required billing fields.
func (details Details) SeparateBillingForEdit(policy customerfields.Policy, fields validation.Errors) Details {
	if !details.BillingSame || !slices.ContainsFunc(fields, func(field validation.FieldError) bool { return field.Field == "billing_same" }) {
		return details
	}
	shipping := maps.Clone(details.Shipping)
	for key, mode := range policy.Choices(customerfields.Shipping)[details.Kind] {
		if mode == customerfields.Hidden {
			delete(shipping, key)
		}
	}
	details.Billing = billingFromShipping(details.Billing, shipping)
	details.BillingSame = false
	return details
}

func LoadDraft(ctx context.Context, cartID int64) (*Draft, error) {
	row, err := cart.CheckoutDrafts.WhereEq("cart_id", cartID).First[Draft](ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func SaveDetails(ctx context.Context, owner cart.Owner, input Details, revision *int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := fiscal.SettingsTable.SharedLock().Find[fiscal.Settings](ctx, 1); err != nil {
			return err
		}
		if err := requireGuestCheckout(ctx, owner.CustomerID); err != nil {
			return err
		}
		current, err := owner.Find(ctx, true)
		if err != nil {
			return err
		}
		if owner.CustomerID != 0 || revision != nil {
			if err := requireCartRevision(ctx, current, revision); err != nil {
				return err
			}
		}
		if err := input.useAccountType(ctx, owner.CustomerID); err != nil {
			return err
		}
		clean, err := input.Validated(ctx)
		if err != nil {
			return err
		}
		hasItems, err := cart.Items.WhereEq("cart_id", current.ID).Exists(ctx)
		if err != nil {
			return err
		}
		if !hasItems {
			return catalog.Invalid("cart", shoplocale.Text(ctx, "Il carrello è vuoto.", "Your cart is empty."))
		}
		return saveCartDetails(ctx, current, clean)
	})
}

func saveCartDetails(ctx context.Context, current cart.Cart, details Details) error {
	if _, err := cart.CheckoutDrafts.Upsert(ctx, []db.Values{{"cart_id": current.ID, "details": db.NewJSON(details)}}, []string{"cart_id"}, []string{"details"}); err != nil {
		return err
	}
	return current.Change(ctx)
}

func requireGuestCheckout(ctx context.Context, customerID int64) error {
	if customerID != 0 {
		return nil
	}
	settings, err := LoadSettings(ctx)
	if err != nil {
		return err
	}
	if !settings.GuestEnabled {
		return &web.Error{Status: 403}
	}
	return nil
}

func requireCartRevision(ctx context.Context, current cart.Cart, revision *int64) error {
	if revision == nil || *revision != current.Revision {
		return catalog.Invalid("cart", shoplocale.Text(ctx, "Il carrello o i dati d’ordine sono cambiati. Aggiorna la pagina e riprova.", "The cart or order details changed. Reload the page and try again."))
	}
	return nil
}

func (details *Details) useAccountType(ctx context.Context, customerID int64) error {
	if customerID == 0 {
		return nil
	}
	customer, err := db.Table("customers").WhereEq("active", true).SharedLock().Find[models.Customer](ctx, customerID)
	if err != nil {
		return err
	}
	if !customer.CanUseAccount() {
		return &web.Error{Status: 403}
	}
	details.Kind = customer.CustomerType
	return nil
}

func AccountDetails(ctx context.Context, customer models.Customer, policy customerfields.Policy) (Details, error) {
	details, err := profileDetails(ctx, customer, policy)
	if err != nil {
		return Details{}, err
	}
	address, err := db.Table("customer_addresses").WhereEq("customer_id", customer.ID).WhereEq("is_default", true).
		SelectRaw("to_jsonb(customer_addresses)").First[db.JSON[map[string]any]](ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Details{}, err
	}
	details.Shipping = policy.Visible(customerfields.Shipping, details.Kind, address.V)
	if phone := details.Shipping["phone"]; phone != "" {
		details.Contact["account_phone"] = phone
	}
	return details, nil
}

func profileDetails(ctx context.Context, customer models.Customer, policy customerfields.Policy) (Details, error) {
	details := Details{Kind: customer.CustomerType, InvoiceRequested: customer.CustomerType == models.BusinessCustomer,
		Contact: map[string]string{"email": customer.Email, "first_name": customer.FirstName, "last_name": customer.LastName}}
	if customer.Phone != nil {
		details.Contact["account_phone"] = *customer.Phone
	}
	billing, err := db.Table("customer_billing").WhereEq("customer_id", customer.ID).
		SelectRaw("to_jsonb(customer_billing)").First[db.JSON[map[string]any]](ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Details{}, err
	}
	if invoice, _ := billing.V["invoice_requested"].(bool); invoice {
		details.InvoiceRequested = true
	}
	details.BillingSame = errors.Is(err, sql.ErrNoRows)
	details.Billing = policy.Visible(customerfields.Billing, details.Kind, billing.V)
	return details, nil
}

func AddressDetails(ctx context.Context, customer models.Customer, id int64) (map[string]string, error) {
	policy, err := customerfields.Load(ctx)
	if err != nil {
		return nil, err
	}
	address, err := db.Table("customer_addresses").WhereEq("customer_id", customer.ID).
		SelectRaw("to_jsonb(customer_addresses)").Find[db.JSON[map[string]any]](ctx, id)
	if err != nil {
		return nil, err
	}
	return policy.Visible(customerfields.Shipping, customer.CustomerType, address.V), nil
}

func SnapshotFromDraft(ctx context.Context, guest Details, selection Selection, quote Quote) (Snapshot, error) {
	name := strings.TrimSpace(guest.Contact["first_name"] + " " + guest.Contact["last_name"])
	if name == "" {
		name = strings.TrimSpace(guest.Shipping["recipient_first_name"] + " " + guest.Shipping["recipient_last_name"])
	}
	snapshot, err := snapshotFromDetails(ctx, name, guest.Contact["email"], guest.Shipping, guest.Billing, guest.InvoiceRequested, selection, quote)
	snapshot.Details = &guest
	return snapshot, err
}
