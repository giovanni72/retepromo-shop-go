package checkout

import (
	texts "app/resources/translations"
	"context"
	"errors"
	"math"

	"go.laravel.com/db"

	"app/support/cart"
	"app/support/catalog"
	"app/support/fiscal"
	"app/support/paymentgateways"
	"app/support/shoplocale"
)

type Option struct {
	baseName, baseInstructions string
	Kind                       string       `json:"kind"`
	EnteredCents               int64        `json:"entered_cents"`
	TaxClassID                 *int64       `json:"tax_class_id"`
	BasisPoints                int64        `json:"basis_points"`
	RateName                   string       `json:"rate_name"`
	ZoneName                   string       `json:"zone_name,omitempty"`
	InitialStatusID            *int64       `json:"initial_status_id,omitempty"`
	ProviderID                 string       `json:"provider_id,omitempty"`
	ProviderScope              string       `json:"provider_scope,omitempty"`
	Bank                       *BankDetails `json:"bank,omitempty"`

	ID             int64       `json:"id"`
	Name           string      `json:"name"`
	NameEN         string      `json:"name_en,omitempty"`
	Instructions   string      `json:"instructions"`
	InstructionsEN string      `json:"instructions_en,omitempty"`
	DeliveryDays   *int        `json:"delivery_days"`
	Fee            cart.Totals `json:"fee"`
}

func (o Option) localized(locale string) (name, instructions string) {
	name, instructions = o.Name, o.Instructions
	if locale == "en" {
		if o.NameEN != "" {
			name = o.NameEN
		}
		if o.InstructionsEN != "" {
			instructions = o.InstructionsEN
		}
	}
	return name, instructions
}

type Quote struct {
	revisions      pricingRevisions
	Selection      Selection    `json:"-"`
	Currency       string       `json:"currency"`
	PriceMode      string       `json:"price_mode"`
	Cart           cart.Quote   `json:"cart"`
	Shipping       []Option     `json:"shipping"`
	Payment        []Option     `json:"payment"`
	Totals         *cart.Totals `json:"totals"`
	Issue          string       `json:"issue"`
	MethodsChanged bool         `json:"methods_changed"`
}

type pricingRevisions struct {
	Fiscal int64
	MethodRevisions
}

type methodPricing struct {
	Selection
	shippingFee *int64
	paymentFee  *int64
	defaults    bool
	offlineOnly bool
	preview     *Simulation
}

func Countries(ctx context.Context) ([]string, error) {
	activeShipping := Methods.WhereIn("kind", shippingKinds).WhereEq("active", true).Select("id")
	return Destinations.WhereIn("method_id", activeShipping).WhereIn("country", AllowedCountries.Select("country")).Distinct().OrderBy("country").Pluck[string](ctx, "country")
}

func Preview(ctx context.Context, current cart.Cart, country string, shippingID, paymentID int64) (Quote, error) {
	return preview(ctx, current, country, methodPricing{Selection: Selection{ShippingID: shippingID, PaymentID: paymentID}})
}

func PreviewDraft(ctx context.Context, current cart.Cart, country string, selection Selection) (Quote, error) {
	return preview(ctx, current, country, methodPricing{Selection: selection, defaults: true})
}

func preview(ctx context.Context, current cart.Cart, country string, pricing methodPricing) (Quote, error) {
	plan, err := cart.PrepareCart(ctx, current.ID, nil)
	if err != nil {
		return Quote{}, err
	}
	return retryCommercialTransaction(ctx, db.TransactionValue, func(ctx context.Context) (Quote, error) {
		settings, err := fiscal.SettingsTable.SharedLock().Find[fiscal.Settings](ctx, 1)
		if err != nil {
			return Quote{}, err
		}
		return quoteCart(ctx, current, country, settings, pricing, plan)
	})
}

