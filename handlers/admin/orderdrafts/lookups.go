package orderdrafts

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/support/catalog"
	"app/support/checkout"
)

type draftCustomer struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Email     string `json:"email"`
}

type draftItem struct {
	ProductID       int64  `json:"product_id"`
	VariantID       int64  `json:"variant_id"`
	Name            string `json:"name"`
	Code            string `json:"code"`
	MinimumQuantity int    `json:"minimum_quantity"`
	Packs           int    `json:"packs"`
	PriceCents      int64  `json:"price_cents"`
}

func Customers(r *web.Request) *web.Response {
	rows, err := searchCustomers(r, r.URL.Query().Get("q"))
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(rows)
}

func searchCustomers(ctx context.Context, term string) ([]draftCustomer, error) {
	search := searchPattern(term)
	if search == "" {
		return []draftCustomer{}, nil
	}
	return db.Table("customers").WhereEq("active", true).
		WhereRaw("(concat_ws(' ', first_name, last_name) ILIKE ? OR email ILIKE ?)", search, search).
		Select("id", "first_name", "last_name", "email").OrderBy("email").Limit(20).Get[draftCustomer](ctx)
}

func Customer(r *web.Request) *web.Response {
	id, err := r.PathInt("customer")
	if err != nil {
		return web.Fail(err)
	}
	details, err := checkout.LoadCustomerDetails(r, id)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(details)
}

func Items(r *web.Request) *web.Response {
	rows, err := searchItems(r, r.URL.Query().Get("q"))
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(rows)
}

func searchItems(ctx context.Context, term string) ([]draftItem, error) {
	search := searchPattern(term)
	if search == "" {
		return []draftItem{}, nil
	}
	available := catalog.PublicProducts.Select("id")
	products := db.Table("catalog_products AS p").WhereIn("p.id", available)
	simple := products.WhereRaw("(p.name ILIKE ? OR p.model ILIKE ?)", search, search).
		WhereNotExists(db.Table("catalog_product_options AS o").WhereColumn("o.product_id", "=", "p.id")).
		SelectRaw("p.id AS product_id, 0::bigint AS variant_id, p.name, p.model AS code, p.minimum_quantity, p.packs, p.price_cents")
	variable := products.Join("catalog_variants AS v", "v.product_id", "=", "p.id").WhereEq("v.active", true).
		WhereRaw("(p.name ILIKE ? OR p.model ILIKE ? OR v.sku ILIKE ?)", search, search, search).
		SelectRaw("p.id AS product_id, v.id AS variant_id, p.name, v.sku AS code, p.minimum_quantity, p.packs, v.price_cents")
	return db.TableSub(simple.UnionAll(variable), "sellable").OrderBy("name").OrderBy("code").Limit(24).Get[draftItem](ctx)
}

func searchPattern(term string) string {
	term = strings.TrimSpace(term)
	if size := len([]rune(term)); size < 2 || size > 100 {
		return ""
	}
	term = strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_").Replace(term)
	return "%" + term + "%"
}
