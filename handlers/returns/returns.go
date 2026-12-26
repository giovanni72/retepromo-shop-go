package returns

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/handlers/orderdocuments"
	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/checkout"
	"app/support/regional"
)

type access int

const (
	Admin access = iota
	Account
	Guest
)

func (a access) order(r *web.Request) (checkout.Order, error) {
	switch a {
	case Admin:
		return orderdocuments.Admin.Order(r)
	case Guest:
		return orderdocuments.Guest.Order(r)
	default:
		return orderdocuments.Account.Order(r)
	}
}
func (a access) actor(r *web.Request) *models.User {
	if a == Admin {
		return models.CurrentUser(r)
	}
	return nil
}

func (a access) Panel(ctx context.Context, o checkout.Order) (inertia.Props, error) {
	admin := a == Admin
	role := adminaccess.Current(ctx)
	if admin && !role.Has(adminaccess.ReturnsRead) {
		return nil, nil
	}
	p, err := checkout.LoadReturnPolicy(ctx)
	if err != nil {
		return nil, err
	}
	available, err := checkout.ReturnAvailable(ctx, o)
	if err != nil {
		return nil, err
	}
	cases, err := checkout.Returns.WhereEq("order_id", o.ID).OrderByDesc("id").Get[checkout.ReturnCase](ctx)
	if err != nil {
		return nil, err
	}
	ids := []int64{}
	for i, c := range cases {
		ids = append(ids, c.ID)
		if !admin {
			cases[i].AdminID = nil
		}
	}
	history, err := checkout.ReturnHistory(ctx, ids, admin)
	if err != nil {
		return nil, err
	}
	b, err := checkout.BalanceForReturn(ctx, o, checkout.ReturnCase{})
	if err != nil {
		return nil, err
	}
	b.Refunds = nil
	return inertia.Props{"cases": cases, "events": history, "available": available, "balance": b, "revision": o.CommercialRevision,
		"kinds": p.Options(ctx, o, admin), "reasons": strings.Split(p.Reasons, "\n"), "photos": p.Photos, "partial": admin || p.Partial,
		"canOpen": !admin || role.Has(adminaccess.ReturnsWrite)}, nil
}

func (a access) Store(r *web.Request) *web.Response {
	o, err := a.order(r)
	if err != nil {
		return web.Fail(err)
	}
	if o.ID == 0 {
		return web.Abort(404)
	}
	var form struct {
		checkout.ReturnInput
		Photo *web.Upload `json:"photo"`
	}
	if err = r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	photo, err := readPhoto(r, form.Photo)
	if err != nil {
		return web.Fail(err)
	}
	id, err := checkout.OpenReturn(r, o.ID, a.actor(r), form.ReturnInput, photo)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Case opened."))
	if a == Admin {
		return web.Redirect(fmt.Sprintf("/admin/returns/%d", id))
	}
	return web.Back()
}

func (a access) Update(r *web.Request) *web.Response {
	id, err := r.PathInt("return")
	if err != nil {
		return web.Fail(err)
	}
	var orderID int64
	if a == Admin {
		orderID, err = checkout.Returns.WhereEq("id", id).Value[int64](r, "order_id")
	} else {
		var o checkout.Order
		o, err = a.order(r)
		orderID = o.ID
	}
	if err != nil {
		return web.Fail(err)
	}
	if orderID == 0 {
		return web.Abort(404)
	}
	var form struct {
		checkout.ReturnChange
		Photo *web.Upload `json:"photo"`
	}
	if err = r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	photo, err := readPhoto(r, form.Photo)
	if err != nil {
		return web.Fail(err)
	}
	if err = checkout.ChangeReturn(r, orderID, id, a.actor(r), form.ReturnChange, photo); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Case updated."))
	if a == Admin {
		return web.Redirect(fmt.Sprintf("/admin/returns/%d", id))
	}
	return web.Back()
}

