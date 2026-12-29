package checkout

import (
	texts "app/resources/translations"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/mails"
	"app/models"
	"app/support/adminaccess"
	"app/support/cart"
	"app/support/catalog"
	"app/support/coupons"
	"app/support/customerfields"
	"app/support/fiscal"
	"app/support/operationlog"
	"app/support/shoplocale"
)

var Orders = db.Table("shop_orders")

type Selection struct {
	AddressID  int64 `json:"address"`
	ShippingID int64 `json:"shipping"`
	PaymentID  int64 `json:"payment"`
}

type Address struct {
	ID      int64                   `json:"id"`
	Label   string                  `json:"label"`
	Country string                  `json:"country"`
	Street  string                  `json:"street"`
	City    string                  `json:"city"`
	Default bool                    `json:"is_default" db:"is_default"`
	Data    db.JSON[map[string]any] `json:"-"`
}

func Addresses(ctx context.Context, customerID int64) ([]Address, error) {
	return models.CustomerAddresses(customerID).
		Select("id", "label", "is_default").SelectRaw("shipping_country AS country, shipping_street AS street, shipping_city AS city").
		SelectRaw("to_jsonb(customer_addresses) AS data").
		OrderByDesc("is_default").OrderBy("id").Get[Address](ctx)
}

type Snapshot struct {
	revisions        pricingRevisions
	ConfirmedLocale  string            `json:"confirmed_locale,omitempty"`
	Locale           string            `json:"locale,omitempty"`
	Details          *Details          `json:"checkout_details,omitempty"`
	GroupName        string            `json:"group_name,omitempty"`
	GroupMarkup      int64             `json:"group_markup,string,omitempty"`
	GroupDiscount    int64             `json:"group_discount,string"`
	Coupon           *coupons.Applied  `json:"coupon,omitempty"`
	Name             string            `json:"name"`
	Email            string            `json:"email"`
	Country          string            `json:"country"`
	Address          map[string]string `json:"address"`
	Billing          map[string]string `json:"billing,omitempty"`
	InvoiceRequested bool              `json:"invoice_requested"`
	Currency         string            `json:"currency"`
	PriceMode        string            `json:"price_mode"`
	Lines            []cart.Line       `json:"lines"`
	Shipping         Option            `json:"shipping"`
	Payment          Option            `json:"payment"`
	Totals           cart.Totals       `json:"totals"`
}

func (s Snapshot) CustomerLocale(defaultLocale string) string {
	if s.Locale != "" {
		return s.Locale
	}
	return defaultLocale
}

type Order struct {
	DisplayStatusID    int64             `json:"-"`
	StatusRevision     int64             `json:"status_revision"`
	CommercialRevision int64             `json:"commercial_revision"`
	CustomerID         *int64            `json:"-" db:"customer_id"`
	ID                 int64             `json:"id"`
	Reference          string            `json:"reference"`
	Status             string            `json:"status"`
	TrackingCode       string            `json:"tracking_code"`
	TrackingCarrier    string            `json:"tracking_carrier"`
	TrackingURL        string            `json:"tracking_url"`
	TrackingRevision   int64             `json:"tracking_revision"`
	PaymentStatus      string            `json:"payment_status"`
	FulfillmentStatus  string            `json:"fulfillment_status"`
	GrossCents         int64             `json:"gross_cents,string"`
	Snapshot           db.JSON[Snapshot] `json:"snapshot"`
	DeliveredAt        *time.Time        `json:"delivered_at,omitempty"`
	PaidAt             *time.Time        `json:"paid_at,omitempty"`
	CreatedAt          time.Time         `json:"created_at"`
}

