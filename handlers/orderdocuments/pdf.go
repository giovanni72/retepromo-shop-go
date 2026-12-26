package orderdocuments

import (
	"app/internal/shopdoc"
	"app/models"
	texts "app/resources/translations"
	"app/support/checkout"
	"app/support/documents"
	"app/support/shoplocale"
	"fmt"

	"go.laravel.com/web"
	"strings"
)

type access int

const (
	Admin access = iota
	Account
	Guest
)

func (a access) Order(r *web.Request) (checkout.Order, error) {
	q := checkout.Orders
	switch a {
	case Admin:
		id, err := r.PathInt("order")
		if err != nil {
			return checkout.Order{}, err
		}
		return q.Find[checkout.Order](r, id)
	case Account:
		q = q.WhereEq("customer_id", models.CurrentCustomer(r).ID)
	case Guest:
		token, _ := r.Session().Value[string]("shop_guest_receipt")
		if token == "" {
			return checkout.Order{}, nil
		}
		q = q.WhereNull("customer_id").WhereEq("guest_token", token)
	default:
		return checkout.Order{}, nil
	}
	return checkout.OrderByReference(q, r.PathValue("order")).First[checkout.Order](r)
}

func (a access) PDF(r *web.Request) *web.Response {
	order, err := a.Order(r)
	if err != nil {
		return web.Fail(err)
	}
	if order.ID == 0 {
		return web.Abort(404)
	}
	rev := order.CommercialRevision
	snapshot := order.Snapshot.V
	if a == Admin && r.PathValue("revision") != "" {
		rev, err = r.PathInt("revision")
		if err != nil {
			return web.Fail(err)
		}
		history, err := checkout.CommercialHistory.WhereEq("order_id", order.ID).WhereEq("revision", rev).First[checkout.CommercialRevision](r)
		if err != nil {
			return web.Fail(err)
		}
		snapshot = history.Snapshot.V
	}
	if expected := r.URL.Query().Get("version"); expected != "" && expected != fmt.Sprint(rev) {
		return web.Abort(409)
	}
	for _, l := range snapshot.Lines {
		if l.Totals == nil {
			return web.Abort(409)
		}
	}
	code := snapshot.ConfirmedLocale
	if code == "" {
		code = snapshot.Locale
	}
	if shoplocale.Known(code) {
		languages, err := shoplocale.Load(r)
		if err != nil {
			return web.Fail(err)
		}
		phrases, err := texts.Load(r, code, "storefront")
		if err != nil {
			return web.Fail(err)
		}
		ctx := shoplocale.Recorded(r.Context(), languages, code)
		r = r.WithContext(texts.With(ctx, phrases))
	}
	d := documents.Lines(r, texts.Get(r, "Order"), snapshot.Currency, snapshot.Lines, snapshot.Totals)
	d.Reference = fmt.Sprintf("%s  ·  Rev. %d  ·  %s", order.Reference, rev, order.CreatedAt.Format("02/01/2006"))
	address := snapshot.Address
	recipient := strings.TrimSpace(address["recipient_first_name"] + " " + address["recipient_last_name"])
	if strings.EqualFold(recipient, snapshot.Name) {
		recipient = ""
	}
	delivery := strings.Join(strings.Fields(strings.Join([]string{address["shipping_company"], recipient, address["shipping_street"], address["shipping_number"], address["shipping_extra"], address["shipping_postal"], address["shipping_city"], address["shipping_region"], address["shipping_country"]}, " ")), " ")
	d.Recipient = snapshot.Name + " · " + snapshot.Email
	if delivery != "" {
		d.Recipient += " · " + delivery
	}
	for i, o := range []checkout.Option{snapshot.Shipping, snapshot.Payment} {
		label := texts.Get(r, "Shipping")
		if i == 1 {
			label = texts.Get(r, "Payment method")
		}
		name := o.Name
		if d.English && o.NameEN != "" {
			name = o.NameEN
		}
		d.Rows = append(d.Rows, shopdoc.Row{Name: label, Detail: name, Gross: o.Fee.Gross})
	}
	documents.AddCoupon(&d, snapshot.Coupon, snapshot.PriceMode)
	return documents.Download(r, d, "order.pdf")
}
