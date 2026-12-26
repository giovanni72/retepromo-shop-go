package operations

import (
	"context"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/lang"

	"app/models"

	"app/support/cart"
	"app/support/catalog"
	"app/support/checkout"
	"app/support/coupons"
	"app/support/customerfields"
	"app/support/customergroups"
	"app/support/customerregistration"
	"app/support/storecontent"
)

var customerKinds = []models.CustomerType{models.PrivateCustomer, models.BusinessCustomer}

type PreviewLine struct {
	ProductID int64 `json:"product_id"`
	VariantID int64 `json:"variant_id"`
	Quantity  int   `json:"quantity"`
}

type PreviewInput struct {
	Items      []PreviewLine       `json:"items"`
	Country    string              `json:"country"`
	Account    string              `json:"account"`
	Kind       models.CustomerType `json:"kind"`
	GroupID    int64               `json:"group_id"`
	Coupon     string              `json:"coupon"`
	ShippingID int64               `json:"shipping_id"`
	PaymentID  int64               `json:"payment_id"`
}

type PreviewMethod struct {
	ID        int64        `json:"id"`
	Name      string       `json:"name"`
	Kind      string       `json:"kind"`
	Threshold int64        `json:"threshold,string"`
	Fee       *cart.Totals `json:"fee"`
	Selected  bool         `json:"selected"`
	Reason    string       `json:"reason,omitempty"`
}

type PriceLine struct {
	Code     string `json:"code"`
	Quantity int    `json:"quantity"`
	Rate     int64  `json:"rate"`
	Price    int64  `json:"price,string"`
	Promo    int64  `json:"promo,string"`
	Issue    string `json:"issue"`
}

type Preview struct {
	Issue    string          `json:"issue"`
	Reason   string          `json:"reason"`
	Closed   bool            `json:"closed"`
	Currency string          `json:"currency"`
	Mode     string          `json:"mode"`
	Required []string        `json:"required"`
	Lines    []PriceLine     `json:"lines"`
	Methods  []PreviewMethod `json:"methods"`
	Group    int64           `json:"group,string"`
	Discount int64           `json:"discount,string"`
	Goods    cart.Totals     `json:"goods"`
	Total    *cart.Totals    `json:"total"`
}

func requiredFields(ctx context.Context, kind models.CustomerType) ([]string, error) {
	policy, err := customerfields.Load(ctx)
	if err != nil {
		return nil, err
	}
	choices := policy.Choices(customerfields.All)[kind]
	var labels []string
	for _, scope := range []customerfields.Scope{customerfields.Account, customerfields.Shipping, customerfields.Billing} {
		if scope == customerfields.Billing && kind != models.BusinessCustomer {
			continue
		}
		for _, f := range customerfields.Fields(scope) {
			if choices[f.Name] == customerfields.Required {
				labels = append(labels, f.Name)
			}
		}
	}
	return labels, nil
}

func (in PreviewInput) validate(ctx context.Context) error {
	invalid := func() error { return catalog.Invalid("items", lang.Get(ctx, "Operation not valid.")) }
	if len(in.Items) < 1 || len(in.Items) > 10 || len(in.Country) != 2 || len(in.Coupon) > 100 || in.ShippingID < 0 || in.PaymentID < 0 ||
		!slices.Contains(customerKinds, in.Kind) || !slices.Contains([]string{"guest", "registered", "new"}, in.Account) ||
		in.GroupID < 0 || in.GroupID != 0 && in.Account != "registered" {
		return invalid()
	}
	seen := map[cart.ItemKey]bool{}
	for _, line := range in.Items {
		key := cart.ItemKey{ProductID: line.ProductID, VariantID: line.VariantID}
		if line.ProductID <= 0 || line.VariantID < 0 || line.Quantity < 1 || line.Quantity > catalog.MaxQuantity || seen[key] {
			return invalid()
		}
		seen[key] = true
	}
	if in.GroupID > 0 {
		exists, err := customergroups.Groups.WhereEq("id", in.GroupID).Exists(ctx)
		if err != nil {
			return err
		}
		if !exists {
			return invalid()
		}
	}
	return nil
}

