package dashboard

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/services"
	"app/support/adminaccess"
	"app/support/checkout"
	"app/support/media"
	"app/support/operations"
	"app/support/storecontent"
)

func Show(r *web.Request) *web.Response {
	actor := adminaccess.Current(r)
	props := inertia.Props{}
	if services.From(r).Network != nil && actor.Owner() {
		props["informationTemplates"] = inertia.Lazy(func(ctx context.Context) (int, error) {
			templates, err := storecontent.LatestTemplates(ctx)
			return len(templates), err
		})
	} else if services.From(r).Network == nil && actor.Has(adminaccess.PagesRead) {
		props["informationProgress"] = inertia.Lazy(func(ctx context.Context) (inertia.Props, error) {
			coverage, err := storecontent.Inspect(ctx)
			return inertia.Props{"ready": coverage.Ready, "total": len(coverage.Items), "required": coverage.Required, "review": coverage.Review}, err
		})
	}
	if actor.Has(adminaccess.OperationsRead) && services.From(r).Network == nil {
		props["purchaseCheck"] = inertia.Lazy(func(ctx context.Context) (operations.PurchaseSummary, error) {
			report, err := operations.LastPurchaseCheck(ctx, false)
			if err != nil {
				r.Report(err)
				return operations.PurchaseSummary{Status: "unknown", Stale: true}, nil
			}
			return report.PurchaseSummary, nil
		})
	}
	steps, err := services.LoadFirstSteps(r)
	if err != nil {
		return web.Fail(err)
	}
	if steps != nil && (!steps.Hidden || r.URL.Query().Get("first_steps") == "1") {
		props["setupProgress"] = inertia.Lazy(func(ctx context.Context) (progress, error) { return loadProgress(ctx, steps.DemoThrough) })
	}
	if services.From(r).Managed && (actor.Has(adminaccess.OverviewRead) || actor.Has(adminaccess.MediaRead)) {
		props["mediaSpace"] = inertia.Defer(func(ctx context.Context) (*media.Space, error) {
			space, err := media.MediaSpace(ctx)
			if err != nil {
				r.Report(err)
				return nil, nil
			}
			return space, nil
		})
	}
	if !actor.Has(adminaccess.OverviewRead) {
		return inertia.Render("Admin/Dashboard", props)
	}
	props["overview"] = inertia.Lazy(func(ctx context.Context) (overview, error) {
		return loadOverview(ctx, actor)
	})
	if !actor.Has(adminaccess.OrdersRead) {
		return inertia.Render("Admin/Dashboard", props)
	}
	filters := salesFilter{Period: "30d", Metric: "amount"}
	if err := r.QueryInto(&filters); err != nil {
		return web.Fail(err)
	}
	filters.Statuses = r.URL.Query()["status"]
	period, ok := salesPeriods[filters.Period]
	if !ok || (filters.Metric != "amount" && filters.Metric != "orders") {
		return web.Abort(400)
	}
	props["sales"] = inertia.Lazy(func(ctx context.Context) (salesHistory, error) {
		return loadSales(ctx, filters, period)
	})
	props["recentOrders"] = inertia.Lazy(recentOrders)
	return inertia.Render("Admin/Dashboard", props)
}

type overview struct {
	Orders            checkout.OrderCounts `json:"orders"`
	Customers         int64                `json:"customers"`
	RecentCustomers   int64                `json:"recent_customers"`
	Products          int64                `json:"products"`
	PublishedProducts int64                `json:"published_products"`
	PublishedPages    int64                `json:"published_pages"`
}

func loadOverview(ctx context.Context, actor adminaccess.Role) (overview, error) {
	query := db.Table("store_regional_settings").WhereEq("id", 1)
	customers, products, pages := actor.Has(adminaccess.CustomersRead), actor.Has(adminaccess.ProductsRead), actor.Has(adminaccess.PagesRead)
	if customers {
		query = query.SelectRaw("(SELECT count(*) FROM customers) AS customers").
			SelectRaw("(SELECT count(*) FROM customers WHERE created_at >= ?) AS recent_customers", date.Now(ctx).UTC().AddDate(0, 0, -30))
	}
	if products {
		query = query.SelectRaw("(SELECT count(*) FROM catalog_products) AS products").
			SelectRaw("(SELECT count(*) FROM catalog_products WHERE status = 'published') AS published_products")
	}
	if pages {
		query = query.SelectRaw("(SELECT count(*) FROM store_pages WHERE published) AS published_pages")
	}
	var result overview
	var err error
	if customers || products || pages {
		result, err = query.First[overview](ctx)
		if err != nil {
			return result, err
		}
	}
	if actor.Has(adminaccess.OrdersRead) {
		result.Orders, err = checkout.CountOrders(ctx)
	}
	return result, err
}

type recentOrder struct {
	ID            int64                         `json:"id"`
	Reference     string                        `json:"reference"`
	CustomerName  string                        `json:"customer_name"`
	Status        string                        `json:"status"`
	DisplayStatus db.JSON[checkout.OrderStatus] `json:"display_status"`
	PickupOrder   bool                          `json:"pickup_order"`
	Currency      string                        `json:"currency"`
	GrossCents    int64                         `json:"gross_cents,string"`
	CreatedAt     time.Time                     `json:"created_at"`
}

func recentOrders(ctx context.Context) ([]recentOrder, error) {
	return checkout.WithStatus(checkout.Orders.Select("id", "reference", "status", "gross_cents", "created_at")).
		SelectRaw("coalesce(snapshot->>'name', '') AS customer_name").
		WhereLe("created_at", date.Now(ctx).UTC()).
		OrderByDesc("created_at").OrderByDesc("id").Limit(6).Get[recentOrder](ctx)
}
