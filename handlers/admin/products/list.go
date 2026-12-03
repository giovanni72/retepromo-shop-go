package products

import (
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/support/catalog"
)

type filters struct {
	ID         int64  `json:"id"`
	Search     string `json:"q"`
	Status     string `json:"status"`
	Type       string `json:"type"`
	CategoryID int64  `json:"category_id"`
	BrandID    int64  `json:"brand_id"`
	Sort       string `json:"sort"`
	Direction  string `json:"direction"`
	PerPage    int    `json:"per_page"`
}

func (f *filters) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Search, rule.Max(120)),
		rule.Field(&f.Status, rule.In(models.CatalogDraft, models.CatalogPublished)),
		rule.Field(&f.Type, rule.In("simple", "variable")),
		rule.Field(&f.Direction, rule.In("asc", "desc")),
		rule.Field(&f.PerPage, rule.In(25, 50, 100)),
	)
}

type productRow struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	Model        string    `json:"model"`
	MediaID      *int64    `json:"media_id"`
	ImageKey     *string   `json:"image_key"`
	Category     *string   `json:"category"`
	Brand        *string   `json:"brand"`
	Status       string    `json:"status"`
	HasOptions   bool      `json:"has_options"`
	VariantCount int64     `json:"variant_count"`
	DisplayPrice *int64    `json:"display_price"`
	DisplayStock *int64    `json:"display_stock"`
	ManageStock  bool      `json:"manage_stock"`
	UpdatedAt    time.Time `json:"updated_at"`
}

var sortColumns = map[string]string{
	"id": "p.id", "name": "sort_name", "model": "p.model", "type": "has_options", "category": "category",
	"brand": "brand", "status": "p.status", "price": "display_price", "stock": "display_stock",
	"variants": "variant_count", "updated_at": "p.updated_at",
}

func Index(r *web.Request) *web.Response {
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}
	if _, ok := sortColumns[f.Sort]; !ok {
		f.Sort = "name"
	}
	if f.Direction == "" {
		f.Direction = "asc"
	}
	if f.PerPage == 0 {
		f.PerPage = 25
	}
	page, err := productList(f).Paginate[productRow](r, r.Page(f.PerPage))
	if err != nil {
		return web.Fail(err)
	}
	choices, err := catalog.Choices(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Catalog/Products", inertia.Props{
		"products": page.WithQueryString(), "filters": f, "references": choices,
	})
}

func productList(f filters) *db.Query {
	const hasOptions = "EXISTS (SELECT 1 FROM catalog_product_options a WHERE a.product_id = p.id)"
	const variantPrice = "(SELECT min(v.price_cents) FROM catalog_variants v WHERE v.product_id = p.id AND v.active)"
	const variantStock = "(SELECT sum(v.stock) FROM catalog_variants v WHERE v.product_id = p.id AND v.active)"
	query := db.Table("catalog_products AS p").
		LeftJoin("catalog_categories AS c", "c.id", "=", "p.category_id").
		LeftJoin("catalog_brands AS b", "b.id", "=", "p.brand_id").
		Select("p.id", "p.name", "p.model", "p.image_key", "p.media_id", "p.status", "p.manage_stock", "p.updated_at").
		SelectRaw("c.name AS category, b.name AS brand, lower(p.name) AS sort_name").
		SelectRaw(hasOptions + " AS has_options").
		SelectRaw("(SELECT count(*) FROM catalog_variants v WHERE v.product_id = p.id) AS variant_count").
		SelectRaw("CASE WHEN " + hasOptions + " THEN " + variantPrice + " ELSE p.price_cents END AS display_price").
		SelectRaw("CASE WHEN NOT p.manage_stock THEN NULL WHEN " + hasOptions + " THEN " + variantStock + " ELSE p.stock END AS display_stock")
	if f.ID > 0 {
		query = query.WhereEq("p.id", f.ID)
	}
	if search := strings.ToLower(strings.TrimSpace(f.Search)); search != "" {
		query = query.WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereRaw("strpos(lower(p.name), ?) > 0", search).
				OrWhereRaw("strpos(lower(p.model), ?) > 0", search).
				OrWhereRaw("EXISTS (SELECT 1 FROM catalog_variants v WHERE v.product_id = p.id AND strpos(lower(v.sku), ?) > 0)", search).
				OrWhereRaw("EXISTS (SELECT 1 FROM catalog_products_translations t WHERE t.entity_id = p.id AND strpos(lower(t.name), ?) > 0)", search)
		})
	}
	if f.CategoryID > 0 {
		query = query.WhereEq("p.category_id", f.CategoryID)
	}
	if f.BrandID > 0 {
		query = query.WhereEq("p.brand_id", f.BrandID)
	}
	if f.Status != "" {
		query = query.WhereEq("p.status", f.Status)
	}
	switch f.Type {
	case "simple":
		query = query.WhereRaw("NOT " + hasOptions)
	case "variable":
		query = query.WhereRaw(hasOptions)
	}
	column := sortColumns[f.Sort]
	if f.Direction == "desc" {
		query = query.OrderByRaw(column + " DESC NULLS LAST")
	} else {
		query = query.OrderBy(column)
	}
	return query.OrderBy("sort_name").OrderBy("p.id")
}
