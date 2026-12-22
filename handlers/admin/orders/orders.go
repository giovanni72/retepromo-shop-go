package orders

import (
	"app/handlers/orderdocuments"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/handlers/configurator/mockups"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/checkout"
)

func Show(r *web.Request) *web.Response {
	id, err := r.PathInt("order")
	if err != nil {
		return web.Fail(err)
	}
	order, err := checkout.WithStatus(checkout.Orders.Select("shop_orders.*")).Find[checkout.OrderView](r, id)
	if err != nil {
		return web.Fail(err)
	}
	events, err := checkout.Events.WhereEq("order_id", id).OrderByDesc("id").
		Paginate[checkout.Event](r, r.PageNamed("events_page", 50))
	if err != nil {
		return web.Fail(err)
	}
	var receiptStatus string
	receipt, err := checkout.Receipts.WhereEq("order_id", id).WhereEq("kind", checkout.ReceiptKind).
		WhereEq("revision", order.CommercialRevision).WhereEq("sequence", order.ReceiptSequence()).First[checkout.Receipt](r)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return web.Fail(err)
	}
	if err == nil {
		switch {
		case receipt.SentAt != nil:
			receiptStatus = "Inviato"
		case receipt.DiscardedAt != nil:
			receiptStatus = "Riepilogo superato"
		case receipt.Attempts >= receipt.AttemptLimit:
			receiptStatus = "Invio non riuscito"
		default:
			receiptStatus = "In attesa di invio"
		}
	}
	history, err := checkout.CommercialHistory.WhereEq("order_id", id).Select("revision", "admin_id", "reason", "created_at").
		OrderByDesc("revision").Paginate[struct {
		Revision  int64     `json:"revision"`
		AdminID   *int64    `json:"admin_id"`
		Reason    string    `json:"reason"`
		CreatedAt time.Time `json:"created_at"`
	}](r, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}
	lineIDs, err := checkout.OrderLineIDs(r, id, order.CommercialRevision)
	if err != nil {
		return web.Fail(err)
	}
	movements, err := checkout.StockMovementsWithOrderLines(id).OrderByDesc("id").
		Paginate[checkout.StockMovementWithLine](r, r.PageNamed("stock_page", 50))
	if err != nil {
		return web.Fail(err)
	}
	settings, err := checkout.LoadSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	statuses := []checkout.OrderStatus{}
	if order.Status == "placed" && order.Unshipped() {
		statuses, err = checkout.StatusChoices(r, true)
		if err != nil {
			return web.Fail(err)
		}
	}
	payment, err := checkout.OnlineAttempt(r, id)
	if err != nil {
		return web.Fail(err)
	}
	manualPayment, err := checkout.LoadManualPayment(r, id)
	if err != nil {
		return web.Fail(err)
	}
	refund, err := checkout.LoadOnlineRefund(r, payment)
	if err != nil {
		return web.Fail(err)
	}
	if !adminaccess.Current(r).Has(adminaccess.PaymentsRead) {
		payment = nil
		refund = nil
		manualPayment = nil
	}
	var paymentReference, paymentIssue string
	var refundIssue string
	var attempt *paymentAttemptDetails
	if payment != nil {
		paymentReference, paymentIssue = payment.Reference, payment.Issue
		attempt = &paymentAttemptDetails{ID: payment.ID, SessionID: payment.SessionID, TransactionID: payment.IntentID, Recoverable: payment.CanRecoverSession(order.Order)}
	}
	if refund != nil {
		refundIssue = refund.Issue
		attempt.RefundID = refund.ProviderRefundID
	}
	canRefund := payment != nil && order.Status == "placed" && order.PaymentStatus == "paid" && order.Unshipped() &&
		(refund == nil || (refund.RequestedAt == nil && refund.State == "failed"))
	if canRefund {
		gateway := services.From(r).PaymentGateways[payment.ProviderID]
		if gateway == nil || gateway.Scope() != payment.ProviderScope {
			canRefund = false
			refundIssue = "original-account"
		}
	}
	artworks, err := orderArtworks(r, id)
	if err != nil {
		return web.Fail(err)
	}
	var mockup *mockups.Proposal
	if settings.MockupEnabled && services.From(r).ConfiguratorViews() != nil {
		proposal, err := mockups.ForOrder(r, id, order.CommercialRevision)
		if err == nil {
			mockup = &proposal
		} else if !db.IsNotFound(err) {
			return web.Fail(err)
		}
	}
	files, err := orderdocuments.Admin.List(r, order.Order)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Orders/Show", inertia.Props{"documents": files, "mockup": mockup, "artworks": artworks, "order": order, "events": events.WithQueryString(), "receiptStatus": receiptStatus, "onlinePayment": payment,
		"paymentReference": paymentReference, "paymentIssue": paymentIssue, "paymentAttempt": attempt,
		"onlineRefund": refund, "refundIssue": refundIssue, "canRefund": canRefund,
		"manualPayment":  manualPayment,
		"receiptEnabled": settings.OrderReceiptEnabled, "revisable": order.Revisable() && !order.DisplayStatus.V.LockEdits, "manualApproval": settings.OrderRules.V.ManualApproval, "bankShipping": settings.OrderRules.V.BankShipping, "canOverride": settings.OrderRules.V.AllowOverride && adminaccess.Current(r).Owner(), "history": history.WithQueryString(),
		"lineIds": lineIDs, "stockMovements": movements.WithQueryString(), "statuses": statuses, "csrfToken": r.Session().Token(),
		"orderForms": formsForOrder(r, order.Order)})
}

