package products

import (
	"context"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/cookie"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/pagination"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"golang.org/x/net/html"

	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/regional"
)

const productPageSizeCookie = "retepromo_admin_product_page_size"

var productPageSizes = []int{10, 20, 25, 50, 100, catalog.ProductBatchLimit}

type filters struct {
	Depleted           bool   `json:"depleted"`
	IncludeDescription bool   `json:"include_description"`
	Selection          string `json:"selection"`
	MissingCategory    bool   `json:"missing_category"`
	MissingImage       bool   `json:"missing_image"`
	selected           []int64
	ID                 int64  `json:"id"`
	Search             string `json:"q"`
	Model              string `json:"model"`
	Status             string `json:"status"`
	Type               string `json:"type"`
	CategoryID         int64  `json:"category_id"`
	BrandID            int64  `json:"brand_id"`
	PrintCodeID        int64  `json:"print_code_id"`
	Price              string `json:"price"`
	PriceOp            string `json:"price_op"`
	Stock              string `json:"stock"`
	StockOp            string `json:"stock_op"`
	Modified           string `json:"modified_date"`
	Sort               string `json:"sort"`
	Direction          string `json:"direction"`
	PerPage            int    `json:"per_page"`

	includePrintCode bool
	priceCents       int64
	stockCount       int64
}

func (f *filters) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Search, rule.Max(120)),
		rule.Field(&f.PrintCodeID, rule.Min(-1)),
		rule.Field(&f.Model, rule.Max(120)),
		rule.Field(&f.Status, rule.In(models.CatalogDraft, models.CatalogPublished)),
		rule.Field(&f.Type, rule.In("simple", "variable")),
		rule.Field(&f.Direction, rule.In("asc", "desc")),
		rule.Field(&f.PerPage, rule.In(10, 20, 25, 50, 100, catalog.ProductBatchLimit)),
	)
}

type productRow struct {
	Revision        int64      `json:"revision"`
	ID              int64      `json:"id"`
	Name            string     `json:"name"`
	Description     string     `json:"description"`
	DescriptionRich bool       `json:"-" db:"description_rich"`
	Model           string     `json:"model"`
	MediaID         *int64     `json:"media_id"`
	ImageKey        *string    `json:"image_key"`
	Category        *string    `json:"category"`
	Brand           *string    `json:"brand"`
	Status          string     `json:"status"`
	HasOptions      bool       `json:"has_options"`
	PrintCode       *string    `json:"print_code,omitempty"`
	PrintCodeName   *string    `json:"print_code_name,omitempty"`
	VariantCount    int64      `json:"variant_count"`
	DisplayPrice    *int64     `json:"display_price"`
	DisplayStock    *int64     `json:"display_stock"`
	ManageStock     bool       `json:"manage_stock"`
	UpdatedAt       *time.Time `json:"updated_at"`
}

var sortColumns = map[string]string{
	"id": "p.id", "name": "sort_name", "model": "lower(p.model)", "type": "has_options", "category": "category",
	"brand": "lower(b.name)", "status": "p.status", "price": "display_price", "stock": "display_stock",
	"variants": "variant_count", "updated_at": "updated_at", "image": "(p.media_id IS NOT NULL OR NULLIF(p.image_key, '') IS NOT NULL)",
}

var comparisons = map[string]string{"": "=", "eq": "=", "gt": ">", "lt": "<", "gte": ">=", "lte": "<="}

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
	if !f.parseComparisons() {
		return web.Abort(400)
	}
	saved := r.CookieValue(productPageSizeCookie)
	remember := f.PerPage != 0 && strconv.Itoa(f.PerPage) != saved
	if f.PerPage == 0 {
		f.PerPage, _ = strconv.Atoi(saved)
		if !slices.Contains(productPageSizes, f.PerPage) {
			f.PerPage = 20
		}
	}
	configurator := services.From(r).ConfiguratorReady(r)
	if !configurator {
		f.PrintCodeID = 0
	}
	columns, err := adminaccess.HiddenProductColumns(r, models.CurrentUser(r).ID, configurator)
	if err != nil {
		return web.Fail(err)
	}
	f.includePrintCode = configurator && !slices.Contains(columns, "print_code")
	page, err := readProductPage(r, f, r.Page(f.PerPage))
	if err != nil {
		return web.Fail(err)
	}
	choices := inertia.Lazy(func(ctx context.Context) (map[string][]catalog.Choice, error) {
		return productReferences(ctx, configurator)
	})
	response := inertia.Render("Admin/Catalog/Products", inertia.Props{
		"products": page.WithQueryString().Appends(url.Values{"per_page": {strconv.Itoa(f.PerPage)}}),
		"filters":  f, "references": choices, "hiddenColumns": columns, "pageSizes": productPageSizes,
	})
	if remember {
		preference := cookie.New(productPageSizeCookie, strconv.Itoa(f.PerPage), 180*24*time.Hour)
		preference.Path = "/admin/catalog/products"
		return response.WithCookie(preference)
	}
	return response
}

