package orders

import (
	"crypto/rand"
	"encoding/hex"
	"strconv"
	"strings"

	"go.laravel.com/web"

	"app/support/adminaccess"
	"app/support/checkout"
)

type orderForms struct {
	Operation string            `json:"operation"`
	EventKey  string            `json:"event_key"`
	NoteKey   string            `json:"note_key"`
	Failed    string            `json:"failed"`
	Input     map[string]string `json:"input"`
	Errors    map[string]string `json:"errors"`
	Stale     bool              `json:"stale"`
}

func formsForOrder(r *web.Request, order checkout.Order) *orderForms {
	if adminaccess.Require(r, adminaccess.OrdersWrite, adminaccess.OrdersStatus, adminaccess.PaymentsManage, adminaccess.PaymentsRefund, adminaccess.PaymentsCollect) != nil {
		return nil
	}
	forms := &orderForms{
		Operation: orderOperation(r.URL.Query().Get("operation")),
		EventKey:  orderRequestKey(), NoteKey: orderRequestKey(),
		Input: map[string]string{}, Errors: map[string]string{},
	}
	session := r.Session()
	old := func(field string) string {
		value, _ := session.OldInput(field)
		text, _ := value.(string)
		return text
	}
	scope, id, valid := strings.Cut(old("native_form"), ":")
	if !valid || id != strconv.FormatInt(order.ID, 10) {
		return forms
	}
	invalid := session.Errors("")
	if len(invalid) == 0 {
		return forms
	}
	var fields []string
	switch scope {
	case "event":
		fields = []string{"reason", "tracking_carrier", "tracking", "tracking_url", "payment_reference"}
		forms.Operation = orderOperation(old("action"))
		forms.Stale = old("status_revision") != strconv.FormatInt(order.StatusRevision, 10) || old("commercial_revision") != strconv.FormatInt(order.CommercialRevision, 10)
		if (checkout.OrderOperation{Action: forms.Operation}).Fulfillment() {
			forms.Stale = forms.Stale || old("tracking_revision") != strconv.FormatInt(order.TrackingRevision, 10)
		}
		forms.EventKey = old("request_key")
	case "note":
		fields = []string{"body"}
		forms.NoteKey = old("request_key")
	case "progress":
		fields = []string{"status_id"}
		forms.Stale = old("status_revision") != strconv.FormatInt(order.StatusRevision, 10) || old("commercial_revision") != strconv.FormatInt(order.CommercialRevision, 10)
	case "payment":
		fields = []string{"reason", "payment_action"}
		forms.Stale = old("status_revision") != strconv.FormatInt(order.StatusRevision, 10)
	case "recovery":
		fields = []string{"session_id"}
		forms.Stale = old("status_revision") != strconv.FormatInt(order.StatusRevision, 10)
	case "receipt", "reconcile":
	default:
		return forms
	}
	forms.Failed = scope
	for _, field := range fields {
		forms.Input[field] = old(field)
	}
	for field, messages := range invalid.All() {
		if len(messages) > 0 {
			forms.Errors[field] = messages[0]
		}
	}
	forms.Stale = forms.Stale || forms.Errors["request_key"] != ""
	if forms.Stale && forms.Errors["status_revision"] == "" && forms.Errors["tracking_revision"] == "" &&
		forms.Errors["commercial_revision"] == "" && forms.Errors["request_key"] == "" {
		forms.Errors["revision"] = "L’ordine è cambiato mentre compilavi il modulo."
	}
	return forms
}

func orderOperation(action string) string {
	switch action {
	case checkout.RecordPreparation, checkout.RecordShipment, checkout.RecordDelivery, checkout.UpdateTracking,
		checkout.RecordPayment, checkout.CancelOrder:
		return action
	default:
		return ""
	}
}

func orderRequestKey() string {
	var bytes [16]byte
	rand.Read(bytes[:])
	return hex.EncodeToString(bytes[:])
}
