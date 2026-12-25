package services

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"go.laravel.com/db"

	"app/internal/shopmodules"
	"app/support/catalog"
	"app/support/catalogimport"
	"app/support/fiscal"
	"app/support/media"
)

type CentralCatalog struct {
	Upstream *CentralCatalog
	remote   *http.Client
	Client   *shopmodules.CentralClient
	Source   catalogimport.CentralSource
	Context  func(context.Context) context.Context
}

func (s *Services) CentralEnabled() bool {
	return s.Managed && s.ModuleCentral != nil && s.Central != nil && (s.CatalogAssigned == nil || s.CatalogAssigned())
}

func (c *CentralCatalog) Categories(ctx context.Context) ([]catalog.TemplateCategory, error) {
	if c == nil {
		return nil, shopmodules.ErrCentral
	}
	if c.Upstream != nil {
		return c.Upstream.Categories(ctx)
	}
	if c.remote != nil {
		var rows []catalog.TemplateCategory
		err := c.call(ctx, catalogRequest{Action: "categories"}, &rows)
		return rows, err
	}
	if c.Context == nil {
		return nil, shopmodules.ErrCentral
	}
	central, done := c.read(ctx)
	defer done()
	return catalog.CentralCategories(central)
}

func (c *CentralCatalog) Menu(ctx context.Context) ([]catalog.MenuItem, error) {
	if c == nil {
		return nil, shopmodules.ErrCentral
	}
	if c.Upstream != nil {
		return c.Upstream.Menu(ctx)
	}
	if c.remote != nil {
		var rows []catalog.MenuItem
		err := c.call(ctx, catalogRequest{Action: "menu"}, &rows)
		return rows, err
	}
	if c.Context == nil {
		return nil, shopmodules.ErrCentral
	}
	central, done := c.read(ctx)
	defer done()
	return catalog.MenuTemplate(central)
}

type CentralRow struct {
	BasisPoints int64  `json:"basis_points"`
	ID          int64  `json:"id"`
	Model       string `json:"model"`
	Name        string `json:"name"`
	PriceCents  int64  `json:"price_cents"`
	Brand       string `json:"brand"`
	Category    string `json:"category"`
	Thumbnail   string `json:"thumbnail"`
	HasOptions  bool   `json:"has_options"`
	Variants    int64  `json:"variants"`
	LocalID     int64  `json:"local_id"`
}

func (c *CentralCatalog) Thumbnail(ctx context.Context, id int64) ([]byte, error) {
	if c.Upstream != nil {
		return c.Upstream.Thumbnail(ctx, id)
	}
	if c.remote != nil {
		var image []byte
		err := c.call(ctx, catalogRequest{Action: "thumbnail", ID: id}, &image)
		return image, err
	}
	central, done := c.read(ctx)
	defer done()
	product := catalog.PublicProducts.WhereEq("id", id).WhereColumn("catalog_products.media_id", "=", "media_files.id")
	file, err := media.Images.WhereNull("trashed_at").WhereEq("purging", false).WhereExists(product).First[media.File](central)
	if err != nil {
		return nil, err
	}
	if !filepath.IsLocal(file.StorageKey) || filepath.Base(file.StorageKey) != file.StorageKey || file.StorageKey == "." {
		return nil, shopmodules.ErrCentral
	}
	return os.ReadFile(filepath.Join(c.Source.MediaRoot, file.Thumbnail()))
}

// Start from the central application scope without inheriting a tenant transaction or identity.
func (c *CentralCatalog) read(parent context.Context) (context.Context, func()) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	stop := context.AfterFunc(parent, cancel)
	return c.Context(ctx), func() { stop(); cancel() }
}

type CentralOffers struct {
	Items     []CentralRow
	More      bool
	Brands    []CentralBrand
	Currency  string
	PriceMode string
}

type CentralBrand struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func (s *Services) Offers(ctx context.Context, search, status string, brand, after int64, perPage int) (CentralOffers, error) {
	var page CentralOffers
	if !s.CentralEnabled() {
		return page, shopmodules.ErrCentral
	}
	if s.Central.remote != nil {
		err := s.Central.call(ctx, catalogRequest{Action: "offers", Search: search, Status: status, Brand: brand, After: after, PerPage: perPage}, &page)
		return page, err
	}
	// The shop and the central catalog use separate database connections.
	linkedIDs, err := db.Table("catalog_central_links").Where("central_id", ">", after).Pluck[int64](ctx, "central_id")
	if err != nil {
		return page, err
	}
	q := catalogRequest{Action: "offers", Linked: linkedIDs, Search: search, Status: status, Brand: brand, After: after, PerPage: perPage}
	if s.Central.Upstream != nil {
		err = s.Central.Upstream.call(ctx, q, &page)
	} else {
		page, err = s.Central.publicPage(ctx, q)
	}
	if err != nil || status == "pending" || len(page.Items) == 0 {
		return page, err
	}
	rows := page.Items
	ids := make([]int64, len(rows))
	byID := make(map[int64]*CentralRow, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
		byID[r.ID] = &rows[i]
	}
	links, err := db.Table("catalog_central_links").WhereIn("central_id", ids).SelectRaw("central_id AS id, product_id AS local_id").Get[CentralRow](ctx)
	if err != nil {
		return page, err
	}
	for _, link := range links {
		byID[link.ID].LocalID = link.LocalID
	}
	return page, nil
}