func readPhoto(ctx context.Context, f *web.Upload) ([]byte, error) {
	if f == nil {
		return nil, nil
	}
	invalid := catalog.Invalid("photo", lang.Get(ctx, "Select a JPEG or PNG up to 3 MB and 16 megapixels."))
	if f.Size <= 0 || f.Size > 3<<20 {
		return nil, invalid
	}
	src, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer src.Close()
	data, err := io.ReadAll(io.LimitReader(src, 3<<20+1))
	if err != nil || int64(len(data)) != f.Size {
		return nil, invalid
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format != "jpeg" && format != "png" || cfg.Width > 8192 || cfg.Height > 8192 || cfg.Width*cfg.Height > 16000000 {
		return nil, invalid
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, invalid
	}
	var out bytes.Buffer
	if err = jpeg.Encode(&out, decoded, &jpeg.Options{Quality: 85}); err != nil || out.Len() > 3<<20 {
		return nil, invalid
	}
	return out.Bytes(), nil
}

func (a access) Photo(r *web.Request) *web.Response {
	event, err := r.PathInt("event")
	if err != nil {
		return web.Fail(err)
	}
	q := checkout.ReturnEvents.WhereEq("id", event).WhereNotNull("photo")
	if a != Admin {
		o, err := a.order(r)
		if err != nil {
			return web.Fail(err)
		}
		if o.ID == 0 {
			return web.Abort(404)
		}
		q = q.WhereEq("internal", false).WhereIn("return_id", checkout.Returns.WhereEq("order_id", o.ID).Select("id"))
	}
	photo, err := q.Value[[]byte](r, "photo")
	if err != nil {
		return web.Fail(err)
	}
	if len(photo) == 0 {
		return web.Abort(404)
	}
	res := web.Text("")
	res.Body = photo
	return res.WithHeader("Content-Type", "image/jpeg").WithHeader("Cache-Control", "private, no-store").WithHeader("X-Content-Type-Options", "nosniff")
}

type row struct {
	checkout.ReturnCase
	Reference string `json:"reference"`
	Customer  string `json:"customer"`
	Email     string `json:"email"`
	Currency  string `json:"currency"`
	Guest     bool   `json:"guest"`
}

func Index(r *web.Request) *web.Response {
	f, err := r.Query[struct {
		Search string `json:"search"`
		Kind   string `json:"kind"`
		Stage  string `json:"stage"`
		From   string `json:"from"`
		Until  string `json:"until"`
		Method string `json:"method"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	q := checkout.Returns.Join("shop_orders as o", "o.id", "=", "shop_returns.order_id")
	if term := strings.TrimSpace(f.Search); term != "" {
		id, _ := strconv.ParseInt(strings.TrimPrefix(strings.ToUpper(term), "RES-"), 10, 64)
		q = q.WhereRaw("(shop_returns.id=? OR concat_ws(' ',o.reference,o.snapshot->>'name',o.snapshot->>'email',shop_returns.items::text) ILIKE ?)", id, "%"+term+"%")
	}
	if f.Kind != "" {
		q = q.WhereEq("shop_returns.kind", f.Kind)
	}
	if f.Method != "" {
		q = q.WhereRaw("(o.snapshot->'payment'->>'name' ILIKE ? OR EXISTS(SELECT 1 FROM shop_return_refunds f WHERE f.return_id=shop_returns.id AND f.method ILIKE ?))", "%"+f.Method+"%", "%"+f.Method+"%")
	}
	if f.From != "" || f.Until != "" {
		region, err := regional.Load(r)
		if err != nil {
			return web.Fail(err)
		}
		loc, err := time.LoadLocation(region.TimeZone)
		if err != nil {
			return web.Fail(err)
		}
		if d, err := time.ParseInLocation(time.DateOnly, f.From, loc); err == nil {
			q = q.Where("shop_returns.created_at", ">=", d.UTC())
		}
		if d, err := time.ParseInLocation(time.DateOnly, f.Until, loc); err == nil {
			q = q.Where("shop_returns.created_at", "<", d.AddDate(0, 0, 1).UTC())
		}
	}
	counts, err := checkout.Returns.Select("stage").SelectRaw("count(*) as total").GroupBy("stage").Get[struct {
		Stage string
		Total int
	}](r)
	if err != nil {
		return web.Fail(err)
	}
	totals := map[string]int{}
	for _, c := range counts {
		totals[c.Stage] = c.Total
	}
	if f.Stage != "" {
		q = q.WhereEq("stage", f.Stage)
	}
	page, err := q.Select("shop_returns.*", "o.reference").SelectRaw("coalesce(o.snapshot->>'name','') as customer,coalesce(o.snapshot->>'email','') as email,coalesce(o.snapshot->>'currency','EUR') as currency,o.guest_token IS NOT NULL as guest").OrderByDesc("shop_returns.updated_at").OrderByDesc("shop_returns.id").Paginate[row](r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Returns/Index", inertia.Props{"cases": page.Appends(url.Values{"search": {f.Search}, "kind": {f.Kind}, "stage": {f.Stage}, "method": {f.Method}, "from": {f.From}, "until": {f.Until}}), "filters": f, "counts": totals})
}

func Show(r *web.Request) *web.Response {
	id, err := r.PathInt("return")
	if err != nil {
		return web.Fail(err)
	}
	c, err := checkout.Returns.Find[checkout.ReturnCase](r, id)
	if err != nil {
		return web.Fail(err)
	}
	o, err := checkout.Orders.Find[checkout.Order](r, c.OrderID)
	if err != nil {
		return web.Fail(err)
	}
	history, err := checkout.ReturnHistory(r, []int64{id}, true)
	if err != nil {
		return web.Fail(err)
	}
	balance, err := checkout.BalanceForReturn(r, o, c)
	if err != nil {
		return web.Fail(err)
	}
	p, err := checkout.LoadReturnPolicy(r)
	if err != nil {
		return web.Fail(err)
	}
	role := adminaccess.Current(r)
	if !role.Has(adminaccess.PaymentsRead) {
		balance.Refunds = nil
	}
	var files []orderdocuments.File
	details := inertia.Props{}
	if role.Has(adminaccess.OrdersRead) {
		files, err = orderdocuments.Admin.List(r, o)
		if err != nil {
			return web.Fail(err)
		}
		if c.Revision == o.CommercialRevision {
			for _, item := range c.Items.V {
				if item.Position < 0 || item.Position >= len(o.Snapshot.V.Lines) {
					continue
				}
				line := o.Snapshot.V.Lines[item.Position]
				details[strconv.Itoa(item.Position)] = inertia.Props{"image": line.Image, "product_image": line.ProductImage, "prints": line.Prints}
			}
		}
	}
	return inertia.Render("Admin/Returns/Show", inertia.Props{"entry": c, "lineDetails": details, "events": history, "balance": balance, "photos": p.Photos, "documents": files,
		"order": inertia.Props{"reference": o.Reference, "currency": o.Snapshot.V.Currency, "customer": o.Snapshot.V.Name, "email": o.Snapshot.V.Email, "status": o.Status, "payment": o.PaymentStatus, "method": o.Snapshot.V.Payment.Name, "shipping": o.Snapshot.V.Shipping.Name, "phone": o.Snapshot.V.Address["phone"]}})
}
