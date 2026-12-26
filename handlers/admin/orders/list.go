package orders

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/cookie"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/pagination"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/checkout"
	"app/support/regional"
)

const orderPageSizeCookie = "retepromo_admin_order_page_size"

var orderPageSizes = []int{10, 20, 25, 50, 100}
var orderTotalPattern = regexp.MustCompile(`^[0-9]{1,17}([.,][0-9]{1,2})?$`)

type orderFilters struct {
	mockupEnabled bool
	Mockup        string `json:"mockup"`
	Search        string `json:"q"`
	Reference     string `json:"reference"`
	Customer      string `json:"customer"`
	Date          string `json:"date"`
	Status        string `json:"status"`
	StatusID      string `json:"status_id"`
	Payment       string `json:"payment"`
	Fulfillment   string `json:"fulfillment"`
	Work          string `json:"work"`
	Total         string `json:"total"`
	Comparison    string `json:"total_op"`
	Sort          string `json:"sort"`
	Direction     string `json:"dir"`
	PerPage       string `json:"per_page"`
	totalCents    int64
	statusID      int64
	pageSize      int
}

type orderRow struct {
	OpenReturn         bool                          `json:"open_return"`
	PartRefund         bool                          `json:"part_refund"`
	CanRefund          bool                          `json:"can_refund"`
	CanCancelOnline    bool                          `json:"can_cancel_online"`
	RefundHold         bool                          `json:"refund_hold"`
	StatusRevision     int64                         `json:"status_revision"`
	CommercialRevision int64                         `json:"commercial_revision"`
	TrackingRevision   int64                         `json:"tracking_revision"`
	PaymentKind        string                        `json:"payment_kind"`
	PickupOrder        bool                          `json:"pickup_order"`
	MockupState        string                        `json:"mockup_state,omitempty"`
	ID                 int64                         `json:"id"`
	Reference          string                        `json:"reference"`
	CreatedAt          time.Time                     `json:"created_at"`
	CustomerName       string                        `json:"customer_name"`
	AccountType        string                        `json:"account_type"`
	CustomerEmail      string                        `json:"customer_email"`
	Status             string                        `json:"status"`
	DisplayStatus      db.JSON[checkout.OrderStatus] `json:"display_status"`
	PaymentStatus      string                        `json:"payment_status"`
	FulfillmentStatus  string                        `json:"fulfillment_status"`
	Currency           string                        `json:"currency"`
	GrossCents         int64                         `json:"gross_cents,string"`
}

const (
	orderArchiveName  = "coalesce(snapshot->>'name', '')"
	orderArchiveEmail = "coalesce(snapshot->>'email', '')"
)

var orderSorts = map[string][]string{
	"reference":   {"split_part(reference, '-', 2)::integer", "split_part(reference, '-', 3)::numeric"},
	"created":     {"created_at"},
	"customer":    {"lower(" + orderArchiveName + ")", "lower(" + orderArchiveEmail + ")"},
	"state":       {"(SELECT sort_order FROM shop_order_statuses WHERE id = shop_orders.display_status_id)"},
	"payment":     {"CASE WHEN payment_status = 'paid' THEN 1 WHEN payment_status = 'refunded' THEN 2 WHEN status = 'cancelled' OR gross_cents = 0 THEN 3 ELSE 0 END"},
	"fulfillment": {"CASE WHEN status = 'cancelled' THEN 4 WHEN fulfillment_status = 'pending' THEN 0 WHEN fulfillment_status = 'preparing' THEN 1 WHEN fulfillment_status = 'shipped' THEN 2 ELSE 3 END"},
	"total":       {"gross_cents"},
}

var orderComparisons = map[string]string{"eq": "=", "gt": ">", "lt": "<"}