func (c *CentralCatalog) publicPage(ctx context.Context, req catalogRequest) (CentralOffers, error) {
	var page CentralOffers
	after, perPage, brand, search, status, linkedIDs := req.After, req.PerPage, req.Brand, req.Search, req.Status, req.Linked
	central, done := c.read(ctx)
	defer done()
	settings, err := fiscal.Load(central)
	if err != nil {
		return page, err
	}
	page.Currency, page.PriceMode = settings.Currency, settings.PriceMode
	page.Brands, err = catalog.ActiveBrands.
		WhereExists(catalog.PublicProducts.WhereColumn("catalog_products.brand_id", "=", "catalog_brands.id")).
		Select("id", "name").OrderByRaw("lower(name)").OrderBy("id").Get[CentralBrand](central)
	if err != nil {
		return page, err
	}
	q := catalog.PublicProducts.Where("id", ">", after)
	if status == "imported" {
		q = q.WhereRaw("id = ANY(?::bigint[])", linkedIDs)
	} else {
		q = q.WhereRaw("id NOT IN (SELECT unnest(?::bigint[]))", linkedIDs)
	}
	if brand > 0 {
		q = q.WhereEq("brand_id", brand)
	} else if brand == -1 {
		q = q.WhereNull("brand_id")
	}
	if search != "" {
		q = q.WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereContains("name", search).OrWhereGroup(func(q *db.Query) *db.Query {
				return q.WhereContains("model", search)
			})
		})
	}
	const hasOptions = "EXISTS (SELECT 1 FROM catalog_product_options o WHERE o.product_id = catalog_products.id)"
	rows, err := q.Select("id", "name", "model").
		SelectRaw(hasOptions + " AS has_options").
		SelectRaw("CASE WHEN " + hasOptions + " THEN (SELECT min(v.price_cents) FROM catalog_variants v WHERE v.product_id = catalog_products.id AND v.active) ELSE catalog_products.price_cents END AS price_cents").
		SelectRaw(`
 (SELECT r.basis_points FROM catalog_tax_classes c JOIN catalog_tax_rates r ON r.id=c.rate_id WHERE c.id=catalog_products.tax_class_id) AS basis_points,
 CASE WHEN media_id IS NOT NULL THEN '/admin/catalog/central/' || id || '/thumbnail' WHEN image_key LIKE 'https://%' THEN image_key ELSE '' END AS thumbnail,
 COALESCE((SELECT name FROM catalog_brands WHERE id=catalog_products.brand_id),'') AS brand,
 COALESCE((SELECT string_agg(c.name, ', ' ORDER BY lower(c.name),c.id) FROM catalog_product_categories pc JOIN catalog_categories c ON c.id=pc.category_id WHERE pc.product_id=catalog_products.id AND c.active),'') AS category,
 (SELECT count(*) FROM catalog_variants WHERE product_id=catalog_products.id AND active) AS variants`).OrderBy("id").Limit(perPage + 1).Get[CentralRow](central)
	if err != nil {
		return page, err
	}
	page.More = len(rows) > perPage
	if page.More {
		rows = rows[:perPage]
	}
	page.Items = rows
	if len(rows) == 0 {
		page.Items = []CentralRow{}
		return page, nil
	}
	for i, r := range rows {
		if !catalog.ValidImage(r.Thumbnail) {
			rows[i].Thumbnail = ""
		}
	}
	return page, nil
}

func (s *Services) Offer(ctx context.Context, id int64, markup int, sync *catalogimport.SyncOptions) (catalogimport.CentralProduct, error) {
	if !s.CentralEnabled() {
		return catalogimport.CentralProduct{}, shopmodules.ErrCentral
	}
	var p catalogimport.CentralProduct
	if s.Central.remote != nil {
		err := s.Central.call(ctx, catalogRequest{Action: "offer", ID: id, Markup: markup, Sync: sync}, &p)
		return p, err
	}
	var err error
	if s.Central.Upstream != nil {
		err = s.Central.fetch(ctx, id, sync, &p)
	} else if sync != nil {
		central, done := s.Central.read(ctx)
		defer done()
		p, err = s.Central.Source.ExportForSync(central, id, *sync)
	} else {
		central, done := s.Central.read(ctx)
		defer done()
		p, err = s.Central.Source.Export(central, id)
	}
	if err != nil || (sync != nil && !sync.Prices) {
		return p, err
	}
	fields := []*string{&p.Item.Price}
	for i := range p.Item.Variants {
		fields = append(fields, &p.Item.Variants[i].Price)
	}
	input := shopmodules.Pricing{Markup: markup}
	for _, field := range fields {
		cents, ok := catalog.PriceCents(*field)
		if !ok {
			return p, shopmodules.ErrCentral
		}
		input.Cents = append(input.Cents, cents)
	}
	amounts, err := s.ModuleCentral.Prices(ctx, input)
	if err != nil {
		return p, err
	}
	for i, v := range amounts {
		*fields[i] = fmt.Sprintf("%d.%02d", v/100, v%100)
	}
	return p, nil
}