func quoteCart(ctx context.Context, current cart.Cart, country string, settings fiscal.Settings, pricing methodPricing, plan cart.PrintPlan) (Quote, error) {
	if country == "" {
		country = settings.Country
	}
	merchandise, err := current.QuotePrepared(ctx, country, plan)
	if err != nil {
		return Quote{}, err
	}
	quote := Quote{PriceMode: settings.PriceMode, Cart: merchandise, Shipping: []Option{}, Payment: []Option{}}
	err = priceMethods(ctx, &quote, settings, pricing)
	return quote, err
}

func priceMethods(ctx context.Context, quote *Quote, settings fiscal.Settings, pricing methodPricing) error {
	quote.Currency = settings.Currency
	country := quote.Cart.Country
	if len(quote.Cart.Lines) == 0 {
		quote.Issue = texts.Get(ctx, "Your cart is empty.")
		return nil
	}
	for _, line := range quote.Cart.Lines {
		if line.Issue != "" {
			quote.Issue = texts.Get(ctx, "Update unavailable items before continuing.")
			return nil
		}
	}
	allowed, err := AllowedCountries.WhereEq("country", country).Exists(ctx)
	if err != nil {
		return err
	}
	if !allowed {
		quote.Issue = texts.Get(ctx, "The store does not take orders for this country.")
		return nil
	}
	if quote.Cart.CouponError != "" {
		quote.Issue = quote.Cart.CouponError
		return nil
	}
	methods, err := eligibleMethods(ctx, country)
	if err != nil {
		return err
	}
	return priceSelection(ctx, quote, settings, pricing, methods)
}

func priceSelection(ctx context.Context, quote *Quote, settings fiscal.Settings, pricing methodPricing, methods []Method) error {
	country := quote.Cart.Country
	goods := quote.Cart.Totals.Gross
	var shipping, payment *Option
	for _, method := range methods {
		if !IsShipping(method.Kind) {
			continue
		}
		option, err := priceOption(ctx, settings, method, goods, country, pricing.ShippingID, pricing.shippingFee)
		if err != nil {
			return err
		}
		if option == nil {
			continue
		}
		quote.Shipping = append(quote.Shipping, *option)
		if option.ID == pricing.ShippingID {
			shipping = option
		}
	}
	quote.MethodsChanged = pricing.ShippingID != 0 && shipping == nil
	if len(quote.Shipping) == 0 {
		quote.Issue = texts.Get(ctx, "No shipping methods are available for this country.")
		return nil
	}
	if shipping == nil && pricing.defaults {
		shipping = &quote.Shipping[0]
	}
	if shipping == nil {
		return nil
	}
	quote.Selection.ShippingID = shipping.ID
	if math.MaxInt64-goods < shipping.Fee.Gross {
		quote.Issue = texts.Get(ctx, "The total exceeds the supported limit.")
		return nil
	}
	paymentBase := goods + shipping.Fee.Gross
	for _, method := range methods {
		if IsShipping(method.Kind) {
			continue
		}
		var gateway paymentgateways.Gateway
		if method.Kind == OnlineCheckout {
			if pricing.offlineOnly || method.ProviderID == nil {
				continue
			}
			if pricing.preview != nil {
				gateway = pricing.preview.gateways[*method.ProviderID]
			} else {
				gateway = OnlineGateway(ctx, *method.ProviderID)
			}
			if gateway == nil {
				continue
			}
		}
		option, err := priceOption(ctx, settings, method, paymentBase, country, pricing.PaymentID, pricing.paymentFee)
		if err != nil {
			return err
		}
		if option == nil || math.MaxInt64-paymentBase < option.Fee.Gross {
			continue
		}
		if !pricing.offlineOnly && paymentBase == 0 && option.Fee.Gross == 0 {
			if currencies, ok := gateway.(paymentgateways.CurrencySupport); ok && !currencies.SupportsCurrency(quote.Currency) {
				continue
			}
			// An offline method can still be revised. An online one must not start a zero-value payment.
			if gateway != nil {
				option = &Option{ID: method.ID, Kind: FreeOrder, Name: texts.Get(ctx, "Nothing to pay"), NameEN: "Nothing to pay", baseName: "Nothing to pay"}
			}
			quote.Payment = []Option{*option}
			payment = &quote.Payment[0]
			break
		}
		if gateway != nil {
			if !gateway.Allows(quote.Currency, paymentBase+option.Fee.Gross) {
				continue
			}
			option.ProviderID, option.ProviderScope = *method.ProviderID, gateway.Scope()
		}
		quote.Payment = append(quote.Payment, *option)
		if option.ID == pricing.PaymentID {
			payment = option
		}
	}
	quote.MethodsChanged = quote.MethodsChanged || (pricing.PaymentID != 0 && payment == nil)
	if len(quote.Payment) == 0 {
		quote.Issue = texts.Get(ctx, "No payment methods are available for this cart.")
		return nil
	}
	if payment == nil && pricing.preview != nil && pricing.PaymentID == 0 {
		payment = &quote.Payment[0]
	}
	if payment == nil && pricing.preview == nil && pricing.defaults && len(quote.Payment) == 1 {
		payment = &quote.Payment[0]
	}
	if payment == nil {
		return nil
	}
	quote.Selection.PaymentID = payment.ID
	if pricing.preview == nil {
		revisions, err := LoadMethodRevisions(ctx)
		if err != nil {
			return err
		}
		quote.revisions = pricingRevisions{Fiscal: settings.Revision, MethodRevisions: revisions}
	}
	quote.Totals = &cart.Totals{
		Net:   quote.Cart.Totals.Net + shipping.Fee.Net + payment.Fee.Net,
		Tax:   quote.Cart.Totals.Tax + shipping.Fee.Tax + payment.Fee.Tax,
		Gross: paymentBase + payment.Fee.Gross,
	}
	return nil
}

