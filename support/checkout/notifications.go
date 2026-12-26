package checkout

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"

	"app/mails"
	"app/models"
	"app/support/cart"
	"app/support/shoplocale"
)

type NotificationSettings struct {
	Settings
	Revision    int64             `json:"revision" db:"notification_revision"`
	Locale      string            `json:"locale" db:"notification_locale"`
	Recipients  db.JSON[[]string] `json:"recipients" db:"notification_recipients"`
	StaffOrder  bool              `json:"order_staff_notice_enabled" db:"order_staff_notice_enabled"`
	StaffCancel bool              `json:"cancel_staff_notice_enabled" db:"cancel_staff_notice_enabled"`
	Payment     bool              `json:"payment_notice_enabled" db:"payment_notice_enabled"`
	Shipment    bool              `json:"shipment_notice_enabled" db:"shipment_notice_enabled"`
	Delivery    bool              `json:"delivery_notice_enabled" db:"delivery_notice_enabled"`
	Tracking    bool              `json:"tracking_notice_enabled" db:"tracking_notice_enabled"`
}

func LoadNotificationSettings(ctx context.Context) (NotificationSettings, error) {
	return SettingsTable.Find[NotificationSettings](ctx, 1)
}

type notificationPayload struct {
	Recipient              mail.Address
	Locale                 string
	Receipt                *mails.OrderReceipt
	Outcome                *mails.OrderOutcome
	Notice                 *mails.OrderNotice
	Test                   *mails.SMTPTestMessage
	SMTPRevision           int64
	ConfirmationCiphertext string `json:",omitempty"`
	ConfirmationDigest     string `json:",omitempty"`
}

func (payload notificationPayload) mailable(ctx context.Context, layout mails.Layout) mail.Mailable {
	switch {
	case payload.Receipt != nil:
		m := *payload.Receipt
		layout.LoadProducts(ctx, &m.OrderMailSummary)
		m.Layout = layout
		return m
	case payload.Outcome != nil:
		m := *payload.Outcome
		layout.LoadProducts(ctx, m.Summary)
		m.Layout = layout
		return m
	case payload.Test != nil:
		return *payload.Test
	case payload.Notice != nil:
		m := *payload.Notice
		layout.LoadProducts(ctx, m.Summary)
		m.Layout = layout
		return m
	default:
		return nil
	}
}

const EmailTestKind = "test"
const ConfirmationKind = "confirmation"

func QueueEmailTest(ctx context.Context, key, recipient, locale string, revision int64, message mails.SMTPTestMessage) (int64, error) {
	now := date.Now(ctx)
	payload := notificationPayload{Recipient: mail.Addr(recipient), Locale: locale, Test: &message, SMTPRevision: revision}
	if _, err := Receipts.InsertOrIgnore(ctx, db.Values{"test_key": key, "kind": EmailTestKind, "attempt_limit": TestReceiptAttempts,
		"created_at": now, "next_attempt_at": now, "payload": db.NewJSON(payload)}); err != nil {
		return 0, err
	}
	return Receipts.WhereEq("test_key", key).Value[int64](ctx, "id")
}

func customerNotificationLocale(ctx context.Context, fallback string) string {
	if locale := shoplocale.Current(ctx); locale != "it" || shoplocale.For(ctx).Primary != "it" {
		return locale
	}
	return fallback
}

func QueueConfirmation(ctx context.Context, customer models.Customer, link, digest string) error {
	settings, err := LoadNotificationSettings(ctx)
	if err != nil {
		return err
	}
	ciphertext, err := crypt.EncryptString(ctx, link)
	if err != nil {
		return err
	}
	now := date.Now(ctx)
	locale := customerNotificationLocale(ctx, settings.Locale)
	payload := notificationPayload{Recipient: customer.MailAddress(), Locale: locale,
		ConfirmationCiphertext: ciphertext, ConfirmationDigest: digest}
	return Receipts.Insert(ctx, db.Values{"confirmation_customer_id": customer.ID, "kind": ConfirmationKind,
		"created_at": now, "next_attempt_at": now, "payload": db.NewJSON(payload)})
}

func SupersedeConfirmation(ctx context.Context, customerID int64) error {
	now := date.Now(ctx)
	_, err := Receipts.WhereEq("confirmation_customer_id", customerID).WhereNull("sent_at").
		WhereNull("discarded_at").WhereGroup(func(q *db.Query) *db.Query {
		return q.WhereNull("lease_until").OrWhere("lease_until", "<=", now)
	}).Update(ctx, db.Values{"discarded_at": now, "lease_token": nil, "lease_until": nil,
		"payload": db.Raw("payload - 'ConfirmationCiphertext'")})
	return err
}
func (settings NotificationSettings) queues(kind string) bool {
	switch kind {
	case ReceiptKind:
		return settings.OrderReceiptEnabled
	case StatusCancelled:
		return settings.OrderCancelNoticeEnabled
	case StatusRefunded:
		return settings.OrderRefundNoticeEnabled
	case mails.StaffOrder:
		return settings.StaffOrder
	case mails.StaffCancel:
		return settings.StaffCancel
	case mails.Payment:
		return settings.Payment
	case mails.Shipment:
		return settings.Shipment
	case mails.Delivery:
		return settings.Delivery
	case mails.Tracking:
		return settings.Tracking
	}
	return false
}

