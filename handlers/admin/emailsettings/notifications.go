package emailsettings

import (
	"app/support/shoplocale"
	"context"
	"crypto/rand"
	_ "embed"
	"slices"
	"sync"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/mail"
	"go.laravel.com/web"

	"app/mails"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/checkout"
)

type templateChoice struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
}

var templates = []templateChoice{
	{checkout.ReceiptKind, "Order summary email"},
	{"receipt_updated", "Updated order summary"},
	{"receipt_paid", "Order confirmed and paid"},
	{mails.StaffOrder, "New order to staff"},
	{mails.Payment, "Payment received email"},
	{mails.ReturnNotice, "Returns and after-sales support"},
	{checkout.StatusCancelled, "Order cancelled email"},
	{mails.StaffCancel, "Cancellation to staff"},
	{checkout.StatusRefunded, "Refund confirmed email"},
	{mails.Shipment, "Order shipped email"},
	{mails.Delivery, "Order delivered email"},
	{mails.Tracking, "Tracking updated email"},
	{"verification", "Email address verification"},
	{"activation", "Customer account activation"},
	{"reset", "Customer password recovery"},
	{"admin_reset", "Administrator password recovery"},
	{"mockup", "Order mockup email"},
	{"store_activation", "Store setup email"},
	{"store_handover", "Store handover email"},
}

func templateChoices(ctx context.Context) []templateChoice {
	choices := slices.Clone(templates)
	for i := range choices {
		choices[i].Label = lang.Get(ctx, choices[i].Label)
	}
	return choices
}

type notificationLogEntry struct {
	ID          int64      `json:"id"`
	OrderID     *int64     `json:"order_id"`
	Kind        string     `json:"kind"`
	Recipient   string     `json:"recipient"`
	State       string     `json:"state"`
	LastOutcome *string    `json:"last_outcome"`
	Locale      string     `json:"locale"`
	Attempts    int        `json:"attempts"`
	CreatedAt   *time.Time `json:"created_at"`
	SentAt      *time.Time `json:"sent_at"`
}

