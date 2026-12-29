package operations

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/mails"
	"app/services"
	"app/support/catalog"
	"app/support/checkout"
	"app/support/customergroups"
	"app/support/customerregistration"
	"app/support/fiscal"
	"app/support/storecontent"
	"app/support/storefront"
)

type PurchaseSummary struct {
	CheckedAt   *time.Time `json:"checked_at"`
	Status      string     `json:"status"`
	Issues      int        `json:"issues"`
	Stale       bool       `json:"stale"`
	Fingerprint string     `json:"-"`
}

type PurchaseReport struct {
	PurchaseSummary
	Details *PurchaseDetails `json:"details,omitempty"`
}

type PurchaseDetails struct {
	Findings []Finding        `json:"findings"`
	Currency string           `json:"currency"`
	Samples  []Sample         `json:"samples"`
	Probes   []checkout.Probe `json:"probes"`
}

type Finding struct {
	Code   string `json:"code"`
	Level  string `json:"level"`
	Detail string `json:"detail,omitempty"`
}

func (r *PurchaseReport) add(code, level, detail string) {
	r.Details.Findings = append(r.Details.Findings, Finding{code, level, detail})
	if level == "blocked" || level == "limited" {
		r.Issues++
		if r.Status != "blocked" {
			r.Status = level
		}
	}
}

func (r *PurchaseReport) check(code string, ok bool, detail string) {
	level := "ok"
	if !ok {
		level = "limited"
	}
	r.add(code, level, detail)
}

// Use indexed event cursors, not counts or timestamps over the entire catalogue.
// The shop's local date matters because promotions can start or expire at midnight.
func purchaseFingerprint(ctx context.Context) (string, error) {
	state, err := db.Table("store_regional_settings").WhereEq("id", 1).
		SelectRaw(`concat_ws('|',
 (SELECT max(id) FROM operation_events WHERE area='settings'),
 (SELECT string_agg(concat(r.kind,':',r.revision,':',p.id,':',p.revision),',' ORDER BY r.kind)
    FROM store_page_roles r JOIN store_pages p ON p.id=r.page_id),
 (SELECT revision FROM shop_return_settings WHERE id=1),
 (SELECT max(id) FROM operation_events WHERE area='catalog'),
 (SELECT concat(shipping_revision,':',payment_revision) FROM shop_checkout_method_revisions WHERE id=1),
 (SELECT string_agg(country,',' ORDER BY country) FROM shop_checkout_countries),
 (SELECT concat(id,':',xmin::text) FROM shop_order_receipts WHERE kind='test' ORDER BY id DESC LIMIT 1),
 to_char(timezone(time_zone,?::timestamptz),'YYYY-MM-DD')) AS stamp`, date.Now(ctx).UTC()).First[struct{ Stamp string }](ctx)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(state.Stamp+"|"+storefront.Origin(ctx)))), nil
}

func LastPurchaseCheck(ctx context.Context, details bool) (PurchaseReport, error) {
	query := db.Table("shop_purchase_check").WhereEq("id", 1).Select("checked_at", "status", "issues", "fingerprint")
	if details {
		query = query.Select("report")
	}
	row, err := query.First[struct {
		PurchaseSummary
		Report db.JSON[PurchaseDetails]
	}](db.Writer(ctx))
	if db.IsNotFound(err) {
		return PurchaseReport{PurchaseSummary: PurchaseSummary{Status: "unknown", Stale: true}}, nil
	}
	if err != nil {
		return PurchaseReport{}, err
	}
	result := PurchaseReport{PurchaseSummary: row.PurchaseSummary}
	if details {
		result.Details = &row.Report.V
	}
	mark, err := purchaseFingerprint(db.Writer(ctx))
	result.Stale = result.Stale || mark != result.Fingerprint || result.Status == "incomplete"
	return result, err
}