func SnapshotFor(ctx context.Context, customer models.Customer, selection Selection, quote Quote) (Snapshot, error) {
	if quote.Totals == nil {
		return Snapshot{}, catalog.Invalid("review", texts.Get(ctx, "Select available shipping and payment methods and update the total."))
	}
	policy, err := customerfields.Load(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	if selection.AddressID < 1 {
		return Snapshot{}, catalog.Invalid("address", texts.Get(ctx, "Select an address from your account."))
	}
	address, err := models.CustomerAddresses(customer.ID).WhereEq("id", selection.AddressID).
		SelectRaw("to_jsonb(customer_addresses)").First[db.JSON[map[string]any]](ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return Snapshot{}, catalog.Invalid("address", texts.Get(ctx, "Select an address from your account."))
	}
	if err != nil {
		return Snapshot{}, err
	}
	addressFields := policy.Visible(customerfields.Shipping, customer.CustomerType, address.V)
	billing, err := db.Table("customer_billing").WhereEq("customer_id", customer.ID).
		SelectRaw("to_jsonb(customer_billing)").First[db.JSON[map[string]any]](ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Snapshot{}, err
	}
	invoice, _ := billing.V["invoice_requested"].(bool)
	invoice = invoice || customer.CustomerType == models.BusinessCustomer
	var billingFields map[string]string
	if invoice {
		billingFields = policy.Visible(customerfields.Billing, customer.CustomerType, billing.V)
		if _, invalid := policy.Values(customerfields.Billing, customer.CustomerType, billingFields); billing.V == nil || len(invalid) > 0 {
			return Snapshot{}, catalog.Invalid("billing", texts.Get(ctx, "Complete the billing details in your account."))
		}
	}
	snapshot, err := snapshotFromDetails(ctx, customer.MailAddress().Name, customer.Email, addressFields, billingFields, invoice, selection, quote)
	contact := map[string]string{"email": customer.Email, "first_name": customer.FirstName, "last_name": customer.LastName}
	if customer.Phone != nil {
		contact["account_phone"] = *customer.Phone
	}
	snapshot.Details = &Details{Kind: customer.CustomerType, Contact: contact, Shipping: addressFields, Billing: billingFields, InvoiceRequested: invoice}
	return snapshot, err
}

func snapshotFromDetails(ctx context.Context, name, email string, addressFields, billingFields map[string]string, invoice bool, selection Selection, quote Quote) (Snapshot, error) {
	if quote.Totals == nil {
		return Snapshot{}, catalog.Invalid("review", texts.Get(ctx, "Select available shipping and payment methods and update the total."))
	}
	if addressFields["shipping_country"] != quote.Cart.Country {
		return Snapshot{}, catalog.Invalid("address", texts.Get(ctx, "The destination changed. Update the total."))
	}
	shipping, payment := Option{}, Option{}
	for _, option := range quote.Shipping {
		if option.ID == selection.ShippingID {
			shipping = option
			break
		}
	}
	for _, option := range quote.Payment {
		if option.ID == selection.PaymentID {
			payment = option
			break
		}
	}
	if requiresShippingAddress(shipping.Kind) && (addressFields["shipping_street"] == "" || addressFields["shipping_city"] == "" || addressFields["shipping_postal"] == "") {
		return Snapshot{}, catalog.Invalid("address", texts.Get(ctx, "Enter a street, city and postal code in the shipping address."))
	}
	return Snapshot{revisions: quote.revisions, Name: name, Email: email, Country: quote.Cart.Country,
		Address: addressFields, Billing: billingFields, InvoiceRequested: invoice, Currency: quote.Currency, PriceMode: quote.PriceMode,
		Lines: quote.Cart.Lines, Coupon: quote.Cart.Coupon, GroupName: quote.Cart.GroupName, GroupDiscount: quote.Cart.GroupDiscount, GroupMarkup: quote.Cart.GroupMarkup, Shipping: shipping, Payment: payment, Totals: *quote.Totals}, nil
}

func (s Snapshot) Digest() (string, error) {
	// Translated display fields are independent of the reviewed amounts.
	s.Lines = slices.Clone(s.Lines)
	for i := range s.Lines {
		if s.Lines[i].BaseName != "" {
			s.Lines[i].Name = s.Lines[i].BaseName
		}
		s.Lines[i].NameEN = ""
		prints := slices.Clone(s.Lines[i].Prints)
		for j := range prints {
			v := &prints[j]
			if v.BaseTechnique != "" {
				v.Technique, v.Position = v.BaseTechnique, v.BasePosition
			}
		}
		s.Lines[i].Prints = prints
		values := slices.Clone(s.Lines[i].VariantValues)
		for j := range values {
			if values[j].BaseName != "" {
				values[j].Name, values[j].Axis = values[j].BaseName, values[j].BaseAxis
			}
			values[j].NameEN, values[j].AxisEN = "", ""
		}
		s.Lines[i].VariantValues = values
	}
	for _, o := range []*Option{&s.Shipping, &s.Payment} {
		if o.baseName != "" {
			o.Name, o.Instructions = o.baseName, o.baseInstructions
		}
	}
	s.Shipping.NameEN, s.Shipping.InstructionsEN = "", ""
	s.Payment.NameEN, s.Payment.InstructionsEN = "", ""
	body, err := json.Marshal(struct {
		Snapshot  Snapshot
		Revisions pricingRevisions
	}{Snapshot: s, Revisions: s.revisions})
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(body)
	return hex.EncodeToString(digest[:]), nil
}

type Review struct {
	TermsDigest string
	AcceptTerms bool `json:"-"`
	CartID      int64
	Revision    int64
	CustomerID  int64
	Draft       bool
	Selection   Selection
	Digest      string
	ExpiresAt   time.Time
}

// Place validates the reviewed snapshot and commits the order and stock as one operation.
func Place(ctx context.Context, review Review, guestToken string) (string, error) {
	plan, err := cart.PrepareCart(ctx, review.CartID, nil)
	if err != nil {
		return "", err
	}
	guestOrder := review.CustomerID == 0
	replay := Orders.WhereEq("cart_id", review.CartID).WhereEq("cart_revision", review.Revision)
	if guestOrder {
		if guestToken == "" {
			return "", staleReview(ctx)
		}
		replay = replay.WhereEq("guest_token", guestToken).WhereNull("customer_id")
	} else {
		replay = replay.WhereEq("customer_id", review.CustomerID)
	}
	verify := func(writer context.Context, reference string) (bool, error) {
		return replay.WhereEq("reference", reference).Exists(writer)
	}
	return confirmedOrder(ctx, verify, func(ctx context.Context) (string, error) {
		operationlog.Observe(ctx, "checkout.place", review.CartID)
		settings, err := fiscal.SettingsTable.SharedLock().Find[fiscal.Settings](ctx, 1)
		if err != nil {
			return "", err
		}
		owner := cart.Owner{CustomerID: review.CustomerID, GuestToken: guestToken}
		current, err := owner.Lock(ctx, review.CartID)
		if err != nil && !(guestOrder && errors.Is(err, sql.ErrNoRows)) {
			return "", err
		}
		reference, err := replay.Value[string](ctx, "reference")
		if err == nil {
			return reference, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
		if current.ID == 0 || current.Revision != review.Revision || !date.Now(ctx).Before(review.ExpiresAt) {
			return "", staleReview(ctx)
		}
		if !guestOrder && guestToken != "" {
			source, err := (cart.Owner{GuestToken: guestToken}).Find(ctx, true)
			if err != nil {
				return "", err
			}
			if source.ID != 0 {
				pending, err := cart.Items.WhereEq("cart_id", source.ID).Exists(ctx)
				if err != nil {
					return "", err
				}
				if pending {
					return "", catalog.Invalid("cart", texts.Get(ctx, "Finish merging the carts before continuing."))
				}
			}
		}
		var customer models.Customer
		if guestOrder {
			settings, err := LoadSettings(ctx)
			if err != nil {
				return "", err
			}
			if !settings.GuestEnabled {
				return "", catalog.Invalid("review", texts.Get(ctx, "Guest checkout is disabled."))
			}
		} else {
			customer, err = db.Table("customers").WhereEq("active", true).SharedLock().Find[models.Customer](ctx, review.CustomerID)
			if err != nil {
				return "", err
			}
			if !customer.CanUseAccount() {
				return "", staleReview(ctx)
			}
		}
		var details *Details
		var addressCountry string
		if guestOrder || review.Draft {
			draft, err := LoadDraft(ctx, current.ID)
			if err != nil {
				return "", err
			}
			if draft == nil {
				return "", staleReview(ctx)
			}
			stored := draft.Details.V
			if !guestOrder {
				stored.Kind = customer.CustomerType
			}
			validated, err := stored.Validated(ctx)
			if err != nil {
				return "", err
			}
			details = &validated
			addressCountry = details.Shipping["shipping_country"]
		} else {
			addressCountry, err = models.CustomerAddresses(customer.ID).
				WhereEq("id", review.Selection.AddressID).SharedLock().Value[string](ctx, "shipping_country")
			if errors.Is(err, sql.ErrNoRows) {
				return "", staleReview(ctx)
			}
			if err != nil {
				return "", err
			}
		}
		productIDs, err := cart.Items.WhereEq("cart_id", current.ID).Distinct().Pluck[int64](ctx, "product_id")
		if err != nil {
			return "", err
		}
		slices.Sort(productIDs)
		for _, id := range productIDs {
			if _, err := catalog.ProductForUpdate(ctx, id); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return "", staleReview(ctx)
				}
				return "", err
			}
		}
		if current.CouponID != nil || current.CouponCode != nil {
			coupon := coupons.Coupons
			if current.CouponID != nil {
				coupon = coupon.WhereEq("id", *current.CouponID)
			} else {
				coupon = coupon.WhereEq("code", *current.CouponCode)
			}
			_, err := coupon.LockForUpdate().Value[int64](ctx, "id")
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return "", err
			}
		}
		quote, err := quoteCart(ctx, current, addressCountry, settings, methodPricing{Selection: Selection{ShippingID: review.Selection.ShippingID, PaymentID: review.Selection.PaymentID}}, plan)
		if err != nil {
			return "", err
		}
		if quote.Issue != "" {
			return "", staleReview(ctx)
		}
		var snapshot Snapshot
		if details != nil {
			snapshot, err = SnapshotFromDraft(ctx, *details, review.Selection, quote)
		} else {
			snapshot, err = SnapshotFor(ctx, customer, review.Selection, quote)
		}
		if err != nil {
			return "", err
		}
		digest, err := snapshot.Digest()
		if err != nil {
			return "", err
		}
		if digest != review.Digest {
			return "", staleReview(ctx)
		}
		terms, err := verifyTerms(ctx, review)
		if err != nil {
			return "", err
		}
		snapshot.ConfirmedLocale = shoplocale.Current(ctx)
		snapshot.Locale = customerNotificationLocale(ctx, snapshot.Locale)
		_, movements, err := applyOrderStock(ctx, nil, snapshot.Lines, 0, stockConfirmed)
		if errors.Is(err, sql.ErrNoRows) {
			return "", staleReview(ctx)
		}
		if err != nil {
			return "", err
		}
		values := db.Values{"cart_id": current.ID, "cart_revision": current.Revision, "gross_cents": snapshot.Totals.Gross, "snapshot": db.NewJSON(snapshot), "created_at": date.Now(ctx)}
		if guestOrder {
			values["guest_token"] = guestToken
		} else {
			values["customer_id"] = customer.ID
		}
		var adminID *int64
		access, assisted := adminaccess.AssistedCustomer(ctx)
		if assisted && !guestOrder && access.CustomerID == customer.ID {
			adminID = &access.AdminID
		}
		id, err := insertOrder(ctx, values, snapshot.Payment, adminID)
		if err != nil {
			return "", err
		}
		if terms != nil {
			if err := terms.record(ctx, id); err != nil {
				return "", err
			}
		}
		if _, err := db.Table("print_artworks").WhereEq("cart_id", current.ID).Update(ctx, db.Values{"order_id": id, "cart_id": nil}); err != nil {
			return "", err
		}
		if err := writeStockMovements(ctx, id, movements); err != nil {
			return "", err
		}
		order, err := Orders.Find[Order](ctx, id)
		if err != nil {
			return "", err
		}
		if adminID != nil {
			actor := EventActor{ID: *adminID, Name: access.AdminName}
			if err := recordOrderEvent(ctx, order, actor, RecordNote, "Ordine inserito in vetrina per conto del cliente.", 1, NewRequestKey()); err != nil {
				return "", err
			}
		}
		notices := []string{mails.StaffOrder}
		if snapshot.Payment.Kind == OnlineCheckout {
			if err := reserveOnlinePayment(ctx, order, guestOrder); err != nil {
				return "", err
			}
		} else {
			notices = append(notices, ReceiptKind)
		}
		if err := queueOrderNotices(ctx, order, notices...); err != nil {
			return "", err
		}
		if snapshot.Coupon != nil {
			if err := coupons.Uses.Insert(ctx, db.Values{"order_id": id, "coupon_id": snapshot.Coupon.ID}); err != nil {
				return "", err
			}
			if _, err := cart.Carts.WhereEq("id", current.ID).Update(ctx, db.Values{"coupon_id": nil, "coupon_code": nil}); err != nil {
				return "", err
			}
		}
		if _, err := cart.Items.WhereEq("cart_id", current.ID).Delete(ctx); err != nil {
			return "", err
		}
		if details != nil {
			if _, err := cart.CheckoutDrafts.WhereEq("cart_id", current.ID).Delete(ctx); err != nil {
				return "", err
			}
		}
		return order.Reference, current.Change(ctx)
	})
}

func staleReview(ctx context.Context) error {
	return catalog.Invalid("review", texts.Get(ctx, "Your quote has changed or expired. Update the total before confirming."))
}

func NewRequestKey() string {
	var bytes [16]byte
	rand.Read(bytes[:])
	return hex.EncodeToString(bytes[:])
}