func productReferences(ctx context.Context, configurator bool) (map[string][]catalog.Choice, error) {
	choices, err := catalog.Choices(ctx)
	if err != nil || !configurator {
		return choices, err
	}
	choices["printCodes"], err = db.Select[catalog.Choice](ctx, `SELECT id, code || ' · ' || name AS name, active FROM print_codes ORDER BY code, id`)
	return choices, err
}

func (f *filters) parseComparisons() bool {
	if f.Selection != "" {
		ids := strings.Split(f.Selection, ",")
		if len(ids) > catalog.ProductBatchLimit {
			return false
		}
		f.selected = nil
		for _, raw := range ids {
			id, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || id <= 0 {
				return false
			}
			f.selected = append(f.selected, id)
		}
	}
	if comparisons[f.PriceOp] == "" || comparisons[f.StockOp] == "" ||
		strings.ContainsRune(f.Search, 0) || strings.ContainsRune(f.Model, 0) {
		return false
	}
	if f.Price != "" {
		price, ok := catalog.PriceCents(f.Price)
		if !ok {
			return false
		}
		f.priceCents = price
	}
	if f.Stock != "" {
		if len(f.Stock) > 19 || strings.Trim(f.Stock, "0123456789") != "" {
			return false
		}
		stock, err := strconv.ParseInt(f.Stock, 10, 64)
		if err != nil {
			return false
		}
		f.stockCount = stock
	}
	if f.Modified != "" {
		day, err := time.Parse(time.DateOnly, f.Modified)
		return err == nil && day.Year() > 0
	}
	return true
}

func filteredProducts(ctx context.Context, f filters) (*db.Query, error) {
	var zone string
	if f.Modified != "" {
		settings, err := regional.Load(ctx)
		if err != nil {
			return nil, err
		}
		zone = settings.TimeZone
	}
	return productScope(f, zone), nil
}

func readProductPage(ctx context.Context, f filters, page pagination.Page) (*pagination.Paginator[productRow], error) {
	nested := db.From(ctx).InTransaction()
	return db.TransactionValue(ctx, func(ctx context.Context) (*pagination.Paginator[productRow], error) {
		if !nested {
			if _, err := db.Exec(ctx, "SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY"); err != nil {
				return nil, err
			}
		}
		query, err := filteredProducts(ctx, f)
		if err != nil {
			return nil, err
		}
		total, err := query.Count(ctx)
		if err != nil {
			return nil, err
		}
		page.Number = min(max(1, page.Number), max(1, (total+page.Size-1)/page.Size))
		if total == 0 {
			return pagination.New([]productRow{}, 0, page), nil
		}
		rows, err := productList(query, f, total).Limit(page.Size).Offset(page.Offset()).Get[productRow](ctx)
		if err != nil {
			return nil, err
		}
		for i := range rows {
			if rows[i].DescriptionRich {
				rows[i].Description = descriptionText(rows[i].Description)
			}
			rows[i].Description = strings.TrimSpace(rows[i].Description)
		}
		return pagination.New(rows, total, page), nil
	})
}

