package checkout

import (
	"app/support/shoplocale"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/cart"
	"app/support/catalog"
	"app/support/coupons"
	"app/support/customerfields"
	"app/support/fiscal"
)

var AdminDrafts = db.Table("shop_order_drafts")
var CommercialHistory = db.Table("shop_order_commercial_history")

type DraftLine struct {
	Configured      bool             `json:"configured,omitempty"`
	Prints          []cart.PrintLine `json:"prints,omitempty"`
	ConfigurationID string           `json:"configuration_id,omitempty"`
	cart.ItemKey
	Quantity int    `json:"quantity"`
	Price    string `json:"price"`
	Name     string `json:"name"`
	Code     string `json:"code"`
}

type DraftDetails struct {
	CustomerID  *int64      `json:"customer_id"`
	Customer    Details     `json:"customer"`
	Lines       []DraftLine `json:"lines"`
	ShippingID  int64       `json:"shipping_id"`
	PaymentID   int64       `json:"payment_id"`
	ShippingFee string      `json:"shipping_fee"`
	PaymentFee  string      `json:"payment_fee"`
	CouponCode  string      `json:"coupon_code"`
	PriceMode   string      `json:"price_mode"`
	Locale      string      `json:"locale,omitempty"`
}

type AdminDraft struct {
	OrderID          *int64                `json:"order_id"`
	PublishedOrderID *int64                `json:"published_order_id"`
	Details          db.JSON[DraftDetails] `json:"details"`
	ID               int64                 `json:"id"`
	Revision         int64                 `json:"revision"`
	BaseRevision     int64                 `json:"base_revision"`
	UpdatedAt        time.Time             `json:"updated_at"`
}

func (order Order) Revisable() bool {
	return order.Status == "placed" && order.PaymentStatus == "pending" && order.Unshipped() && IsPayment(order.Snapshot.V.Payment.Kind)
}

func OpenAdminDraft(ctx context.Context, adminID, orderID int64) (int64, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (int64, error) {
		settings, err := fiscal.SettingsTable.SharedLock().Find[fiscal.Settings](ctx, 1)
		if err != nil {
			return 0, err
		}
		details := DraftDetails{PriceMode: settings.PriceMode, Locale: adminaccess.Locale(ctx), Lines: []DraftLine{},
			Customer: Details{Kind: models.PrivateCustomer, BillingSame: true}}
		values := db.Values{"admin_id": adminID, "updated_at": date.Now(ctx)}
		if orderID > 0 {
			order, err := Orders.LockForUpdate().Find[Order](ctx, orderID)
			if err != nil {
				return 0, err
			}
			if !order.Revisable() {
				return 0, catalog.Invalid("review", lang.Get(ctx, "You can only edit unpaid, unfulfilled orders with an offline payment method."))
			}
			if err := order.checkEditable(ctx); err != nil {
				return 0, err
			}
			details, err = detailsFromOrder(ctx, order, settings.PriceMode)
			if err != nil {
				return 0, err
			}
			values["order_id"], values["base_revision"] = orderID, order.CommercialRevision
		}
		values["details"] = db.NewJSON(details)
		return AdminDrafts.InsertGetID(ctx, values)
	})
}

func SaveAdminDraft(ctx context.Context, id, revision, adminID int64, details DraftDetails) error {
	return saveDraft(ctx, id, revision, adminID, details, nil)
}

