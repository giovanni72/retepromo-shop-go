package checkout

import (
	"context"

	"go.laravel.com/db"
)

var SettingsTable = db.Table("shop_checkout_settings")
var AllowedCountries = db.Table("shop_checkout_countries")

type Settings struct {
	OrderRules               db.JSON[OrderRules] `json:"-"`
	MockupEnabled            bool                `json:"-"`
	ArtworkRequired          bool                `json:"-"`
	QuantityLayout           string              `json:"-"`
	OrderReceiptEnabled      bool                `json:"order_receipt_enabled"`
	OrderCancelNoticeEnabled bool                `json:"order_cancel_notice_enabled"`
	OrderRefundNoticeEnabled bool                `json:"order_refund_notice_enabled"`
	GuestEnabled             bool                `json:"guest_enabled"`
}

func LoadSettings(ctx context.Context) (Settings, error) {
	return SettingsTable.Find[Settings](ctx, 1)
}