type notificationAttempt struct {
	Number     int        `json:"number"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
	Outcome    string     `json:"outcome"`
}

const attemptOutcome = `CASE WHEN a.outcome = 'sending' AND
	(n.lease_until IS NULL OR n.lease_until <= ? OR n.lease_token IS DISTINCT FROM a.token)
	THEN 'unknown' ELSE a.outcome END`

func Index(r *web.Request) *web.Response {
	var filter struct {
		View     string `json:"view"`
		Template string `json:"template"`
		Locale   string `json:"locale"`
		OrderID  int64  `json:"order"`
		Selected int64  `json:"notification"`
	}
	if err := r.QueryInto(&filter); err != nil {
		return web.Fail(err)
	}
	now := date.Now(r)
	state := `CASE WHEN n.sent_at IS NOT NULL THEN 'accepted'
		WHEN n.lease_until > ? THEN 'sending'
		WHEN n.discarded_at IS NOT NULL THEN 'obsolete'
		WHEN n.attempts >= n.attempt_limit THEN 'failed'
		ELSE 'queued' END AS state`
	query := db.Table("shop_order_receipts AS n").LeftJoin("shop_orders AS o", "o.id", "=", "n.order_id").
		Select("n.id", "n.order_id", "n.kind", "n.attempts", "n.created_at", "n.sent_at").
		SelectRaw("coalesce(n.payload->'Recipient'->>'Email', o.snapshot->>'email', '') AS recipient").
		SelectRaw("coalesce(n.payload->>'Locale', 'it') AS locale").SelectRaw(state, now).
		SelectRaw(`(SELECT `+attemptOutcome+` FROM shop_order_notification_attempts AS a
			WHERE a.notification_id = n.id ORDER BY a.number DESC LIMIT 1) AS last_outcome`, now).OrderByDesc("n.id")
	if filter.OrderID > 0 {
		query = query.WhereEq("n.order_id", filter.OrderID)
	}
	log, err := query.Paginate[notificationLogEntry](r, r.Page(20))
	if err != nil {
		return web.Fail(err)
	}
	var attempts []notificationAttempt
	if filter.Selected > 0 {
		attempts, err = db.Table("shop_order_notification_attempts AS a").Join("shop_order_receipts AS n", "n.id", "=", "a.notification_id").
			Select("a.number", "a.started_at", "a.finished_at").SelectRaw(attemptOutcome+" AS outcome", now).
			WhereEq("a.notification_id", filter.Selected).OrderByDesc("a.number").Limit(30).Get[notificationAttempt](r)
		if err != nil {
			return web.Fail(err)
		}
	}
	kind, locale := "receipt", "it"
	if validTemplate(filter.Template) {
		kind = filter.Template
	}
	if validLanguage(r, filter.Locale) {
		locale = filter.Locale
	}
	design := sync.OnceValues(func() (mails.TemplateSettings, error) { return mails.LoadSettings(r) })
	preview := inertia.Lazy(func(ctx context.Context) (map[string]string, error) {
		settings, err := design()
		if err != nil {
			return nil, err
		}
		return renderPreview(ctx, settings, kind, locale)
	})
	return inertia.Render("Admin/Settings/Email", inertia.Props{"settings": inertia.Lazy(checkout.LoadNotificationSettings), "log": log.WithQueryString(),
		"attempts": attempts, "selected": filter.Selected, "order": filter.OrderID, "view": filter.View, "templates": templateChoices(r),
		"transport": inertia.Lazy(services.From(r).SMTP.View), "testKey": rand.Text(), "csrfToken": r.Session().Token(),
		"preview": preview, "emailTemplate": inertia.Lazy(func(context.Context) (mails.TemplateSettings, error) { return design() }), "defaultDesign": mails.DefaultDesign(),
	}).WithHeader("Cache-Control", "no-store")
}

func validTemplate(kind string) bool {
	for _, template := range templates {
		if template.Kind == kind {
			return true
		}
	}
	return false
}

func Retry(r *web.Request) *web.Response {
	id, err := r.PathInt("notification")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	err = db.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.EmailWrite); err != nil {
			return err
		}
		now := date.Now(ctx)
		count, err := checkout.Receipts.WhereEq("id", id).WhereNull("sent_at").WhereNull("discarded_at").
			WhereColumn("attempts", ">=", "attempt_limit").WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereNull("lease_until").OrWhere("lease_until", "<=", now)
		}).Update(ctx, db.Values{"attempt_limit": db.Raw("attempts + CASE WHEN kind = ? THEN ?::integer ELSE ?::integer END",
			checkout.EmailTestKind, checkout.TestReceiptAttempts, checkout.ReceiptAttempts), "next_attempt_at": now})
		if err == nil && count == 0 {
			return catalog.Invalid("notification", lang.Get(r, "The message is not available for a new attempt."))
		}
		return err
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "New attempt to send in."))
	return web.RedirectRoute("settings.email", "view", "log", "notification", id)
}

//go:embed shirt.png
var shirt []byte

func sample(ctx context.Context, kind, locale string, layout mails.Layout) mail.Message {
	const link = "https://example.test/demo"
	en := locale == "en"
	switch kind {
	case "verification":
		return (mails.CustomerVerification{Layout: layout, URL: link, Locale: locale, English: en}).Build(ctx)
	case "activation":
		return (mails.CustomerActivation{Layout: layout, URL: link, Locale: locale}).Build(ctx)
	case "reset":
		return (mails.CustomerPasswordReset{Layout: layout, URL: link, Locale: locale, English: en}).Build(ctx)
	case "admin_reset":
		return (mails.AdminPasswordReset{Layout: layout, URL: link, Locale: locale, English: en}).Build(ctx)
	case "mockup":
		if en {
			return layout.Action(ctx, locale, "Order mockup ORD-2026-1001", "Review the print files within 7 days.", "View mockup", link, "")
		}
		return layout.Action(ctx, locale, "Mockup ordine ORD-2026-1001", "Scarica e controlla i file del mockup entro 7 giorni.", "Apri il mockup", link, "")
	case "store_activation", "store_handover":
		return (mails.ShopInvitation{Layout: layout, Name: "Forma", URL: link, Locale: locale, Handover: kind == "store_handover"}).Build(ctx)
	}
	layout.Products = map[string][]byte{"shirt": shirt}
	summary := mails.OrderMailSummary{Items: []mails.OrderReceiptItem{{Image: "shirt", Name: "T-shirt demo", Quantity: 2, GrossCents: 3200}},
		GrossCents: 3890, Currency: "EUR", ShippingName: "Corriere demo", PaymentName: "Pagamento demo", ShippingCents: 690, TaxCents: 701}
	if locale == "en" {
		summary.ShippingName, summary.PaymentName = "Example courier", "Demo payment"
	}
	switch kind {
	case checkout.ReceiptKind, "receipt_updated", "receipt_paid", mails.Payment:
		summary.Greeting = "Ciao Alex,"
		if en {
			summary.Greeting = "Hi Alex,"
		}
		return (mails.OrderReceipt{Layout: layout, CustomerAreaURL: link, OrderID: 1001, OrderReference: "ORD-2026-1001", Locale: locale, Updated: kind == "receipt_updated",
			Paid: kind == "receipt_paid" || kind == mails.Payment, ManualPayment: kind == mails.Payment, OrderMailSummary: summary}).Build(ctx)
	case checkout.StatusCancelled, checkout.StatusRefunded:
		return (mails.OrderOutcome{Layout: layout, CustomerAreaURL: link, OrderID: 1001, OrderReference: "ORD-2026-1001", Locale: locale, Refunded: kind == checkout.StatusRefunded,
			GrossCents: summary.GrossCents, Currency: summary.Currency, Summary: &summary}).Build(ctx)
	case mails.ReturnNotice:
		return (mails.OrderNotice{Layout: layout, DetailURL: link, OrderID: 1001, OrderReference: "ORD-2026-1001", Kind: kind, Locale: locale, StatusSubject: "Pratica RES-0042 · Ordine ORD-2026-1001", StatusBody: "Reso autorizzato. Segui le istruzioni nella pratica per restituire gli articoli."}).Build(ctx)
	default:
		return (mails.OrderNotice{Layout: layout, DetailURL: link, OrderID: 1001, OrderReference: "ORD-2026-1001", Kind: kind, Locale: locale, CustomerName: "Alex Demo",
			TrackingCode: "DEMO123", TrackingCarrier: "Corriere demo", TrackingURL: "https://example.test/DEMO123",
			GrossCents: summary.GrossCents, Currency: summary.Currency, Summary: &summary}).Build(ctx)
	}
}

func validLanguage(ctx context.Context, code string) bool {
	l, err := shoplocale.Load(ctx)
	return err == nil && l.Selectable(code)
}
