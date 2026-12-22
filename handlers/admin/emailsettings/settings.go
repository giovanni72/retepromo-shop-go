package emailsettings

import (
	"context"
	"net/mail"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/checkout"
	"app/support/operationlog"
)

type settingsInput struct {
	Revision    *int64 `json:"revision"`
	Locale      string `json:"locale"`
	Recipients  string `json:"recipients"`
	Receipt     bool   `json:"order_receipt_enabled"`
	Cancelled   bool   `json:"order_cancel_notice_enabled"`
	Refunded    bool   `json:"order_refund_notice_enabled"`
	StaffOrder  bool   `json:"order_staff_notice_enabled"`
	StaffCancel bool   `json:"cancel_staff_notice_enabled"`
	Payment     bool   `json:"payment_notice_enabled"`
	Shipment    bool   `json:"shipment_notice_enabled"`
	Delivery    bool   `json:"delivery_notice_enabled"`
	Tracking    bool   `json:"tracking_notice_enabled"`
}

func Update(r *web.Request) *web.Response {
	input, err := r.Bind[settingsInput]()
	if err != nil {
		return web.Fail(err)
	}
	var invalid validation.Errors
	if input.Revision == nil || *input.Revision < 0 {
		invalid.Add("revision", lang.Get(r, "Reload the settings and try again."))
	}
	if input.Locale != "it" && input.Locale != "en" {
		invalid.Add("locale", lang.Get(r, "Choose Italian or English."))
	}
	recipients, valid := notificationRecipients(input.Recipients)
	if !valid {
		invalid.Add("recipients", lang.Get(r, "Enter up to 10 valid email addresses, one per line."))
	} else if len(recipients) == 0 && (input.StaffOrder || input.StaffCancel) {
		invalid.Add("recipients", lang.Get(r, "Add at least one recipient for internal alerts."))
	}
	if len(invalid) != 0 {
		return web.InvalidErrors(invalid)
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.EmailWrite); err != nil {
			return err
		}
		count, err := checkout.SettingsTable.WhereEq("id", 1).WhereEq("notification_revision", *input.Revision).
			Update(ctx, db.Values{"notification_revision": *input.Revision + 1, "notification_locale": input.Locale,
				"notification_recipients": db.NewJSON(recipients), "order_receipt_enabled": input.Receipt,
				"order_cancel_notice_enabled": input.Cancelled, "order_refund_notice_enabled": input.Refunded,
				"order_staff_notice_enabled": input.StaffOrder, "cancel_staff_notice_enabled": input.StaffCancel,
				"payment_notice_enabled": input.Payment, "shipment_notice_enabled": input.Shipment,
				"delivery_notice_enabled": input.Delivery, "tracking_notice_enabled": input.Tracking})
		if err == nil && count == 0 {
			return catalog.Invalid("revision", lang.Get(r, "The settings have changed. Reload and try again."))
		}
		return err
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Updated email notifications."))
	return web.RedirectRoute("settings.email")
}

func notificationRecipients(raw string) ([]string, bool) {
	if len(raw) > 4000 {
		return nil, false
	}
	recipients := []string{}
	seen := map[string]bool{}
	for line := range strings.SplitSeq(raw, "\n") {
		email := strings.ToLower(strings.TrimSpace(line))
		if email == "" || seen[email] {
			continue
		}
		address, err := mail.ParseAddress(email)
		if err != nil || address.Address != email || len(email) > 254 || len(recipients) == 10 {
			return nil, false
		}
		seen[email] = true
		recipients = append(recipients, email)
	}
	return recipients, true
}