func RunPurchaseCheck(ctx context.Context) (PurchaseReport, error) {
	ctx, cancel := context.WithTimeout(db.Writer(ctx), 25*time.Second)
	defer cancel()
	started := date.Now(ctx).UTC()
	mark, err := purchaseFingerprint(ctx)
	if err != nil {
		return PurchaseReport{}, err
	}
	r := PurchaseReport{PurchaseSummary: PurchaseSummary{CheckedAt: &started, Status: "ready", Fingerprint: mark}, Details: &PurchaseDetails{Samples: []Sample{}, Probes: []checkout.Probe{}}}
	sim, err := checkout.NewSimulation(ctx)
	if err != nil {
		return r, err
	}
	r.Details.Currency = sim.Settings.Currency
	if err = r.configuration(ctx, &sim); err != nil {
		return r, err
	}
	if err = r.sampleCarts(ctx, &sim); err != nil {
		return r, err
	}
	if r.Stale {
		r.Status = "incomplete"
	}
	payload, err := json.Marshal(r.Details)
	if err != nil {
		return r, err
	}
	_, err = db.Exec(ctx, `INSERT INTO shop_purchase_check (id,checked_at,fingerprint,status,issues,report)
 VALUES (1,?,?,?,?,?::jsonb) ON CONFLICT(id) DO UPDATE SET
 checked_at=excluded.checked_at,fingerprint=excluded.fingerprint,status=excluded.status,
 issues=excluded.issues,report=excluded.report
 WHERE shop_purchase_check.checked_at<=excluded.checked_at`, started, mark, r.Status, r.Issues, string(payload))
	if err != nil {
		return r, err
	}
	return LastPurchaseCheck(ctx, true)
}

func (r *PurchaseReport) configuration(ctx context.Context, sim *checkout.Simulation) error {
	identity, err := storecontent.LoadIdentity(ctx)
	if err != nil {
		return err
	}
	if identity.MaintenanceEnabled != nil && *identity.MaintenanceEnabled {
		r.add("access", "blocked", "")
	} else {
		r.add("access", "ok", "")
	}
	coverage, err := storecontent.Inspect(ctx)
	if err != nil {
		return err
	}
	level := "ok"
	if !coverage.Complete() {
		level = "info"
		if coverage.Required {
			level = "blocked"
			for _, code := range identity.Ordered() {
				if coverage.ReadyFor(code) {
					level = "limited"
					break
				}
			}
		}
	}
	r.add("information", level, fmt.Sprintf("%d / %d", coverage.Ready, len(coverage.Items)))
	_, emailErr := mail.ParseAddress(identity.ContactEmail)
	r.check("identity", strings.TrimSpace(identity.Name) != "" && strings.TrimSpace(identity.LegalName) != "" && emailErr == nil, "")
	policy, err := checkout.LoadReturnPolicy(ctx)
	if err != nil {
		return err
	}
	if policy.Enabled {
		r.check("returns", strings.TrimSpace(policy.Address) != "" && strings.TrimSpace(policy.Instructions) != "", "")
	}
	r.check("phone", strings.TrimSpace(identity.Phone) != "", "")
	r.check("origin", storefront.Origin(ctx) != "", "")
	r.check("language", identity.Primary != "" && identity.Languages.Enabled(identity.Primary), identity.Primary)
	if identity.LogoMediaID == nil {
		r.add("logo", "info", "")
	}
	if err = r.catalogue(ctx); err != nil {
		return err
	}
	classes, err := fiscal.Classes.WhereEq("active", true).WhereIn("rate_id", fiscal.Rates.WhereEq("active", true).Select("id")).Count(ctx)
	if err != nil {
		return err
	}
	r.check("taxes", classes > 0, fmt.Sprint(classes))
	f := sim.Settings
	r.check("currency", fiscal.ValidCurrency(f.Currency) && (f.PriceMode == fiscal.Inclusive || f.PriceMode == fiscal.Exclusive), f.PriceMode)
	r.check("fees", sim.InvalidTax == 0, strconv.Itoa(sim.InvalidTax))
	groups, err := customergroups.Groups.WhereEq("quantity_discounts_enabled", true).Count(ctx)
	if err != nil {
		return err
	}
	promos, err := catalog.CurrentPromotions(ctx, catalog.PublicProducts).Count(ctx)
	if err != nil {
		return err
	}
	r.add("pricing", "ok", fmt.Sprintf("%d / %d", groups, promos))
	r.delivery(sim)
	return r.communications(ctx)
}

func (r *PurchaseReport) catalogue(ctx context.Context) error {
	counts, err := catalog.PublicProducts.SelectRaw("count(*) AS visible, count(*) FILTER (WHERE " + catalog.AvailabilityExpression + ") AS available").First[struct{ Visible, Available int64 }](ctx)
	if err != nil {
		return err
	}
	published, err := db.Table("catalog_products").WhereEq("status", "published").Count(ctx)
	if err != nil {
		return err
	}
	r.check("visible", int64(published) == counts.Visible, fmt.Sprintf("%d / %d", counts.Visible, published))
	level := "ok"
	if counts.Available == 0 {
		level = "blocked"
	} else if counts.Available < counts.Visible {
		level = "limited"
	}
	r.add("stock", level, fmt.Sprintf("%d / %d", counts.Available, counts.Visible))
	return nil
}