func priceOption(ctx context.Context, settings fiscal.Settings, method Method, base int64, country string, selected int64, override *int64) (*Option, error) {
	fee, eligible := method.Fee(base)
	if !eligible || !method.ValidBankDetails() {
		return nil, nil
	}
	if method.ID == selected && override != nil {
		if method.Kind == FreeShipping && *override != 0 {
			return nil, catalog.Invalid("details.shipping_fee", texts.Get(ctx, "Free shipping cannot have a fee."))
		}
		fee = *override
	}
	charge, err := fiscal.QuoteCharge(ctx, method.Class(settings), fee, country)
	if errors.Is(err, fiscal.ErrChargeClass) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	name, instructions := method.Name, method.Instructions
	local := method.Localized.V[shoplocale.Current(ctx)]
	if local.Name != "" {
		method.Name = local.Name
	}
	if local.Description != "" {
		method.Instructions = local.Description
	}
	return &Option{baseName: name, baseInstructions: instructions, ID: method.ID, Kind: method.Kind, EnteredCents: fee, TaxClassID: charge.ClassID, BasisPoints: charge.BasisPoints,
		RateName: charge.RateName, ZoneName: charge.ZoneName, Name: method.Name, NameEN: method.NameEN,
		Instructions: method.Instructions, InstructionsEN: method.InstructionsEN, DeliveryDays: method.DeliveryDays,
		Fee: cart.Totals(charge.Totals), InitialStatusID: method.InitialStatusID, Bank: method.BankDetails()}, nil
}

func eligibleMethods(ctx context.Context, country string) ([]Method, error) {
	forCountry := Destinations.WhereEq("country", country).Select("method_id")
	withCoverage := Destinations.Select("method_id")
	return Methods.WhereEq("active", true).WhereGroup(func(q *db.Query) *db.Query {
		return q.WhereIn("id", forCountry).OrWhereGroup(func(q *db.Query) *db.Query {
			return q.WhereIn("kind", []string{BankTransfer, CashOnDelivery, OnlineCheckout}).WhereNotIn("id", withCoverage)
		})
	}).OrderBy("sort_order").OrderBy("id").Get[Method](ctx)
}
