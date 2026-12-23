package checkoutmethods

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/checkout"
	"app/support/customerfields"
	"app/support/fiscal"
	"app/support/operationlog"
)

func Index(r *web.Request) *web.Response {
	props, err := db.TransactionValue(r, configuration)
	if err != nil {
		return web.Fail(err)
	}
	props["paymentProviders"] = providerAvailability(r)
	return inertia.Render("Admin/Checkout/Methods", props)
}

func configuration(ctx context.Context) (inertia.Props, error) {
	props, err := methodConfiguration(ctx)
	if err != nil {
		return nil, err
	}
	methods, err := checkout.All(ctx)
	if err != nil {
		return nil, err
	}
	checkoutSettings, err := checkout.LoadSettings(ctx)
	if err != nil {
		return nil, err
	}
	enabledCountries, err := checkout.AllowedCountries.OrderBy("country").Pluck[string](ctx, "country")
	if err != nil {
		return nil, err
	}
	props["methods"], props["checkoutSettings"], props["enabledCountries"] = methods, checkoutSettings, enabledCountries
	return props, nil
}

func providerAvailability(r *web.Request) map[string]bool {
	available := map[string]bool{}
	for id := range services.From(r).PaymentGateways {
		available[id] = checkout.OnlineGateway(r, id) != nil
	}
	return available
}

func methodConfiguration(ctx context.Context) (inertia.Props, error) {
	settings, err := fiscal.SettingsTable.SharedLock().Find[fiscal.Settings](ctx, 1)
	if err != nil {
		return nil, err
	}
	revisions, err := checkout.LoadMethodRevisions(ctx)
	if err != nil {
		return nil, err
	}
	classes, err := fiscal.Classes.Select("id", "name", "active").OrderBy("name").Get[catalog.Choice](ctx)
	if err != nil {
		return nil, err
	}
	statuses, err := checkout.StatusChoices(ctx, true)
	if err != nil {
		return nil, err
	}
	return inertia.Props{
		"classes": classes, "countries": customerfields.Countries(), "settings": settings, "orderStatuses": slices.DeleteFunc(statuses, func(s checkout.OrderStatus) bool { return s.Production }),
		"methodRevisions": revisions,
	}, nil
}

func Store(r *web.Request) *web.Response { return save(r, 0, "", "") }

func Update(r *web.Request) *web.Response {
	id, err := r.PathInt("method")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	return save(r, id, "", "")
}

type MethodRevisionInput struct {
	ShippingRevision *int64 `json:"shipping_revision"`
	PaymentRevision  *int64 `json:"payment_revision"`
}

func (input MethodRevisionInput) check(ctx context.Context, revisions checkout.MethodRevisions, kind string) error {
	selected, current := input.PaymentRevision, revisions.Payment
	if checkout.IsShipping(kind) {
		selected, current = input.ShippingRevision, revisions.Shipping
	}
	if selected == nil || *selected != current {
		return staleMethods(ctx)
	}
	return nil
}

func staleMethods(ctx context.Context) error {
	return catalog.Invalid("method_revision", lang.Get(ctx, "Method settings changed. Reload the page before continuing."))
}

type methodInput struct {
	checkout.Method
	MethodRevisionInput
	EnglishName         validation.Sometimes[*string] `json:"name_en"`
	EnglishInstructions validation.Sometimes[*string] `json:"instructions_en"`
	Fee                 string                        `json:"fee"`
	Threshold           string                        `json:"threshold"`
	Currency            string                        `json:"currency"`
	PriceMode           string                        `json:"price_mode"`
	InitialStatus       validation.Sometimes[*int64]  `json:"initial_status_id"`
	Beneficiary         validation.Sometimes[*string] `json:"bank_beneficiary"`
	IBAN                validation.Sometimes[*string] `json:"bank_iban"`
	BIC                 validation.Sometimes[*string] `json:"bank_bic"`
}