type paymentAttemptDetails struct {
	ID            int64   `json:"id"`
	SessionID     *string `json:"session_id"`
	TransactionID *string `json:"transaction_id"`
	RefundID      *string `json:"refund_id"`
	Recoverable   bool    `json:"recoverable"`
}

func ShowRevision(r *web.Request) *web.Response {
	id, err := r.PathInt("order")
	if err != nil {
		return web.Fail(err)
	}
	revision, err := r.PathInt("revision")
	if err != nil {
		return web.Fail(err)
	}
	record, err := checkout.CommercialHistory.WhereEq("order_id", id).WhereEq("revision", revision).First[checkout.CommercialRevision](r)
	if err != nil {
		return web.Fail(err)
	}
	after, err := checkout.OrderLineIDs(r, id, revision)
	if err != nil {
		return web.Fail(err)
	}
	var before []int64
	if record.Previous != nil {
		before, err = checkout.OrderLineIDs(r, id, revision-1)
		if err != nil {
			return web.Fail(err)
		}
	}
	return inertia.Render("Admin/Orders/Revision", inertia.Props{
		"orderID": id, "record": record, "beforeLineIds": before, "afterLineIds": after,
	})
}

func StoreReceipt(r *web.Request) *web.Response {
	id, err := r.PathInt("order")
	if err != nil {
		return web.Fail(err)
	}
	if err := checkout.QueueCurrentReceipt(r, id); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Richiesta di riepilogo registrata.")
	return web.RedirectRoute("orders.show", "order", id)
}

func StoreEvent(r *web.Request) *web.Response {
	id, err := r.PathInt("order")
	if err != nil {
		return web.Fail(err)
	}
	var input struct {
		checkout.OrderOperation
		Quick            bool   `json:"quick"`
		Confirm          bool   `json:"confirm"`
		PaymentReference string `json:"payment_reference"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	required := adminaccess.OrdersWrite
	if input.Action == checkout.RecordPayment {
		required = adminaccess.PaymentsCollect
	} else if input.Fulfillment() {
		required = adminaccess.OrdersStatus
	}
	if err := adminaccess.Require(r, required); err != nil {
		return web.Fail(err)
	}
	var invalid validation.Errors
	if input.Fulfillment() {
		key, err := hex.DecodeString(input.RequestKey)
		if err != nil || len(key) != 16 {
			invalid.Add("request_key", "Ricarica la pagina e riprova.")
		}
	}
	if input.Action == checkout.RecordPayment {
		input.PaymentReference = strings.TrimSpace(input.PaymentReference)
		catalog.CheckText(&invalid, "payment_reference", input.PaymentReference, 160, true, false)
	}
	if input.Action == checkout.RecordShipment || input.Action == checkout.UpdateTracking {
		catalog.CheckText(&invalid, "tracking", input.Code, 120, false, false)
		catalog.CheckText(&invalid, "tracking_carrier", input.Carrier, 100, true, false)
		catalog.CheckText(&invalid, "tracking_url", input.URL, 2048, false, false)
		if input.URL != "" {
			link, err := url.Parse(input.URL)
			if err != nil || link.Scheme != "https" || link.Hostname() == "" || link.User != nil || input.Code == "" {
				invalid.Add("tracking_url", "Inserisci un link HTTPS e il relativo codice di tracciamento.")
			}
		}
	}
	catalog.CheckText(&invalid, "reason", input.Reason, 1000, input.Action == checkout.CancelOrder, true)
	if !input.Confirm {
		invalid.Add("confirm", "Conferma l’operazione.")
	}
	if len(invalid) > 0 {
		return web.InvalidErrors(invalid)
	}
	user := models.CurrentUser(r)
	if input.Action == checkout.RecordPayment {
		err = checkout.RecordManualPayment(r, id, user, input.PaymentReference, input.Reason, input.CommercialRevision, input.StatusRevision)
	} else {
		err = checkout.Operate(r, id, user, input.OrderOperation)
	}
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Ordine aggiornato.")
	if input.Quick {
		return web.Back()
	}
	return web.RedirectRoute("orders.show", "order", id)
}