func Index(r *web.Request) *web.Response {
	filters, err := r.Query[orderFilters]()
	if err != nil {
		return web.Fail(err)
	}
	savedSize := r.CookieValue(orderPageSizeCookie)
	settings, err := checkout.LoadSettings(db.Writer(r))
	if err != nil {
		return web.Fail(err)
	}
	filters.mockupEnabled = services.From(r).ConfiguratorViews() != nil && settings.MockupEnabled
	if !filters.mockupEnabled {
		filters.Mockup = ""
	}
	issues := filters.validate(r, savedSize)
	page := pagination.New([]orderRow{}, 0, r.Page(filters.pageSize))
	if len(issues) == 0 {
		page, err = readOrderArchive(r, filters, r.Page(filters.pageSize))
		if err != nil {
			return web.Fail(err)
		}
	}
	statuses := inertia.Lazy(func(ctx context.Context) ([]checkout.OrderStatus, error) {
		return checkout.StatusChoices(ctx, false)
	})
	response := inertia.Render("Admin/Orders/Index", inertia.Props{
		"orderRules": settings.OrderRules.V, "canOverride": settings.OrderRules.V.AllowOverride && adminaccess.Current(r).Owner(), "mockupEnabled": filters.mockupEnabled, "orders": page.Appends(filters.query()), "filters": filters, "filterIssues": issues,
		"pageSizes": orderPageSizes, "statuses": statuses, "csrfToken": r.Session().Token(),
	})
	if len(issues) > 0 {
		return response.WithStatus(http.StatusUnprocessableEntity)
	}
	if filters.PerPage != savedSize && r.URL.Query().Get("per_page") != "" {
		preference := cookie.New(orderPageSizeCookie, filters.PerPage, 180*24*time.Hour)
		preference.Path = "/admin/orders"
		response.WithCookie(preference)
	}
	return response
}

func (f *orderFilters) validate(ctx context.Context, savedSize string) validation.Errors {
	issues := validation.Errors{}
	catalog.CheckText(ctx, &issues, "q", f.Search, 40, false, false)
	catalog.CheckText(ctx, &issues, "reference", f.Reference, 120, false, false)
	catalog.CheckText(ctx, &issues, "customer", f.Customer, 120, false, false)
	f.Search, f.Reference, f.Customer = strings.TrimSpace(f.Search), strings.TrimSpace(f.Reference), strings.TrimSpace(f.Customer)
	if f.Date != "" {
		if day, err := time.Parse(time.DateOnly, f.Date); err != nil || day.Year() <= 0 {
			issues.Add("date", lang.Get(ctx, "Choose a valid date."))
		}
	}
	if f.Status != "" && f.Status != "placed" && f.Status != "cancelled" {
		issues.Add("status", lang.Get(ctx, "Choose a valid commercial status."))
	}
	if f.StatusID != "" {
		var err error
		f.statusID, err = strconv.ParseInt(f.StatusID, 10, 64)
		if err != nil || f.statusID < 1 {
			issues.Add("status_id", lang.Get(ctx, "Choose a valid visible status."))
		}
	}
	if f.Mockup != "" && !slices.Contains([]string{"none", "to_prepare", "awaiting_confirmation", "revision", "confirmed"}, f.Mockup) {
		issues.Add("mockup", lang.Get(ctx, "Choose a valid mockup status."))
	}
	if f.Payment != "" && !slices.Contains([]string{"pending", "paid", "refunded", "not_due"}, f.Payment) {
		issues.Add("payment", lang.Get(ctx, "Choose a valid payment status."))
	}
	if f.Fulfillment != "" && !slices.Contains([]string{"pending", "preparing", "shipped", "delivered", "unshipped"}, f.Fulfillment) {
		issues.Add("fulfillment", lang.Get(ctx, "Choose a valid fulfillment status."))
	}
	if f.Work != "" && f.Work != checkout.PaymentWork && f.Work != checkout.ShipmentWork {
		issues.Add("work", lang.Get(ctx, "Choose a valid work queue."))
	}
	if f.Comparison == "" {
		f.Comparison = "eq"
	}
	if _, ok := orderComparisons[f.Comparison]; !ok {
		issues.Add("total_op", lang.Get(ctx, "Choose a valid comparison for the total."))
	}
	f.Total = strings.TrimSpace(f.Total)
	if f.Total != "" {
		var ok bool
		f.totalCents, ok = parseOrderTotal(f.Total)
		if !ok {
			issues.Add("total", lang.Get(ctx, "Enter a valid amount with up to two decimals."))
		}
	}
	if f.Sort == "" {
		f.Sort = "created"
	}
	if _, ok := orderSorts[f.Sort]; !ok {
		issues.Add("sort", lang.Get(ctx, "Choose a valid sort column."))
		f.Sort = "created"
	}
	if f.Direction == "" {
		f.Direction = "desc"
	}
	if f.Direction != "asc" && f.Direction != "desc" {
		issues.Add("dir", lang.Get(ctx, "Choose a valid sort direction."))
		f.Direction = "desc"
	}
	size := f.PerPage
	if size == "" {
		size = savedSize
	}
	f.pageSize, _ = strconv.Atoi(size)
	if !slices.Contains(orderPageSizes, f.pageSize) {
		if f.PerPage != "" {
			issues.Add("per_page", lang.Get(ctx, "Choose an available number of orders per page."))
		}
		f.pageSize = 25
	}
	f.PerPage = strconv.Itoa(f.pageSize)
	return issues
}