// Keep block boundaries in the list without sending HTML to the table.
func descriptionText(body string) string {
	tokens := html.NewTokenizer(strings.NewReader(body))
	var text strings.Builder
	for {
		switch tokens.Next() {
		case html.TextToken:
			text.Write(tokens.Text())
		case html.StartTagToken, html.SelfClosingTagToken:
			tag, _ := tokens.TagName()
			switch string(tag) {
			case "p", "br", "li", "tr", "h2", "h3", "h4", "h5", "hr", "pre", "blockquote", "caption":
				text.WriteByte('\n')
			case "td", "th":
				text.WriteByte(' ')
			}
		case html.ErrorToken:
			return text.String()
		}
	}
}

func (f filters) filtered() bool {
	return f.Depleted || f.MissingCategory || f.MissingImage || f.Selection != "" || f.ID > 0 || f.Search != "" || f.Model != "" || f.CategoryID > 0 || f.BrandID > 0 || f.PrintCodeID != 0 ||
		f.Status != "" || f.Type != "" || f.Price != "" || f.Stock != "" || f.Modified != ""
}

const (
	missingImage = "p.media_id IS NULL AND coalesce(p.image_key,'')=''"
	hasOptions   = "EXISTS (SELECT 1 FROM catalog_product_options a WHERE a.product_id = p.id)"
	variantPrice = "(SELECT min(v.price_cents) FROM catalog_variants v WHERE v.product_id = p.id AND v.active)"
	variantStock = "(SELECT sum(v.stock) FROM catalog_variants v WHERE v.product_id = p.id AND v.active)"
	price        = "CASE WHEN " + hasOptions + " THEN " + variantPrice + " ELSE p.price_cents END"
	stock        = "CASE WHEN " + hasOptions + " THEN " + variantStock + " ELSE p.stock END"
	depleted     = "p.manage_stock AND coalesce((" + stock + "),0) <= 0"
	modified     = `coalesce((SELECT e.created_at FROM operation_events e
		WHERE e.area='catalog' AND e.resource IN ('catalog_products','catalog_products_translations') AND e.resource_key=p.id::text
		ORDER BY e.created_at DESC, e.id DESC LIMIT 1), p.updated_at)`
)

func productScope(f filters, zone string) *db.Query {
	model := strings.TrimSpace(f.Model)
	query := db.Table("catalog_products AS p").
		WhereEqIf(f.ID > 0, "p.id", f.ID).
		WhereContainsIf(model != "", "p.model", model).
		WhereEqIf(f.BrandID > 0, "p.brand_id", f.BrandID).
		WhereEqIf(f.Status != "", "p.status", f.Status)
	if len(f.selected) > 0 {
		query = query.WhereIn("p.id", f.selected)
	}
	if f.MissingCategory {
		query = query.WhereNotIn("p.id", catalog.ProductCategories.Select("product_id"))
	}
	if f.MissingImage {
		query = query.WhereRaw(missingImage)
	}
	if f.PrintCodeID != 0 {
		assignments := db.Table("product_print_codes").Select("product_id")
		if f.PrintCodeID == -1 {
			query = query.WhereNotIn("p.id", assignments)
		} else {
			query = query.WhereIn("p.id", assignments.WhereEq("code_id", f.PrintCodeID))
		}
	}
	if search := strings.TrimSpace(f.Search); search != "" {
		if f.IncludeDescription {
			query = query.WhereGroup(func(q *db.Query) *db.Query {
				return searchProducts(q, search).OrWhereRaw("strpos(lower(p.description), lower(?)) > 0", search)
			})
		} else {
			query = searchProducts(query, search)
		}
	}
	if f.Depleted {
		query = query.WhereRaw(depleted)
	}
	if f.Price != "" {
		query = query.WhereRaw("("+price+") "+comparisons[f.PriceOp]+" ?", f.priceCents)
	}
	if f.Stock != "" {
		query = query.WhereRaw("("+stock+") "+comparisons[f.StockOp]+" ?", f.stockCount)
	}
	if f.Modified != "" {
		query = query.WhereRaw("timezone(?, "+modified+" AT TIME ZONE 'UTC')::date = ?::date", zone, f.Modified)
	}
	if f.CategoryID > 0 {
		query = query.WhereIn("p.id", catalog.ProductCategories.WhereEq("category_id", f.CategoryID).Select("product_id"))
	}
	switch f.Type {
	case "simple":
		query = query.WhereRaw("NOT " + hasOptions)
	case "variable":
		query = query.WhereRaw(hasOptions)
	}
	return query
}

