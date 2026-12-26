package checkout

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/mail"
	"slices"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/operationlog"
)

var (
	Returns        = db.Table("shop_returns")
	ReturnEvents   = db.Table("shop_return_events")
	ReturnRefunds  = db.Table("shop_return_refunds")
	returnSettings = db.Table("shop_return_settings")
)

type ReturnPolicy struct {
	Revision     int64  `json:"revision"`
	Enabled      bool   `json:"enabled"`
	Cancel       bool   `json:"cancel"`
	Partial      bool   `json:"partial"`
	Photos       bool   `json:"photos"`
	Notify       bool   `json:"notify"`
	Days         int    `json:"days"`
	Reasons      string `json:"reasons"`
	Address      string `json:"address"`
	Instructions string `json:"instructions"`
	Costs        string `json:"costs"`
	Recipients   string `json:"recipients"`
}

func LoadReturnPolicy(ctx context.Context) (ReturnPolicy, error) {
	row, err := returnSettings.Find[struct {
		Revision    int64
		Preferences db.JSON[ReturnPolicy]
	}](ctx, 1)
	p := row.Preferences.V
	if p.Revision == 0 {
		p = ReturnPolicy{Partial: true, Notify: true, Photos: true, Reasons: "Taglia non adatta\nArticolo errato\nDifetto\nDanno nel trasporto\nQuantità mancante\nRipensamento\nAltro", Costs: "Da concordare con il negozio"}
	}
	p.Revision = row.Revision
	return p, err
}

func (p ReturnPolicy) Save(ctx context.Context) error {
	if p.Days < 0 || p.Days > 3650 || len(p.Instructions) > 4000 || len(p.Address) > 1000 || len(p.Costs) > 500 || len(p.Reasons) > 2000 || strings.TrimSpace(p.Reasons) == "" || len(p.Recipients) > 1000 {
		return catalog.Invalid("returns.reasons", lang.Get(ctx, "Check return reasons, instructions and days (0–3650)."))
	}
	for email := range strings.SplitSeq(p.Recipients, "\n") {
		email = strings.TrimSpace(email)
		if email == "" {
			continue
		}
		a, err := mail.ParseAddress(email)
		if err != nil || a.Address != email {
			return catalog.Invalid("returns.recipients", lang.Get(ctx, "Enter one valid email address per line."))
		}
	}
	n, err := returnSettings.WhereEq("id", 1).WhereEq("revision", p.Revision).Update(ctx, db.Values{"revision": p.Revision + 1, "preferences": db.NewJSON(p)})
	if err == nil && n != 1 {
		return catalog.Invalid("returns.revision", lang.Get(ctx, "Settings changed. Reload this page."))
	}
	return err
}

type ReturnCase struct {
	ID        int64                 `json:"id"`
	OrderID   int64                 `json:"order_id"`
	Revision  int64                 `json:"revision"`
	Version   int64                 `json:"version"`
	Kind      string                `json:"kind"`
	Stage     string                `json:"stage"`
	Physical  bool                  `json:"physical"`
	Reason    string                `json:"reason"`
	Items     db.JSON[[]ReturnLine] `json:"items"`
	CreatedAt time.Time             `json:"created_at"`
	UpdatedAt time.Time             `json:"updated_at"`
	AdminID   *int64                `json:"admin_id,omitempty"`
}

type ReturnLine struct {
	Position     int    `json:"position"`
	Name         string `json:"name"`
	Code         string `json:"code"`
	Variant      string `json:"variant"`
	Reason       string `json:"reason"`
	Ordered      int    `json:"ordered"`
	Requested    int    `json:"requested"`
	Approved     int    `json:"approved"`
	Received     int    `json:"received"`
	Resell       int    `json:"resell"`
	Managed      bool   `json:"managed"`
	Personalized bool   `json:"personalized"`
	Gross        int64  `json:"gross"`
	Tax          int64  `json:"tax"`
	Discount     int64  `json:"discount"`
}
type ReturnInput struct {
	Revision int64         `json:"revision"`
	Key      string        `json:"key"`
	Kind     string        `json:"kind"`
	Reason   string        `json:"reason"`
	Message  string        `json:"message"`
	Lines    []LineRequest `json:"lines"`
}
type LineRequest struct {
	Position int    `json:"position"`
	Quantity int    `json:"quantity"`
	Resell   int    `json:"resell"`
	Reason   string `json:"reason"`
}
type ReturnChange struct {
	Version   int64         `json:"version"`
	Action    string        `json:"action"`
	Message   string        `json:"message"`
	Lines     []LineRequest `json:"lines"`
	Amount    int64         `json:"amount"`
	Shipping  int64         `json:"shipping"`
	Method    string        `json:"method"`
	Reference string        `json:"reference"`
	PaidOn    string        `json:"paid_on"`
	Confirm   bool          `json:"confirm"`
}

