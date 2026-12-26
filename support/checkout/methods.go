package checkout

import (
	"context"
	"slices"

	"go.laravel.com/db"

	"app/support/catalog"
	"app/support/fiscal"
)

var Methods = db.Table("shop_checkout_methods")
var Destinations = db.Table("shop_checkout_destinations")

type MethodRevisions struct {
	Shipping int64 `json:"shipping_revision" db:"shipping_revision"`
	Payment  int64 `json:"payment_revision" db:"payment_revision"`
}

func LoadMethodRevisions(ctx context.Context) (MethodRevisions, error) {
	return db.Table("shop_checkout_method_revisions").Find[MethodRevisions](ctx, 1)
}

const (
	Courier        = "courier"
	Pickup         = "pickup"
	FreeShipping   = "free_shipping"
	BankTransfer   = "bank_transfer"
	CashOnDelivery = "cash_on_delivery"
	OnlineCheckout = "online_checkout"
	FreeOrder      = "free"
	Fixed          = "fixed"
	Percent        = "percent"
)

type Method struct {
	Localized db.JSON[map[string]struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}] `json:"-" db:"localized_text"`
	ID              int64    `json:"id"`
	Name            string   `json:"name"`
	NameEN          string   `json:"name_en"`
	Kind            string   `json:"kind"`
	Instructions    string   `json:"instructions"`
	InstructionsEN  string   `json:"instructions_en"`
	Active          bool     `json:"active"`
	SortOrder       int      `json:"sort_order"`
	DeliveryDays    *int     `json:"delivery_days"`
	FeeKind         string   `json:"fee_kind"`
	FeeValue        int64    `json:"fee_value"`
	ThresholdCents  int64    `json:"threshold_cents"`
	TaxClassID      *int64   `json:"tax_class_id"`
	InitialStatusID *int64   `json:"initial_status_id"`
	ProviderID      *string  `json:"provider_id"`
	BankBeneficiary string   `json:"bank_beneficiary"`
	BankIBAN        string   `json:"bank_iban"`
	BankBIC         string   `json:"bank_bic"`
	Countries       []string `json:"countries" db:"-"`
}

var shippingKinds = []string{Courier, Pickup, FreeShipping}

func IsShipping(kind string) bool { return slices.Contains(shippingKinds, kind) }
func IsPayment(kind string) bool  { return kind == BankTransfer || kind == CashOnDelivery }

func requiresShippingAddress(kind string) bool { return kind == Courier || kind == FreeShipping }

func IsCheckoutPayment(kind string) bool { return IsPayment(kind) || kind == OnlineCheckout }

func (m Method) BankDetails() *BankDetails {
	if m.Kind != BankTransfer {
		return nil
	}
	return &BankDetails{Beneficiary: m.BankBeneficiary, IBAN: m.BankIBAN, BIC: m.BankBIC}
}

func (m Method) ValidBankDetails() bool {
	return m.Kind != BankTransfer || m.BankDetails().valid()
}

func (m Method) Class(settings fiscal.Settings) *int64 {
	if m.Kind == FreeShipping {
		return nil
	}
	if m.TaxClassID != nil {
		return m.TaxClassID
	}
	if IsShipping(m.Kind) {
		return settings.ShippingClassID
	}
	return settings.PaymentClassID
}

func (m Method) Fee(base int64) (int64, bool) {
	if m.Kind == FreeShipping || (IsShipping(m.Kind) && m.ThresholdCents > 0 && base >= m.ThresholdCents) {
		return 0, true
	}
	if IsCheckoutPayment(m.Kind) && base < m.ThresholdCents {
		return 0, false
	}
	if m.FeeKind == Percent {
		// Distinguish an ineligible fee from a price that exceeds the catalog bounds.
		fee := base/10000*m.FeeValue + (base%10000*m.FeeValue+5000)/10000
		return fee, fee <= catalog.MaxPrice
	}
	return m.FeeValue, true
}

type destination struct {
	MethodID int64 `db:"method_id"`
	Country  string
}

func All(ctx context.Context) ([]Method, error) {
	methods, err := Methods.OrderBy("sort_order").OrderBy("id").Get[Method](ctx)
	if err != nil {
		return nil, err
	}
	countries, err := Destinations.OrderBy("country").Get[destination](ctx)
	if err != nil {
		return nil, err
	}
	byMethod := make(map[int64][]string)
	for _, country := range countries {
		byMethod[country.MethodID] = append(byMethod[country.MethodID], country.Country)
	}
	for i := range methods {
		methods[i].Countries = byMethod[methods[i].ID]
	}
	return methods, nil
}