func PreviewPurchase(ctx context.Context, in PreviewInput) (Preview, error) {
	ctx = db.Writer(ctx)
	var p Preview
	if err := in.validate(ctx); err != nil {
		return p, err
	}
	sim, err := checkout.NewSimulation(ctx)
	if err != nil {
		return p, err
	}
	p.Currency, p.Mode = sim.Settings.Currency, sim.Settings.PriceMode
	identity, err := storecontent.LoadIdentity(ctx)
	if err != nil {
		return p, err
	}
	p.Closed = identity.MaintenanceEnabled != nil && *identity.MaintenanceEnabled
	if !slices.Contains(sim.Coverage.Countries, in.Country) {
		p.Reason = "country"
		return p, nil
	}
	p.Required, err = requiredFields(ctx, in.Kind)
	if err != nil {
		return p, err
	}
	if in.Account == "guest" {
		settings, err := checkout.LoadSettings(ctx)
		if err != nil {
			return p, err
		}
		if !settings.GuestEnabled {
			p.Reason = "guest"
			return p, nil
		}
	}
	if in.Account == "new" {
		reg, err := customerregistration.LoadSettings(ctx)
		if err != nil {
			return p, err
		}
		if reg.Mode == customerregistration.Confirmation && customerregistration.CheckConfirmationMail(ctx) != nil {
			p.Reason = "confirmation"
			return p, nil
		}
	}
	var items []cart.Item
	for i, line := range in.Items {
		items = append(items, cart.Item{ID: int64(i + 1), ProductID: line.ProductID, VariantID: line.VariantID, Quantity: line.Quantity})
	}
	terms := cart.QuoteTerms{PreviewGroupID: in.GroupID}
	if strings.TrimSpace(in.Coupon) != "" {
		code, _ := coupons.Normalize(in.Coupon)
		terms.CouponCode = &code
	}
	goods, err := cart.QuoteItems(ctx, items, in.Country, terms)
	if err != nil {
		return p, err
	}
	for _, l := range goods.Lines {
		p.Lines = append(p.Lines, PriceLine{Code: l.Code, Quantity: l.Quantity, Price: l.UnitCents, Promo: l.CatalogueUnitCents - l.OriginalUnitCents, Rate: l.BasisPoints, Issue: l.Issue})
		if l.Issue != "" {
			p.Reason = "item"
		}
	}
	if p.Reason != "" {
		return p, nil
	}
	p.Goods, p.Group = goods.Totals, goods.GroupDiscount-goods.GroupMarkup
	if goods.Coupon != nil {
		p.Discount = goods.Coupon.Discount
	}
	if goods.CouponError != "" {
		p.Reason, p.Issue = "coupon", goods.CouponError
		return p, nil
	}
	q, err := sim.Price(ctx, goods, checkout.Selection{ShippingID: in.ShippingID, PaymentID: in.PaymentID})
	if err != nil {
		return p, err
	}
	// An automatic delivery choice should not reject a cart that works with another carrier.
	if in.ShippingID == 0 && q.Totals == nil && len(q.Shipping) > 1 {
		for _, ship := range q.Shipping[1:] {
			alternate, err := sim.Price(ctx, goods, checkout.Selection{ShippingID: ship.ID, PaymentID: in.PaymentID})
			if err != nil {
				return p, err
			}
			if alternate.Totals != nil {
				q = alternate
				break
			}
		}
	}
	p.Total, p.Issue = q.Totals, q.Issue
	if p.Total == nil {
		p.Reason = "payment"
		if q.Selection.ShippingID == 0 || in.ShippingID != 0 && q.Selection.ShippingID != in.ShippingID {
			p.Reason = "shipping"
		}
	}
	p.Methods = previewMethods(sim, q)
	return p, nil
}

func previewMethods(sim checkout.Simulation, q checkout.Quote) []PreviewMethod {
	options := map[int64]checkout.Option{}
	base := q.Cart.Totals.Gross
	for _, o := range q.Shipping {
		options[o.ID] = o
		if o.ID == q.Selection.ShippingID {
			base += o.Fee.Gross
		}
	}
	for _, o := range q.Payment {
		options[o.ID] = o
	}
	var methods []PreviewMethod
	for _, m := range sim.MethodsFor(q.Cart.Country) {
		method := PreviewMethod{ID: m.ID, Kind: m.Kind, Name: m.Name, Threshold: m.ThresholdCents}
		if o, ok := options[m.ID]; ok {
			method.Name, method.Kind, method.Fee = o.Name, o.Kind, &o.Fee
			method.Selected = m.ID == q.Selection.ShippingID || m.ID == q.Selection.PaymentID
		} else {
			switch {
			case !m.ValidBankDetails():
				method.Reason = "bank"
			case checkout.IsCheckoutPayment(m.Kind) && q.Selection.ShippingID == 0:
				method.Reason = "shipping"
			case checkout.IsCheckoutPayment(m.Kind) && base < m.ThresholdCents:
				method.Reason = "minimum"
			case q.Totals != nil && q.Totals.Gross == 0:
				method.Reason = "zero"
			case m.Kind == checkout.OnlineCheckout:
				method.Reason = "gateway"
			default:
				method.Reason = "fee"
			}
		}
		methods = append(methods, method)
	}
	return methods
}