func save(r *web.Request, id int64, family Family, newKind string) *web.Response {
	var input methodInput
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if family != "" {
		if !family.includes(input.Kind) || (id == 0 && input.Kind != newKind) {
			return web.Abort(404)
		}
	}
	if err := input.validate(r); err != nil {
		return methodFailure(r, family, id, newKind, &input, err)
	}
	savedID := id
	err := operationlog.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.LockActor(ctx, models.CurrentUser(r), family.WritePermission()); err != nil {
			return err
		}
		settings, err := fiscal.Lock(ctx)
		if err != nil {
			return err
		}
		if err := settings.CheckCurrency(r, input.Currency); err != nil {
			return err
		}
		if input.Currency == "" || input.PriceMode != settings.PriceMode {
			return staleMethods(r)
		}
		revisions, err := checkout.LoadMethodRevisions(ctx)
		if err != nil {
			return err
		}
		if err := input.check(r, revisions, input.Kind); err != nil {
			return err
		}
		if id == 0 && input.Kind == checkout.OnlineCheckout {
			return catalog.Invalid("kind", lang.Get(r, "The online method is added by the provider."))
		}
		var current checkout.Method
		if id != 0 {
			current, err = checkout.Methods.Find[checkout.Method](ctx, id)
			if err != nil {
				return err
			}
			if family != "" && (!family.includes(current.Kind) || current.Kind != input.Kind) {
				return sql.ErrNoRows
			}
			if checkout.IsShipping(current.Kind) != checkout.IsShipping(input.Kind) {
				if err := input.check(r, revisions, current.Kind); err != nil {
					return err
				}
			}
			if (current.ProviderID != nil || input.Kind == checkout.OnlineCheckout) && input.Kind != current.Kind {
				return catalog.Invalid("kind", lang.Get(r, "The type of online method is associated with the provider."))
			}
			if current.ProviderID != nil && services.From(r).Managed && input.Active != current.Active {
				return catalog.Invalid("active", lang.Get(r, "The owner can change the status from the Payments section."))
			}
			if current.ProviderID != nil && *current.ProviderID == "payment-paypal" {
				if input.FeeValue != 0 {
					return catalog.Invalid("fee", lang.Get(r, "For PayPal the commission must be zero."))
				}
				if input.Active && settings.Currency == "RON" {
					return catalog.Invalid("active", lang.Get(r, "PayPal does not support the RON currency."))
				}
			}
			if input.Active && current.ProviderID != nil && checkout.OnlineGateway(ctx, *current.ProviderID) == nil {
				return catalog.Invalid("active", lang.Get(r, "Configure the provider before you activate the method."))
			}
		}
		class := input.Class(settings)
		if input.Active && input.FeeValue > 0 && class == nil {
			return catalog.Invalid("tax_class_id", lang.Get(r, "Assign a VAT class to the method or tax settings."))
		}
		if class != nil {
			active, err := fiscal.Classes.WhereEq("id", *class).WhereEq("active", true).Exists(ctx)
			if err != nil {
				return err
			}
			if !active {
				return catalog.Invalid("tax_class_id", lang.Get(r, "Choose an active tax class."))
			}
		}
		values := db.Values{"name": input.Name, "kind": input.Kind, "instructions": input.Instructions, "active": input.Active,
			"sort_order": input.SortOrder, "delivery_days": input.DeliveryDays, "fee_kind": input.FeeKind, "fee_value": input.FeeValue,
			"threshold_cents": input.ThresholdCents, "tax_class_id": input.TaxClassID}
		if input.EnglishName.Present {
			values["name_en"] = optionalText(input.EnglishName.Value)
		}
		if input.EnglishInstructions.Present {
			values["instructions_en"] = optionalText(input.EnglishInstructions.Value)
		}
		if input.InitialStatus.Present && input.InitialStatus.Value != nil {
			status, err := checkout.OrderStatuses.SharedLock().Find[checkout.OrderStatus](ctx, *input.InitialStatus.Value)
			if errors.Is(err, sql.ErrNoRows) || (err == nil && (!checkout.IsCheckoutPayment(input.Kind) || !status.Manual() || status.Production)) {
				return catalog.Invalid("initial_status_id", lang.Get(r, "Choose an initial status available for payment."))
			}
			if err != nil {
				return err
			}
		}
		if input.InitialStatus.Present || !checkout.IsCheckoutPayment(input.Kind) {
			values["initial_status_id"] = input.InitialStatus.Value
		}
		bank, err := input.bankDetails(ctx, current)
		if err != nil {
			return err
		}
		values["bank_beneficiary"], values["bank_iban"], values["bank_bic"] = bank.Beneficiary, bank.IBAN, bank.BIC
		if id == 0 {
			savedID, err = checkout.Methods.InsertGetID(ctx, values)
		} else {
			var count int64
			count, err = checkout.Methods.WhereEq("id", id).Update(ctx, values)
			if err == nil && count == 0 {
				return sql.ErrNoRows
			}
		}
		if err != nil {
			return err
		}
		if _, err := checkout.Destinations.WhereEq("method_id", savedID).WhereNotIn("country", input.Countries).Delete(ctx); err != nil {
			return err
		}
		rows := make([]db.Values, 0, len(input.Countries))
		for _, country := range input.Countries {
			rows = append(rows, db.Values{"method_id": savedID, "country": country})
		}
		if len(rows) == 0 {
			return nil
		}
		_, err = checkout.Destinations.InsertOrIgnore(ctx, rows...)
		return err
	})
	if db.IsUniqueViolation(err) {
		err = catalog.Invalid("name", lang.Get(r, "There is already a method of this type with the same name."))
	}
	if err != nil {
		return methodFailure(r, family, id, newKind, &input, err)
	}
	if family != "" {
		return web.Redirect(family.editorPath(savedID, "")).With("checkout_notice", lang.Get(r, "Method saved."))
	}
	return saved(r, nil)
}

