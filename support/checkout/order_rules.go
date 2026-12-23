package checkout

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/lang"

	"app/support/adminaccess"
	"app/support/catalog"
)

type OrderRules struct {
	Revision         int64 `json:"revision"`
	MockupProduction bool  `json:"mockup_production"`
	MockupShipping   bool  `json:"mockup_shipping"`
	ManualApproval   bool  `json:"manual_approval"`
	BankProduction   bool  `json:"bank_production"`
	OnlineProduction bool  `json:"online_production"`
	CodProduction    bool  `json:"cod_production"`
	BankShipping     bool  `json:"bank_shipping"`
	CodShipping      bool  `json:"cod_shipping"`
	TrackingRequired bool  `json:"tracking_required"`
	AllowOverride    bool  `json:"allow_override"`
}

func (order Order) checkWork(ctx context.Context, shipping, override bool, reason string) error {
	settings, err := SettingsTable.SharedLock().Find[Settings](ctx, 1)
	if err != nil {
		return err
	}
	rules := settings.OrderRules.V
	field := "status_id"
	if shipping {
		field = "action"
	}
	if override {
		if !rules.AllowOverride || !adminaccess.Current(ctx).Owner() || strings.TrimSpace(reason) == "" {
			return catalog.Invalid(field, lang.Get(ctx, "An override requires the owner’s approval and a reason."))
		}
		return nil
	}
	if order.PaymentStatus != "paid" && order.GrossCents > 0 {
		switch order.Snapshot.V.Payment.Kind {
		case BankTransfer:
			if shipping && rules.BankShipping {
				return catalog.Invalid(field, lang.Get(ctx, "Record the bank transfer before shipping."))
			}
			if !shipping && rules.BankProduction {
				return catalog.Invalid(field, lang.Get(ctx, "Record the bank transfer before production."))
			}
		case CashOnDelivery:
			if shipping && rules.CodShipping || !shipping && rules.CodProduction {
				return catalog.Invalid(field, lang.Get(ctx, "Record receipt of the cash on delivery payment before continuing."))
			}
		case OnlineCheckout:
			if !shipping && rules.OnlineProduction {
				return catalog.Invalid(field, lang.Get(ctx, "Wait for payment confirmation before production."))
			}
		}
	}
	if settings.MockupEnabled && (shipping && rules.MockupShipping || !shipping && rules.MockupProduction) {
		blocked, err := db.Table("order_mockups").Select("state").WhereEq("order_id", order.ID).
			WhereEq("revision", order.CommercialRevision).WhereIn("state", []string{"to_prepare", "revision", "awaiting_confirmation"}).
			SharedLock().Get[struct{ State string }](ctx)
		if err != nil {
			return err
		}
		if len(blocked) > 0 {
			return catalog.Invalid(field, lang.Get(ctx, "The proof for the current revision must be approved."))
		}
	}
	return nil
}

func (order Order) checkEditable(ctx context.Context) error {
	status, err := OrderStatuses.SharedLock().Find[OrderStatus](ctx, order.DisplayStatusID)
	if err != nil {
		return err
	}
	if status.LockEdits {
		return catalog.Invalid("review", lang.Get(ctx, "The order status prevents changes to commercial terms."))
	}
	return nil
}