func returnError(ctx context.Context, text string) error {
	return catalog.Invalid("returns", lang.Get(ctx, text))
}

func (p ReturnPolicy) Options(ctx context.Context, o Order, admin bool) []string {
	kinds := []string{"support"}
	if o.Status != "placed" || o.PaymentStatus == StatusRefunded {
		return kinds
	}
	if o.Unshipped() {
		if p.Cancel || admin {
			kinds = append(kinds, "cancel")
		}
		return kinds
	}
	if admin && o.PaymentStatus == "paid" {
		kinds = append(kinds, "refund")
	}
	kinds = append(kinds, "missing", "damaged")
	if o.FulfillmentStatus == StatusDelivered && (admin || p.Enabled && (p.Days == 0 || o.DeliveredAt == nil || !date.Now(ctx).After(o.DeliveredAt.AddDate(0, 0, p.Days)))) {
		kinds = append(kinds, "return")
	}
	return kinds
}

func (c ReturnCase) terminal() bool {
	return c.Stage == "closed" || c.Stage == "withdrawn" || c.Stage == "rejected"
}
func (c ReturnCase) incomplete() bool {
	if c.Physical {
		for _, l := range c.Items.V {
			if l.Received < l.Approved {
				return true
			}
		}
	}
	return false
}

// A line position is meaningful only in the immutable commercial revision it came from.
func ReturnAvailable(ctx context.Context, o Order) ([]int, error) {
	available := make([]int, len(o.Snapshot.V.Lines))
	for i, line := range o.Snapshot.V.Lines {
		available[i] = line.Quantity
	}
	cases, err := Returns.WhereEq("order_id", o.ID).WhereEq("revision", o.CommercialRevision).WhereIn("kind", []string{"return", "damaged", "missing", "refund"}).Get[ReturnCase](ctx)
	for _, c := range cases {
		if c.Stage == "rejected" || c.Stage == "withdrawn" {
			continue
		}
		for _, l := range c.Items.V {
			n := l.Approved
			if c.Stage == "new" || c.Stage == "waiting" {
				n = l.Requested
			}
			if l.Position >= 0 && l.Position < len(available) {
				available[l.Position] -= n
			}
		}
	}
	return available, err
}

// Allocate residual cents only once over consecutive partial returns.
func prorate(total int64, n, qty int) int64 {
	if qty <= 0 {
		return 0
	}
	return total/int64(qty)*int64(n) + total%int64(qty)*int64(n)/int64(qty)
}