func (input methodInput) bankDetails(ctx context.Context, current checkout.Method) (checkout.BankDetails, error) {
	var bank checkout.BankDetails
	if input.Kind != checkout.BankTransfer {
		return bank, nil
	}
	bank = checkout.BankDetails{Beneficiary: current.BankBeneficiary, IBAN: current.BankIBAN, BIC: current.BankBIC}
	if input.Beneficiary.Present {
		bank.Beneficiary = strings.TrimSpace(optionalText(input.Beneficiary.Value))
	}
	if input.IBAN.Present {
		bank.IBAN = checkout.NormalizeBankCode(optionalText(input.IBAN.Value))
	}
	if input.BIC.Present {
		bank.BIC = checkout.NormalizeBankCode(optionalText(input.BIC.Value))
	}
	var invalid validation.Errors
	catalog.CheckText(ctx, &invalid, "bank_beneficiary", bank.Beneficiary, 160, input.Active, false)
	if (input.Active || bank.IBAN != "") && !checkout.ValidIBAN(bank.IBAN) {
		invalid.Add("bank_iban", lang.Get(ctx, "Enter an IBAN with a valid format and check digits."))
	}
	if bank.BIC != "" && !checkout.ValidBIC(bank.BIC) {
		invalid.Add("bank_bic", lang.Get(ctx, "Enter a valid BIC/SWIFT code of 8 or 11 characters."))
	}
	if len(invalid) > 0 {
		return checkout.BankDetails{}, &web.InputError{Fields: invalid}
	}
	return bank, nil
}