func productList(query *db.Query, f filters, total int) *db.Query {
	// A scalar lookup avoids building a hash of the entire options table for a small page.
	pageOptions := "COALESCE((SELECT true FROM catalog_product_options a WHERE a.product_id = p.id LIMIT 1), false)"
	if (!f.filtered() && total <= catalog.ProductBatchLimit) || f.Sort == "price" || f.Sort == "stock" || f.Sort == "type" {
		pageOptions = hasOptions
	}
	query = query.
		LeftJoin("catalog_brands AS b", "b.id", "=", "p.brand_id")
	stockValue := variantStock
	if f.Sort == "stock" && !f.filtered() {
		totals := db.Table("catalog_variants").WhereRaw("active").Select("product_id").
			SelectRaw("sum(stock) AS quantity").GroupBy("product_id")
		query = query.LeftJoinSub(totals, "totals", "totals.product_id", "=", "p.id")
		stockValue = "totals.quantity"
	}
	query = query.Select("p.id", "p.revision", "p.name", "p.description", "p.description_rich", "p.model", "p.image_key", "p.media_id", "p.status", "p.manage_stock").
		SelectRaw(modified + " AS updated_at").
		SelectRaw("(SELECT string_agg(c.name, ', ' ORDER BY lower(c.name),c.id) FROM catalog_product_categories pc JOIN catalog_categories c ON c.id=pc.category_id WHERE pc.product_id=p.id) AS category, b.name AS brand, lower(p.name) AS sort_name").
		SelectRaw(pageOptions + " AS has_options").
		SelectRaw("(SELECT count(*) FROM catalog_variants v WHERE v.product_id = p.id) AS variant_count").
		SelectRaw("CASE WHEN " + pageOptions + " THEN " + variantPrice + " ELSE p.price_cents END AS display_price").
		SelectRaw("CASE WHEN NOT p.manage_stock THEN NULL WHEN " + pageOptions + " THEN " + stockValue + " ELSE p.stock END AS display_stock")
	if f.includePrintCode {
		query = query.LeftJoin("product_print_codes AS assignment", "assignment.product_id", "=", "p.id").
			LeftJoin("print_codes AS pc", "pc.id", "=", "assignment.code_id").
			SelectRaw("pc.code AS print_code, pc.name AS print_code_name")
	}
	query = query.OrderByRaw(sortColumns[f.Sort] + " " + f.Direction + " NULLS LAST")
	return query.OrderBy("sort_name").OrderBy("p.id")
}

var searchTrigram = regexp.MustCompile(`[\pL\pN]{3}`)

func searchProducts(query *db.Query, search string) *db.Query {
	// Without a trigram, short-circuit on product matches before looking up SKUs.
	if !searchTrigram.MatchString(search) {
		return query.WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereRaw("strpos(lower(p.name), lower(?)) > 0", search).
				OrWhereRaw("strpos(lower(p.model), lower(?)) > 0", search).
				OrWhereRaw("strpos(p.slug, lower(?)) > 0", search).
				OrWhereRaw("EXISTS (SELECT 1 FROM catalog_variants v WHERE v.product_id = p.id AND strpos(lower(v.sku), lower(?)) > 0)", search).
				OrWhereRaw("EXISTS (SELECT 1 FROM catalog_products_translations t WHERE t.entity_id = p.id AND strpos(lower(t.name), lower(?)) > 0)", search)
		})
	}
	pattern := catalog.ContainsPattern(search)
	products := db.Table("catalog_products").Select("id").
		WhereContains("name", search).
		OrWhereRaw("lower(model) LIKE lower(?) ESCAPE '!'", pattern).
		OrWhereRaw("slug LIKE lower(?) ESCAPE '!'", pattern)
	translations := db.Table("catalog_products_translations").Select("entity_id").
		WhereContains("name", search)
	// Both partial SKU indexes apply in admin, including unpublished variants.
	variants := db.Table("catalog_variants").Select("product_id").
		WhereContains("sku", search)
	ids := products.Union(translations).Union(variants.WhereRaw("active")).Union(variants.WhereRaw("NOT active"))
	return query.WhereIn("p.id", ids)
}