func OpenReturn(ctx context.Context, orderID int64, admin *models.User, in ReturnInput, photo []byte) (int64, error) {
	var id int64
	err := operationlog.Transaction(ctx, func(ctx context.Context) error {
		if admin != nil {
			if _, err := adminaccess.LockActor(ctx, admin, adminaccess.ReturnsWrite); err != nil {
				return err
			}
		}
		o, err := Orders.LockForUpdate().Find[Order](ctx, orderID)
		if err != nil {
			return err
		}
		if in.Revision != o.CommercialRevision || len(in.Key) < 12 || len(in.Key) > 80 {
			return returnError(ctx, "Reload the order before continuing.")
		}
		id, err = Returns.WhereEq("order_id", o.ID).WhereEq("request_key", in.Key).Value[int64](ctx, "id")
		if err == nil && id > 0 {
			return nil
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		p, err := LoadReturnPolicy(ctx)
		if err != nil {
			return err
		}
		if !slices.Contains(p.Options(ctx, o, admin != nil), in.Kind) || len(photo) > 0 && !p.Photos || len(in.Message) > 4000 || len(in.Reason) > 500 || strings.TrimSpace(in.Reason) == "" {
			return returnError(ctx, "Check the request type, reason and attachments.")
		}
		if in.Kind == "cancel" {
			exists, err := Returns.WhereEq("order_id", o.ID).WhereEq("kind", "cancel").WhereIn("stage", []string{"new", "waiting", "approved", "refund", "pending", "review"}).Exists(ctx)
			if err != nil {
				return err
			}
			if exists {
				return returnError(ctx, "Cancellation already requested.")
			}
		}
		available, err := ReturnAvailable(ctx, o)
		if err != nil {
			return err
		}
		lines := []ReturnLine{}
		seen := map[int]bool{}
		for _, q := range in.Lines {
			i := q.Position
			if i < 0 || i >= len(available) || seen[i] || q.Quantity <= 0 || q.Quantity > available[i] || len(q.Reason) > 500 {
				return returnError(ctx, "Item or quantity unavailable for this request.")
			}
			seen[i] = true
			l := o.Snapshot.V.Lines[i]
			if l.Totals == nil {
				return returnError(ctx, "Missing item totals. Contact the store.")
			}
			lines = append(lines, ReturnLine{Gross: prorate(l.Gross, q.Quantity, l.Quantity), Tax: prorate(l.Tax, q.Quantity, l.Quantity), Discount: prorate(l.Discount, q.Quantity, l.Quantity), Position: i, Name: l.Name, Code: l.Code, Variant: mailVariant(l, "it"), Reason: q.Reason, Ordered: l.Quantity, Requested: q.Quantity, Managed: l.StockManaged, Personalized: l.Personalized})
			available[i] -= q.Quantity
		}
		if in.Kind == "cancel" || in.Kind == "support" {
			lines = []ReturnLine{}
		} else if in.Kind != "refund" && len(lines) == 0 {
			return returnError(ctx, "Select at least one item to return.")
		}
		if !p.Partial && admin == nil && in.Kind == "return" && slices.ContainsFunc(available, func(n int) bool { return n > 0 }) {
			return returnError(ctx, "Contact the store for a partial return.")
		}
		now := date.Now(ctx)
		values := db.Values{"order_id": o.ID, "revision": o.CommercialRevision, "request_key": in.Key, "kind": in.Kind, "reason": in.Reason, "created_at": now, "updated_at": now, "items": db.NewJSON(lines)}
		if admin != nil {
			values["admin_id"] = admin.ID
		}
		id, err = Returns.InsertGetID(ctx, values)
		if err != nil {
			return err
		}
		_, err = recordReturnEvent(ctx, o, id, admin, "open", "Richiesta aperta · "+in.Reason+"\n"+in.Message, false, photo)
		return err
	})
	return id, err
}

// Approval of an unpaid cancellation does not authorize a refund if payment arrives afterwards.
func reconsiderCancellation(ctx context.Context, o Order) error {
	cases, err := Returns.WhereEq("order_id", o.ID).WhereEq("kind", "cancel").WhereEq("stage", "approved").LockForUpdate().Get[ReturnCase](ctx)
	if err != nil {
		return err
	}
	for _, c := range cases {
		c.Stage = "new"
		if _, err := recordReturnEvent(ctx, o, c.ID, nil, "payment", "Pagamento ricevuto dopo l’autorizzazione. Rivaluta l’annullamento prima di rimborsare.", true, nil); err != nil {
			return err
		}
		if err := saveReturn(ctx, c, nil); err != nil {
			return err
		}
	}
	return nil
}

func ReturnPermission(action string) adminaccess.Permission {
	switch action {
	case "approve", "direct", "reject":
		return adminaccess.ReturnsApprove
	case "receive":
		return adminaccess.ReturnsReceive
	case "manual", "online":
		return adminaccess.PaymentsRefund
	case "recheck":
		return adminaccess.PaymentsManage
	default:
		return adminaccess.ReturnsWrite
	}
}

func ChangeReturn(ctx context.Context, orderID, id int64, admin *models.User, in ReturnChange, photo []byte) error {
	return operationlog.Transaction(ctx, func(ctx context.Context) error {
		var canApprove bool
		if admin == nil {
			if in.Action != "message" && in.Action != "withdraw" {
				return returnError(ctx, "Case action unavailable.")
			}
		} else {
			role, err := adminaccess.LockActor(ctx, admin, ReturnPermission(in.Action))
			if err != nil {
				return err
			}
			canApprove = role.Has(adminaccess.ReturnsApprove)
			if !role.Has(adminaccess.ReturnsRead) {
				return returnError(ctx, "Case access denied.")
			}
		}
		o, err := Orders.LockForUpdate().Find[Order](ctx, orderID)
		if err != nil {
			return err
		}
		c, err := Returns.WhereEq("order_id", orderID).LockForUpdate().Find[ReturnCase](ctx, id)
		if err != nil {
			return err
		}
		if c.Version != in.Version || c.terminal() {
			return returnError(ctx, "Case changed or closed. Reload the page.")
		}
		p, err := LoadReturnPolicy(ctx)
		if err != nil {
			return err
		}
		if len(in.Message) > 4000 || len(photo) > 0 && !p.Photos {
			return returnError(ctx, "Invalid message or attachment.")
		}
		waiting := c.Stage == "new" || c.Stage == "waiting"
		body := strings.TrimSpace(in.Message)
		prefix := ""
		switch in.Action {
		case "message", "note", "ask":
			if body == "" && len(photo) == 0 {
				return returnError(ctx, "Enter a case message.")
			}
			if in.Action == "ask" {
				if !waiting {
					return returnError(ctx, "Request already reviewed.")
				}
				c.Stage = "waiting"
			}
			if admin == nil && c.Stage == "waiting" {
				c.Stage = "new"
			}
		case "reject", "withdraw":
			if !waiting || in.Action == "reject" && body == "" {
				return returnError(ctx, "Give a reason for your decision.")
			}
			c.Stage = "rejected"
			prefix = "Richiesta rifiutata"
			if in.Action == "withdraw" {
				c.Stage = "withdrawn"
				prefix = "Richiesta ritirata"
			}
		case "close":
			if c.Kind != "support" && !canApprove {
				return auth.Allow(false)
			}
			if c.Stage == "pending" || c.Stage == "review" || c.incomplete() || body == "" || c.Kind == "cancel" && !waiting && o.Status != "cancelled" && o.Unshipped() {
				return returnError(ctx, "Finish pending actions and describe the resolution.")
			}
			c.Stage = "closed"
			prefix = "Pratica risolta"
		case "approve", "direct":
			if !waiting || o.Status != "placed" || o.CommercialRevision != c.Revision || c.Kind == "support" || c.Kind == "cancel" && !o.Unshipped() {
				return returnError(ctx, "This request can no longer be approved.")
			}
			if c.Kind == "cancel" && o.PaymentStatus == "pending" {
				c.Stage = "approved"
				prefix = "Annullamento autorizzato, in attesa di esecuzione sull’ordine"
				break
			}
			c.Physical = in.Action == "approve" && (c.Kind == "return" || c.Kind == "damaged")
			if c.Physical && o.FulfillmentStatus != StatusDelivered {
				return returnError(ctx, "Record delivery first.")
			}
			if len(in.Lines) != len(c.Items.V) {
				return returnError(ctx, "Check approved items.")
			}
			total := 0
			prefix = "Rimborso autorizzato senza rientro"
			if c.Physical {
				prefix = "Reso autorizzato"
			}
			for i, q := range in.Lines {
				l := &c.Items.V[i]
				if q.Position != l.Position || q.Quantity < 0 || q.Quantity > l.Requested {
					return returnError(ctx, "Invalid approved quantity.")
				}
				l.Approved = q.Quantity
				total += q.Quantity
				prefix += fmt.Sprintf("\n%s · %d di %d", l.Code, l.Approved, l.Requested)
			}
			if total == 0 && len(in.Lines) > 0 {
				return returnError(ctx, "Approve at least one unit.")
			}
			if err := priceReturn(ctx, o, &c); err != nil {
				return err
			}
			c.Stage = "refund"
			if c.Physical {
				c.Stage = "receiving"
				prefix += "\n" + p.Address + "\n" + p.Instructions + "\n" + p.Costs
			}
		case "receive":
			if !c.Physical || !c.incomplete() || c.Stage != "receiving" || o.CommercialRevision != c.Revision || o.FulfillmentStatus != StatusDelivered {
				return returnError(ctx, "Return receipt unavailable.")
			}
			if err := receiveReturn(ctx, o, &c, admin, in); err != nil {
				return err
			}
			return saveReturn(ctx, c, admin)
		case "manual", "online":
			return refundReturn(ctx, o, c, admin, in)
		case "recheck":
			return retryReturnRefund(ctx, o, c, admin, in)
		default:
			return returnError(ctx, "Return operation unavailable.")
		}
		if prefix != "" {
			body = strings.TrimSpace(prefix + "\n" + body)
		}
		if _, err := recordReturnEvent(ctx, o, id, admin, in.Action, body, in.Action == "note", photo); err != nil {
			return err
		}
		return saveReturn(ctx, c, admin)
	})
}

func saveReturn(ctx context.Context, c ReturnCase, admin *models.User) error {
	fields := db.Values{"stage": c.Stage, "items": c.Items, "physical": c.Physical, "version": db.Raw("version+1"), "updated_at": date.Now(ctx)}
	if admin != nil {
		fields["admin_id"] = admin.ID
	}
	_, err := Returns.WhereEq("id", c.ID).Update(ctx, fields)
	return err
}