func (input *methodInput) validate(ctx context.Context) error {
	var invalid validation.Errors
	catalog.CheckText(ctx, &invalid, "name", input.Name, 100, true, false)
	catalog.CheckText(ctx, &invalid, "instructions", input.Instructions, 2000, false, true)
	catalog.CheckText(ctx, &invalid, "name_en", optionalText(input.EnglishName.Value), 100, false, false)
	catalog.CheckText(ctx, &invalid, "instructions_en", optionalText(input.EnglishInstructions.Value), 2000, false, true)
	var valid bool
	input.FeeValue, valid = catalog.PriceCents(input.Fee)
	if !valid || (input.FeeKind != checkout.Fixed && input.FeeKind != checkout.Percent) || (input.FeeKind == checkout.Percent && input.FeeValue > 10000) {
		invalid.Add("fee", lang.Get(ctx, "Enter a valid amount or a percentage from 0 to 100."))
	} else if input.Kind == checkout.FreeShipping && (input.FeeKind != checkout.Fixed || input.FeeValue != 0) {
		invalid.Add("fee", lang.Get(ctx, "Free shipping requires a fixed cost of zero."))
	}
	input.ThresholdCents, valid = catalog.PriceCents(input.Threshold)
	if !valid {
		invalid.Add("threshold", lang.Get(ctx, "Enter a valid threshold. Use 0 for no threshold."))
	} else if input.Kind == checkout.FreeShipping && input.ThresholdCents != 0 {
		invalid.Add("threshold", lang.Get(ctx, "Free shipping is available without a threshold."))
	}
	if input.Kind == checkout.FreeShipping && input.TaxClassID != nil {
		invalid.Add("tax_class_id", lang.Get(ctx, "Free shipping does not use a VAT class."))
	}
	if !checkout.IsShipping(input.Kind) && !checkout.IsCheckoutPayment(input.Kind) {
		invalid.Add("kind", lang.Get(ctx, "Choose a method type."))
	}
	if input.SortOrder < 0 || input.SortOrder > catalog.MaxQuantity {
		invalid.Add("sort_order", lang.Get(ctx, "Enter a valid position."))
	}
	if input.DeliveryDays != nil && (!checkout.IsShipping(input.Kind) || *input.DeliveryDays < 0 || *input.DeliveryDays > 365) {
		invalid.Add("delivery_days", lang.Get(ctx, "Enter 0 to 365 days for a delivery method."))
	}
	if input.Active && checkout.IsShipping(input.Kind) && len(input.Countries) == 0 {
		invalid.Add("countries", lang.Get(ctx, "Choose at least one country served."))
	}
	countries, err := validCountries(ctx, input.Countries)
	if err != nil {
		invalid.Add("countries", lang.Get(ctx, "Select valid countries."))
	} else {
		input.Countries = countries
	}
	if len(invalid) > 0 {
		return &web.InputError{Fields: invalid}
	}
	return nil
}

func optionalText(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func Destroy(r *web.Request) *web.Response { return destroy(r, "") }

func destroy(r *web.Request, family Family) *web.Response {
	id, err := r.PathInt("method")
	if err != nil {
		return web.Fail(err)
	}
	if family != "" && id < 1 {
		return web.Abort(404)
	}
	var input struct {
		MethodRevisionInput
		Confirm bool `json:"confirm"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if family != "" && !input.Confirm {
		return methodFailure(r, family, id, "", nil, catalog.Invalid("confirm", lang.Get(r, "Confirm deletion of the method.")))
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.LockActor(ctx, models.CurrentUser(r), family.WritePermission()); err != nil {
			return err
		}
		if _, err := fiscal.Lock(ctx); err != nil {
			return err
		}
		method, err := checkout.Methods.Find[checkout.Method](ctx, id)
		if err != nil {
			return err
		}
		if family != "" && !family.includes(method.Kind) {
			return sql.ErrNoRows
		}
		revisions, err := checkout.LoadMethodRevisions(ctx)
		if err != nil {
			return err
		}
		if err := input.check(r, revisions, method.Kind); err != nil {
			return err
		}
		if method.ProviderID != nil {
			return catalog.Invalid("kind", lang.Get(r, "Disable the online method to remove it from checkout."))
		}
		_, err = checkout.Methods.WhereEq("id", id).Delete(ctx)
		return err
	})
	if err != nil {
		return methodFailure(r, family, id, "", nil, err)
	}
	if family != "" {
		return web.Redirect(family.Path()).With("checkout_notice", lang.Get(r, "Method deleted."))
	}
	return saved(r, nil)
}

func saved(r *web.Request, err error) *web.Response {
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Up-to-date checkout methods."))
	return web.RedirectRoute("catalog.checkout-methods")
}