func parseOrderTotal(input string) (int64, bool) {
	if !orderTotalPattern.MatchString(input) {
		return 0, false
	}
	units, decimals, _ := strings.Cut(strings.Replace(input, ",", ".", 1), ".")
	cents, err := strconv.ParseInt(units+(decimals + "00")[:2], 10, 64)
	return cents, err == nil
}

func (f orderFilters) query() url.Values {
	return url.Values{
		"q": {f.Search}, "reference": {f.Reference}, "customer": {f.Customer}, "date": {f.Date},
		"status": {f.Status}, "status_id": {f.StatusID}, "work": {f.Work}, "mockup": {f.Mockup}, "payment": {f.Payment}, "fulfillment": {f.Fulfillment},
		"total": {f.Total}, "total_op": {f.Comparison}, "sort": {f.Sort}, "dir": {f.Direction}, "per_page": {f.PerPage},
	}
}

func readOrderArchive(ctx context.Context, f orderFilters, page pagination.Page) (*pagination.Paginator[orderRow], error) {
	nested := db.From(ctx).InTransaction()
	return db.TransactionValue(ctx, func(ctx context.Context) (*pagination.Paginator[orderRow], error) {
		if !nested {
			if _, err := db.Exec(ctx, "SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY"); err != nil {
				return nil, err
			}
		}
		query := f.orders()
		if f.Date != "" {
			settings, err := regional.Load(ctx)
			if err != nil {
				return nil, err
			}
			query = query.WhereRaw(`created_at >= ((?::date::timestamp AT TIME ZONE ?) AT TIME ZONE 'UTC')
				AND created_at < (((?::date + 1)::timestamp AT TIME ZONE ?) AT TIME ZONE 'UTC')`,
				f.Date, settings.TimeZone, f.Date, settings.TimeZone)
		}
		total, err := query.Count(ctx)
		if err != nil {
			return nil, err
		}
		page.Number = min(max(1, page.Number), max(1, (total+page.Size-1)/page.Size))
		rows, err := f.pageRows(ctx, query, page)
		if err != nil {
			return nil, err
		}
		if err := paymentActions(ctx, rows); err != nil {
			return nil, err
		}
		return pagination.New(rows, total, page), nil
	})
}

// Orders placed while mockups were disabled have no proposal row.
const currentMockupState = "COALESCE((SELECT state FROM order_mockups WHERE order_id=shop_orders.id AND revision=shop_orders.commercial_revision), 'none')"

func (f orderFilters) orders() *db.Query {
	query := checkout.WorkOrders(checkout.Orders, f.Work)
	if f.Mockup != "" {
		query = query.WhereRaw(currentMockupState+" = ?", f.Mockup)
	}
	if f.Search != "" {
		query = checkout.OrderByReference(query, f.Search)
	}
	if f.Reference != "" {
		if id, err := strconv.ParseInt(f.Reference, 10, 64); err == nil && id > 0 {
			query = query.WhereEq("id", id)
		} else {
			query = query.WhereRaw("strpos(lower(reference), lower(?)) > 0", f.Reference)
		}
	}
	if f.Customer != "" {
		query = query.WhereRaw("(strpos(lower("+orderArchiveName+"), lower(?)) > 0 OR strpos(lower("+orderArchiveEmail+"), lower(?)) > 0)", f.Customer, f.Customer)
	}
	if f.Status != "" {
		query = query.WhereEq("status", f.Status)
	}
	if f.statusID > 0 {
		query = query.WhereEq("display_status_id", f.statusID)
	}
	switch f.Payment {
	case "pending":
		query = checkout.WorkOrders(query, checkout.PaymentWork)
	case "not_due":
		query = query.WhereEq("payment_status", "pending").WhereRaw("(status = 'cancelled' OR gross_cents = 0)")
	case "paid", "refunded":
		query = query.WhereEq("payment_status", f.Payment)
	}
	switch f.Fulfillment {
	case "":
	case "unshipped":
		query = query.WhereEq("status", "cancelled")
	default:
		query = query.WhereEq("status", "placed").WhereEq("fulfillment_status", f.Fulfillment)
	}
	if f.Total != "" {
		query = query.WhereRaw("gross_cents "+orderComparisons[f.Comparison]+" ?", f.totalCents)
	}
	return query
}