var fulfillmentNoticeKinds = []string{mails.Shipment, mails.Tracking, mails.Delivery}

func queueFulfillmentNotice(ctx context.Context, order Order, kind string) error {
	settings, err := LoadNotificationSettings(ctx)
	if err != nil {
		return err
	}
	prior := Receipts.WhereEq("order_id", order.ID).WhereIn("kind", fulfillmentNoticeKinds)
	if kind == mails.Tracking && !settings.Tracking {
		// Refresh only a pending notice. A correction must not repeat a sent one.
		kind = mails.Shipment
		if order.FulfillmentStatus == StatusDelivered {
			kind = mails.Delivery
		}
		changed, err := discardPending(ctx, prior.WhereEq("kind", kind))
		if err != nil || changed == 0 {
			return err
		}
		return settings.queueNotices(ctx, order, kind)
	}
	if err := supersedeNotices(ctx, prior); err != nil {
		return err
	}
	return settings.queueNotices(ctx, order, kind)
}

func discardPending(ctx context.Context, query *db.Query) (int64, error) {
	return query.WhereNull("sent_at").WhereNull("discarded_at").Update(ctx, db.Values{"discarded_at": date.Now(ctx)})
}

func supersedeNotices(ctx context.Context, query *db.Query) error {
	_, err := discardPending(ctx, query)
	return err
}

func queueOrderNotices(ctx context.Context, order Order, kinds ...string) error {
	settings, err := LoadNotificationSettings(ctx)
	if err != nil {
		return err
	}
	return settings.queueNotices(ctx, order, kinds...)
}

func (settings NotificationSettings) queueNotices(ctx context.Context, order Order, kinds ...string) error {
	for _, kind := range kinds {
		if !settings.queues(kind) {
			continue
		}
		if kind == mails.StaffOrder || kind == mails.StaffCancel {
			for _, email := range settings.Recipients.V {
				payload, err := buildNotification(ctx, order, kind, settings.Locale, mail.Addr(email))
				if err != nil {
					return err
				}
				if err := enqueueNotice(ctx, order, kind, email, 0, payload); err != nil {
					return err
				}
			}
			continue
		}
		var sequence int64
		switch kind {
		case mails.Tracking, mails.Shipment, mails.Delivery:
			sequence = order.TrackingRevision
		case ReceiptKind:
			sequence = order.ReceiptSequence()
		}
		snapshot := order.Snapshot.V
		payload, err := buildNotification(ctx, order, kind, snapshot.CustomerLocale(settings.Locale), mail.Addr(snapshot.Email, snapshot.Name))
		if err != nil {
			return err
		}
		if err := enqueueNotice(ctx, order, kind, "", sequence, payload); err != nil {
			return err
		}
	}
	return nil
}

func enqueueNotice(ctx context.Context, order Order, kind, recipientKey string, sequence int64, payload notificationPayload) error {
	now := date.Now(ctx)
	_, err := Receipts.InsertOrIgnore(ctx, db.Values{
		"order_id": order.ID, "revision": order.CommercialRevision, "kind": kind, "recipient_key": recipientKey, "sequence": sequence,
		"created_at": now, "next_attempt_at": now, "payload": db.NewJSON(payload),
	})
	return err
}