func (r *PurchaseReport) delivery(sim *checkout.Simulation) {
	c := sim.Coverage
	r.check("shipping", len(c.WithoutShipping) == 0, strings.Join(c.WithoutShipping, ", "))
	r.check("payments", len(c.WithoutPayment) == 0, strings.Join(c.WithoutPayment, ", "))
	r.check("bank", sim.InvalidBank == 0, strconv.Itoa(sim.InvalidBank))
	r.check("gateway", sim.InvalidGateway == 0, strconv.Itoa(sim.InvalidGateway))
	usable := 0
	for _, country := range c.Countries {
		if !slices.Contains(c.WithoutShipping, country) && !slices.Contains(c.WithoutPayment, country) {
			usable++
		}
	}
	level := "ok"
	if usable == 0 {
		level = "blocked"
		// A conditional fee may become zero and a temporarily offline gateway may recover.
		if len(c.Countries) > 0 && (sim.InvalidTax > 0 || sim.InvalidGateway > 0) && hasPotentialRoute(sim) {
			level = "limited"
		}
	} else if usable < len(c.Countries) {
		level = "limited"
	}
	r.add("coverage", level, fmt.Sprintf("%d / %d", usable, len(c.Countries)))
}

func hasPotentialRoute(sim *checkout.Simulation) bool {
	for _, country := range sim.Coverage.Countries {
		shipping, payment := false, false
		for _, m := range sim.MethodsFor(country) {
			shipping = shipping || checkout.IsShipping(m.Kind)
			payment = payment || checkout.IsCheckoutPayment(m.Kind) && m.ValidBankDetails()
		}
		if shipping && payment {
			return true
		}
	}
	return false
}

func (r *PurchaseReport) communications(ctx context.Context) error {
	n, err := checkout.LoadNotificationSettings(ctx)
	if err != nil {
		return err
	}
	reg, err := customerregistration.LoadSettings(ctx)
	if err != nil {
		return err
	}
	if n.GuestEnabled {
		r.add("guest", "ok", "")
	} else {
		r.add("account", "info", "")
	}
	if reg.Mode == customerregistration.Confirmation && customerregistration.CheckConfirmationMail(ctx) != nil {
		if n.GuestEnabled {
			r.add("confirmation", "limited", "")
		} else {
			r.add("newCustomers", "limited", "")
		}
	} else {
		r.add("registration", "ok", string(reg.Mode))
	}
	for _, kind := range customerKinds {
		fields, err := requiredFields(ctx, kind)
		if err != nil {
			return err
		}
		r.check(string(kind), len(fields) > 0, strconv.Itoa(len(fields)))
	}
	revision, transportErr := services.From(ctx).SMTP.TestRevision(ctx)
	enabled := mails.ManagedMailer(ctx) && transportErr == nil
	r.check("transport", enabled, "")
	latest, err := checkout.Receipts.WhereEq("kind", checkout.EmailTestKind).
		WhereRaw("payload->>'SMTPRevision' = ?", strconv.FormatInt(revision, 10)).
		SelectRaw("sent_at IS NOT NULL AS sent").OrderByDesc("id").First[struct{ Sent bool }](ctx)
	if err != nil && !db.IsNotFound(err) {
		return err
	}
	r.check("test", enabled && latest.Sent, "")
	paused, err := mails.DeliveryPaused(ctx)
	if err != nil {
		return err
	}
	if paused {
		r.add("paused", "limited", "")
	}
	r.check("receipt", n.OrderReceiptEnabled, "")
	for _, flag := range []struct {
		code string
		on   bool
	}{
		{"staff", n.StaffOrder && len(n.Recipients.V) > 0}, {"paymentMail", n.Payment}, {"shipment", n.Shipment}, {"delivery", n.Delivery},
	} {
		if !flag.on {
			r.add(flag.code, "info", "")
		} else {
			r.add(flag.code, "ok", "")
		}
	}
	queue, err := checkout.Receipts.WhereNull("sent_at").WhereNull("discarded_at").
		SelectRaw("count(*) AS pending, count(*) FILTER (WHERE attempts>=attempt_limit AND (lease_until IS NULL OR lease_until<=?)) AS failed", date.Now(ctx)).
		First[struct{ Pending, Failed int64 }](ctx)
	if err != nil {
		return err
	}
	r.check("queue", queue.Failed == 0 && (enabled || queue.Pending == 0), fmt.Sprintf("%d / %d", queue.Pending-queue.Failed, queue.Failed))
	return nil
}