func saveDraft(ctx context.Context, id, revision, adminID int64, details DraftDetails, appendGroup func(context.Context, *DraftDetails) error) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		draft, err := AdminDrafts.LockForUpdate().Find[AdminDraft](ctx, id)
		if err != nil {
			return err
		}
		if draft.Revision != revision || draft.PublishedOrderID != nil {
			return invalidDraft(ctx)
		}
		if code := details.Locale; code != "" && code != shoplocale.Base(code) && code != draft.Details.V.Locale {
			languages, err := shoplocale.Load(ctx)
			if err != nil {
				return err
			}
			if !languages.Enabled(code) {
				return catalog.Invalid("details.locale", lang.Get(ctx, "Choose Italian or English for customer emails."))
			}
		}
		details.PriceMode = draft.Details.V.PriceMode
		if details.Locale == "" {
			details.Locale = draft.Details.V.Locale
		}
		if draft.OrderID != nil {
			details.CustomerID = draft.Details.V.CustomerID
			details.CouponCode = draft.Details.V.CouponCode
		} else if details.CustomerID != nil {
			if err := adminaccess.Require(ctx, adminaccess.CustomersRead); err != nil {
				return err
			}
			exists, err := db.Table("customers").WhereEq("id", *details.CustomerID).WhereEq("active", true).Exists(ctx)
			if err != nil {
				return err
			}
			if !exists {
				return catalog.Invalid("details.customer_id", lang.Get(ctx, "Select an active customer."))
			}
		}
		if err := preserveDraftConfigurations(ctx, draft, &details); err != nil {
			return err
		}
		if appendGroup != nil {
			if err := appendGroup(ctx, &details); err != nil {
				return err
			}
		}
		if err := details.check(ctx); err != nil {
			return err
		}
		_, err = AdminDrafts.WhereEq("id", id).Update(ctx, db.Values{"details": db.NewJSON(details), "revision": revision + 1,
			"admin_id": adminID, "updated_at": date.Now(ctx)})
		return err
	})
}

func LoadCustomerDetails(ctx context.Context, id int64) (Details, error) {
	customer, err := db.Table("customers").WhereEq("active", true).Find[models.Customer](ctx, id)
	if err != nil {
		return Details{}, err
	}
	policy, err := customerfields.Load(ctx)
	if err != nil {
		return Details{}, err
	}
	details, err := profileDetails(ctx, customer, policy)
	if err != nil {
		return Details{}, err
	}
	address, err := models.CustomerAddresses(id).OrderByDesc("is_default").OrderBy("id").
		SelectRaw("to_jsonb(customer_addresses)").First[db.JSON[map[string]any]](ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Details{}, err
	}
	details.Shipping = policy.Visible(customerfields.Shipping, details.Kind, address.V)
	return details, nil
}

func detailsFromOrder(ctx context.Context, order Order, priceMode string) (DraftDetails, error) {
	snapshot := order.Snapshot.V
	customer := Details{Kind: models.PrivateCustomer, InvoiceRequested: snapshot.InvoiceRequested,
		Shipping: snapshot.Address, Billing: snapshot.Billing, Contact: map[string]string{"email": snapshot.Email}}
	if snapshot.Details != nil {
		customer = *snapshot.Details
	} else {
		first, last, _ := strings.Cut(snapshot.Name, " ")
		customer.Contact["first_name"], customer.Contact["last_name"] = first, last
		if snapshot.Billing["billing_company"] != "" || snapshot.Billing["vat_id"] != "" {
			customer.Kind = models.BusinessCustomer
		}
		if order.CustomerID != nil {
			kind, err := db.Table("customers").WhereEq("id", *order.CustomerID).Value[models.CustomerType](ctx, "customer_type")
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return DraftDetails{}, err
			}
			if kind != "" {
				customer.Kind = kind
			}
		}
	}
	shipping, payment := snapshot.Shipping, snapshot.Payment
	details := DraftDetails{CustomerID: order.CustomerID, Customer: customer, PriceMode: priceMode, Locale: snapshot.Locale, ShippingID: shipping.ID, PaymentID: payment.ID,
		ShippingFee: priceText(convertPrice(shipping.EnteredCents, shipping.BasisPoints, snapshot.PriceMode, priceMode)),
		PaymentFee:  priceText(convertPrice(payment.EnteredCents, payment.BasisPoints, snapshot.PriceMode, priceMode))}
	if snapshot.Coupon != nil {
		details.CouponCode = snapshot.Coupon.Code
	}
	for _, line := range snapshot.Lines {
		price := convertPrice(line.UnitCents, line.BasisPoints, snapshot.PriceMode, priceMode)
		details.Lines = append(details.Lines, DraftLine{ItemKey: line.Key(), ConfigurationID: line.ConfigurationID, Prints: line.Prints, Quantity: line.Quantity, Name: line.Name, Code: line.Code, Price: priceText(price)})
	}
	return details, nil
}