func buildNotification(ctx context.Context, order Order, kind, locale string, recipient mail.Address) (notificationPayload, error) {
	payload := notificationPayload{Recipient: recipient, Locale: locale}
	snapshot := order.Snapshot.V
	root := strings.TrimRight(config.From(ctx).App.URL, "/")
	detailURL := ""
	if kind == mails.StaffOrder || kind == mails.StaffCancel {
		detailURL = fmt.Sprintf("%s/admin/orders/%d", root, order.ID)
	} else if order.CustomerID != nil {
		languages, err := shoplocale.Load(ctx)
		if err != nil {
			return notificationPayload{}, err
		}
		detailURL = root + languages.Path(locale, "/account/orders/"+order.Reference)
	}
	switch kind {
	case ReceiptKind, mails.Payment:
		message := &mails.OrderReceipt{OrderID: order.ID, OrderReference: order.Reference, Locale: locale, Updated: order.CommercialRevision > 0,
			Paid: order.PaymentStatus == "paid", ManualPayment: kind == mails.Payment, CustomerAreaURL: detailURL,
			OrderMailSummary: orderMailSummary(snapshot, locale)}
		if snapshot.Name != "" {
			message.Greeting = "Ciao " + snapshot.Name + ","
			if locale == "en" {
				message.Greeting = "Hi " + snapshot.Name + ","
			}
		}
		if !message.Paid && snapshot.Totals.Gross > 0 {
			_, message.PaymentInstructions = snapshot.Payment.localized(locale)
			if bank := snapshot.Payment.Bank; bank != nil {
				message.BankBeneficiary, message.BankIBAN, message.BankBIC = bank.Beneficiary, bank.IBAN, bank.BIC
			}
		}
		payload.Receipt = message
	case StatusCancelled, StatusRefunded:
		payload.Outcome = &mails.OrderOutcome{OrderID: order.ID, OrderReference: order.Reference, Locale: locale, Refunded: kind == StatusRefunded,
			GrossCents: snapshot.Totals.Gross, Currency: snapshot.Currency, CustomerAreaURL: detailURL}
	default:
		payload.Notice = &mails.OrderNotice{OrderID: order.ID, OrderReference: order.Reference, Locale: locale, Kind: kind, CustomerName: snapshot.Name,
			TrackingCode: order.TrackingCode, TrackingCarrier: order.TrackingCarrier, TrackingURL: order.TrackingURL,
			GrossCents: snapshot.Totals.Gross, Currency: snapshot.Currency, DetailURL: detailURL}
	}
	payload.addOrderSummary(order)
	return payload, nil
}

func (payload *notificationPayload) addOrderSummary(order Order) {
	snapshot := order.Snapshot.V
	if payload.Notice != nil {
		payload.Notice.Pickup = snapshot.Shipping.Kind == Pickup
	}
	if notice := payload.Notice; notice != nil && notice.Summary == nil {
		summary := orderMailSummary(snapshot, payload.Locale)
		notice.Summary = &summary
		notice.Delivered = order.FulfillmentStatus == StatusDelivered
		if notice.Kind == mails.StaffOrder && snapshot.Totals.Gross > 0 {
			_, notice.PaymentInstructions = snapshot.Payment.localized(payload.Locale)
		}
	}
	if outcome := payload.Outcome; outcome != nil && outcome.Summary == nil {
		summary := orderMailSummary(snapshot, payload.Locale)
		outcome.Summary = &summary
		outcome.ShipmentRecorded = order.FulfillmentStatus == StatusShipped || order.FulfillmentStatus == StatusDelivered
	}
}

func orderMailSummary(snapshot Snapshot, locale string) mails.OrderMailSummary {
	shippingName, _ := snapshot.Shipping.localized(locale)
	paymentName, _ := snapshot.Payment.localized(locale)
	summary := mails.OrderMailSummary{
		ShippingName: shippingName, PaymentName: paymentName, ShippingCents: snapshot.Shipping.Fee.Gross,
		PaymentFeeCents: snapshot.Payment.Fee.Gross, TaxCents: snapshot.Totals.Tax, GrossCents: snapshot.Totals.Gross, Currency: snapshot.Currency,
	}
	if coupon := snapshot.Coupon; coupon != nil {
		summary.CouponCode, summary.CouponCents = coupon.Code, coupon.Discount
	}
	groups := make(map[string]int)
	for _, line := range snapshot.Lines {
		index, found := groups[line.ConfigurationID]
		if !found {
			index = len(summary.Items)
			name := line.Name
			if locale == "en" && line.NameEN != "" {
				name = line.NameEN
			}
			if line.ConfigurationID != "" {
				groups[line.ConfigurationID] = index
				if line.ProductCode != "" {
					name += " · " + line.ProductCode
				}
			}
			for _, print := range line.Prints {
				name += " · " + print.Position + " · " + strings.TrimSpace(print.Technique+" "+print.Format)
			}
			summary.Items = append(summary.Items, mails.OrderReceiptItem{Name: name, Image: line.Image})
		}
		item := &summary.Items[index]
		item.Quantity += line.Quantity
		if line.Totals != nil {
			item.GrossCents += line.Totals.Gross
		} else {
			item.AmountUnknown = true
		}
		if line.ConfigurationID != "" || len(line.VariantValues) > 0 {
			item.Variants = append(item.Variants, mailVariant(line, locale))
		}
	}
	return summary
}

func mailVariant(line cart.Line, locale string) string {
	parts := []string{fmt.Sprintf("%d × %s", line.Quantity, line.Code)}
	for _, value := range line.VariantValues {
		axis, name := value.Axis, value.Name
		if locale == "en" {
			if value.AxisEN != "" {
				axis = value.AxisEN
			}
			if value.NameEN != "" {
				name = value.NameEN
			}
		}
		parts = append(parts, axis+" "+name)
	}
	return strings.Join(parts, " · ")
}