func (f orderFilters) pageRows(ctx context.Context, query *db.Query, page pagination.Page) ([]orderRow, error) {
	query = checkout.WithStatus(query.Select("id", "commercial_revision", "status_revision", "tracking_revision", "reference", "status", "payment_status", "fulfillment_status", "created_at", "gross_cents")).
		SelectRaw("coalesce(snapshot->'payment'->>'kind','') AS payment_kind").SelectRaw(orderArchiveName + " AS customer_name").SelectRaw(orderArchiveEmail + " AS customer_email").
		SelectRaw(`CASE WHEN customer_id IS NOT NULL THEN 'registered'
            WHEN guest_token IS NOT NULL THEN 'guest'
            ELSE 'unlinked' END AS account_type`)
	if adminaccess.Current(ctx).Has(adminaccess.ReturnsRead) {
		query = query.SelectRaw("EXISTS(SELECT 1 FROM shop_returns r WHERE r.order_id=shop_orders.id AND r.stage NOT IN ('closed','rejected','withdrawn')) AS open_return, payment_status='paid' AND EXISTS(SELECT 1 FROM shop_return_refunds f WHERE f.order_id=shop_orders.id AND f.state='succeeded') AS part_refund")
	}
	if f.mockupEnabled {
		query = query.SelectRaw(currentMockupState + " AS mockup_state")
	}
	for _, column := range orderSorts[f.Sort] {
		query = query.OrderByRaw(column + " " + f.Direction + " NULLS LAST")
	}
	return query.OrderByRaw("id " + f.Direction).Limit(page.Size).Offset(page.Offset()).Get[orderRow](ctx)
}

func paymentActions(ctx context.Context, rows []orderRow) error {
	byID := map[int64]*orderRow{}
	for i := range rows {
		row := &rows[i]
		if row.PaymentKind == checkout.OnlineCheckout && row.Status == "placed" && (row.FulfillmentStatus == "pending" || row.FulfillmentStatus == "preparing") {
			byID[row.ID] = row
		}
	}
	if len(byID) == 0 {
		return nil
	}
	type action struct {
		OrderID       int64
		ProviderID    string
		ProviderScope string
		Cancellable   bool
		Refundable    bool
		Held          bool
	}
	ids := make([]int64, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	actions, err := db.Table("shop_payment_attempts AS a").
		WhereIn("a.order_id", ids).Select("a.order_id", "a.provider_id", "a.provider_scope").
		SelectRaw(`a.cancel_requested_at IS NULL AS cancellable,
 NOT EXISTS(SELECT 1 FROM shop_payment_refunds f WHERE f.attempt_id=a.id
   AND (f.state <> 'failed' OR (f.return_refund_id IS NULL AND f.requested_at IS NOT NULL))) AS refundable,
 EXISTS(SELECT 1 FROM shop_payment_refunds f WHERE f.attempt_id=a.id AND f.state IN ('queued','pending','review')) AS held`).Get[action](ctx)
	if err != nil {
		return err
	}
	canRead := adminaccess.Current(ctx).Has(adminaccess.PaymentsRead)
	for _, a := range actions {
		row := byID[a.OrderID]
		row.RefundHold = a.Held
		row.CanCancelOnline = canRead && row.PaymentStatus == "pending" && a.Cancellable
		if canRead && row.PaymentStatus == "paid" && a.Refundable {
			gateway := services.From(ctx).PaymentGateways[a.ProviderID]
			row.CanRefund = gateway != nil && gateway.Scope() == a.ProviderScope
		}
	}
	return nil
}