func (d *DraftDetails) check(ctx context.Context) error {
	var invalid validation.Errors
	if d.Locale != "" && !shoplocale.Known(d.Locale) {
		invalid.Add("details.locale", lang.Get(ctx, "Choose Italian or English for customer emails."))
	}
	if d.Lines == nil {
		d.Lines = []DraftLine{}
	}
	if len(d.Lines) > cart.ItemLimit {
		return catalog.Invalid("details.lines", lang.Get(ctx, "The order contains too many items."))
	}
	seen := map[cart.ConfiguredKey]bool{}
	for i := range d.Lines {
		line := &d.Lines[i]
		key := cart.ConfiguredKey{ItemKey: line.ItemKey, ConfigurationID: line.ConfigurationID}
		if line.ProductID <= 0 || line.VariantID < 0 || line.Quantity < 1 || line.Quantity > catalog.MaxQuantity || seen[key] {
			invalid.Add("details.lines", lang.Get(ctx, "Check quantities, items and duplicate variants."))
		}
		seen[key] = true
		catalog.CheckText(ctx, &invalid, "details.lines", line.Name, 200, false, false)
		catalog.CheckText(ctx, &invalid, "details.lines", line.Code, 100, false, false)
		checkPrice(ctx, &invalid, fmt.Sprintf("details.lines.%d.price", i), &line.Price)
	}
	checkPrice(ctx, &invalid, "details.shipping_fee", &d.ShippingFee)
	checkPrice(ctx, &invalid, "details.payment_fee", &d.PaymentFee)
	if d.CouponCode != "" {
		code, valid := coupons.Normalize(d.CouponCode)
		if !valid {
			invalid.Add("details.coupon_code", lang.Get(ctx, "Enter a valid coupon code."))
		}
		d.CouponCode = code
	}
	for _, fields := range []struct {
		scope customerfields.Scope
		name  string
		data  map[string]string
	}{{customerfields.Account, "contact", d.Customer.Contact}, {customerfields.Shipping, "shipping", d.Customer.Shipping},
		{customerfields.Billing, "billing", d.Customer.Billing}} {
		allowed := map[string]bool{}
		for _, field := range customerfields.Fields(fields.scope) {
			allowed[field.Name] = true
			catalog.CheckText(ctx, &invalid, "details.customer."+fields.name+"."+field.Name, fields.data[field.Name], field.MaxLength, false, field.Name == "delivery_notes")
		}
		for key := range fields.data {
			if !allowed[key] {
				delete(fields.data, key)
			}
		}
	}
	if len(invalid) > 0 {
		return &web.InputError{Fields: invalid}
	}
	return nil
}

func checkPrice(ctx context.Context, invalid *validation.Errors, field string, price *string) {
	*price = strings.TrimSpace(*price)
	if *price != "" {
		if _, ok := catalog.PriceCents(*price); !ok {
			invalid.Add(field, lang.Get(ctx, "Enter a valid amount."))
		}
	}
}

func convertPrice(cents, basisPoints int64, from, to string) int64 {
	if from == to {
		return cents
	}
	totals := (fiscal.Tariff{PriceMode: from, BasisPoints: basisPoints}).Line(cents, 1)
	if to == fiscal.Inclusive {
		return totals.Gross
	}
	return totals.Net
}

func priceText(cents int64) string { return fmt.Sprintf("%d,%02d", cents/100, cents%100) }

func invalidDraft(ctx context.Context) error {
	return catalog.Invalid("review", lang.Get(ctx, "The draft changed or was already confirmed. Reopen it to continue."))
}
