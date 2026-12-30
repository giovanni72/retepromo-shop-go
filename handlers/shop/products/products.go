package products

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"io/fs"

	"go.laravel.com/db"
	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"app/internal/shopmodules"
	"app/models"
	"app/services"
	"app/support/cart"
	"app/support/catalog"
	"app/support/fiscal"
	"app/support/homepage"
	"app/support/media"
	"app/support/shoplocale"
	"app/support/storecontent"
	"app/support/storefront"
)

var published = catalog.PublicProducts

type product struct {
	FromQuantity int   `json:"from_quantity,omitempty" db:"-"`
	SaleRange    bool  `json:"sale_range" db:"-"`
	OriginalNet  int64 `json:"original_net" db:"-"`
	Original     int64 `json:"original" db:"-"`
	SaleBP       int64 `json:"sale_bp" db:"-"`
	BestSeller   bool  `json:"best_seller" db:"best_seller"`
	Promo        bool  `json:"promo"`

	DescriptionRich bool `json:"description_rich" db:"description_rich"`

	BrandID         *int64        `json:"-" db:"brand_id"`
	RelatedMode     string        `json:"-" db:"related_mode"`
	ID              int64         `json:"id"`
	Slug            string        `json:"slug"`
	Name            string        `json:"name"`
	Model           string        `json:"model"`
	Description     string        `json:"description"`
	Image           string        `json:"image"`
	PriceCents      int64         `json:"-"`
	TaxClassID      int64         `json:"-" db:"tax_class_id"`
	Totals          fiscal.Totals `json:"totals" db:"-"`
	Stock           int           `json:"-"`
	ManageStock     bool          `json:"-"`
	MinimumQuantity int           `json:"-"`
	Packs           int           `json:"-"`
	Available       bool          `json:"available" db:"-"`
	SEOTitle        string        `json:"seo_title"`
	SEODescription  string        `json:"seo_description"`
}

type variant struct {
	OriginalNet int64            `json:"original_net" db:"-"`
	Original    int64            `json:"original" db:"-"`
	SaleBP      int64            `json:"sale_bp" db:"-"`
	ID          int64            `json:"id"`
	SKU         string           `json:"sku"`
	ValueIDs    db.JSON[[]int64] `json:"value_ids" db:"value_ids"`
	Image       string           `json:"image"`
	PriceCents  int64            `json:"-"`
	Totals      fiscal.Totals    `json:"totals" db:"-"`
	Stock       int              `json:"-"`
	Available   bool             `json:"available" db:"-"`
}

type publicAxis struct {
	ID          int64                 `json:"id"`
	Name        string                `json:"name"`
	Kind        string                `json:"kind"`
	Position    int                   `json:"position"`
	ColorPhotos map[int64]string      `json:"colorPhotos,omitempty" db:"-"`
	Values      []catalog.OptionValue `json:"values" db:"-"`
}

func (p product) available(stock int) bool {
	if !p.ManageStock {
		stock = catalog.MaxQuantity
	}
	firstQuantity := catalog.FirstQuantity(p.MinimumQuantity, p.Packs)
	return stock >= firstQuantity
}

func (p product) quantityLimits(variants []variant, inCart map[int64]int) map[int64]int {
	if !p.ManageStock {
		return nil
	}
	limits := make(map[int64]int, len(variants))
	setLimit := func(id int64, stock int) {
		limits[id] = catalog.QuantityLimit(stock, inCart[id], p.MinimumQuantity, p.Packs)
	}
	if len(variants) == 0 {
		setLimit(0, p.Stock)
	}
	for _, v := range variants {
		setLimit(v.ID, v.Stock)
	}
	return limits
}

func Show(r *web.Request) *web.Response      { return show(r, false) }
func Configure(r *web.Request) *web.Response { return show(r, true) }
func show(r *web.Request, native bool) *web.Response {
	var filter selectionQuery
	if err := r.QueryInto(&filter); err != nil {
		return web.Fail(err)
	}
	if filter.Country != "" && !fiscal.ValidCountry(filter.Country) {
		return web.Abort(400)
	}
	if filter.Value1 < 0 || filter.Value2 < 0 || filter.Value3 < 0 ||
		(filter.Quantity != nil && (*filter.Quantity < 1 || *filter.Quantity > catalog.MaxQuantity)) {
		return web.Abort(400)
	}
	slug := r.PathValue("slug")
	query := published
	if native {
		query = query.WhereEq("slug", slug)
	} else {
		query = query.WhereRaw("(slug=? OR id IN (SELECT product_id FROM product_local_slugs WHERE slug=?))", slug, slug)
	}
	item, err := query.Select("best_seller", "promo", "id", "slug", "name", "model", "description", "description_rich", "price_cents", "tax_class_id", "stock", "manage_stock", "minimum_quantity", "packs", "brand_id", "related_mode", "seo_title", "seo_description").SelectRaw(storefront.ImageColumn).First[product](r)
	if err != nil {
		if !native {
			return storefront.MissingSlug(r, "products", err)
		}
		return web.Fail(err)
	}
	locale := storefront.Locale(r)
	var editions storefront.Editions
	if !native {
		rules, e := storefront.IndexEditions(r, "products", []string{item.Slug})
		if e != nil {
			return web.Fail(e)
		}
		editions = rules[item.Slug]
		dest := editions.Path(locale, "/products/"+item.Slug)
		if dest != "/products/"+slug {
			if r.URL.RawQuery != "" {
				dest += "?" + r.URL.RawQuery
			}
			return web.Redirect(shoplocale.For(r).Path(locale, dest)).WithStatus(301).WithHeader("Cache-Control", "no-store")
		}
	}
	var fallback storefront.Metadata
	if locale != "it" || shoplocale.For(r).Primary != "it" {
		fallback, err = translateProduct(r, &item, locale != "it")
		if err != nil {
			return web.Fail(err)
		}
	}
	if item.DescriptionRich {
		item.Description, err = storecontent.SanitizeHTML(item.Description)
		if err != nil {
			return web.Fail(err)
		}
	}
	var brand *catalog.PublicBrand
	if item.BrandID != nil {
		brand, err = catalog.ReadPublicBrand(r, catalog.ActiveBrands.WhereEq("id", *item.BrandID), locale)
		if err != nil {
			return web.Fail(err)
		}
	}
	photos, err := db.Table("catalog_product_images").WhereEq("product_id", item.ID).SelectRaw(storefront.ImageColumn).OrderBy("position").Get[string](r)
	if err != nil {
		return web.Fail(err)
	}
	english := locale == "en"
	axes, err := productAxes(r, item.ID, english)
	if err != nil {
		return web.Fail(err)
	}
	variants := []variant{}
	if len(axes) > 0 {
		variants, err = db.Table("catalog_variants").WhereEq("product_id", item.ID).WhereEq("active", true).
			Select("id", "sku", "value_ids", "stock", "price_cents").SelectRaw(storefront.ImageColumn).OrderBy("sku").Get[variant](r)
		if err != nil {
			return web.Fail(err)
		}
	}
	values, selected := selectedValues(variants, axes, [3]int64{filter.Value1, filter.Value2, filter.Value3})
	urls := make([]string, 0, len(photos)+len(variants)+1)
	urls = append(urls, item.Image)
	urls = append(urls, photos...)
	for _, v := range variants {
		urls = append(urls, v.Image)
	}
	photoKeys := productPhotoKeys(urls)
	tariff, err := fiscal.Resolve(r, item.TaxClassID, filter.Country)
	if err != nil {
		return web.Fail(err)
	}
	countries, err := fiscal.Destinations(r, item.TaxClassID)
	if err != nil {
		return web.Fail(err)
	}
	settings, err := fiscal.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	promos, err := catalog.ActivePromotions(r, []int64{item.ID})
	if err != nil {
		return web.Fail(err)
	}
	promo := promos[item.ID]
	item.SaleRange = promo.PromotionMode == "variant"
	if len(axes) == 0 {
		item.OriginalNet = tariff.Line(item.PriceCents, 1).Net
		item.Original = tariff.Line(item.PriceCents, 1).Gross
		special := promo.Price(item.PriceCents, 0)
		item.SaleBP = promo.Badge(item.PriceCents, special)
		item.Totals = tariff.Line(special, 1)
		item.Available = item.available(item.Stock)
	}
	for i := range variants {
		v := &variants[i]
		special := promo.Price(v.PriceCents, v.ID)
		v.OriginalNet = tariff.Line(v.PriceCents, 1).Net
		v.Original = tariff.Line(v.PriceCents, 1).Gross
		v.SaleBP = promo.Badge(v.PriceCents, special)
		v.Totals = tariff.Line(special, 1)
		v.Available = item.available(v.Stock)
		item.Available = item.Available || v.Available
	}
	first := true
	for _, v := range variants {
		if item.Available && !v.Available {
			continue
		}
		if !first && v.SaleBP != item.SaleBP {
			item.SaleRange = true
		}
		item.SaleBP = max(item.SaleBP, v.SaleBP)
		if first || v.Totals.Gross < item.Totals.Gross {
			item.OriginalNet = v.OriginalNet
			item.Original = v.Original
			item.Totals = v.Totals
		}
		first = false
	}
	if err := axisValues(r, item.ID, english, axes, variants); err != nil {
		return web.Fail(err)
	}
	photos = appendColorPhotos(photos, axes, variants)
	if !allowedPhoto(filter.Photo, photoKeys, photos, item.Image, variants, values) {
		return web.Abort(404)
	}
	specifications, err := catalog.Specifications(r, item.ID)
	if err != nil {
		return web.Fail(err)
	}
	owner := cart.RequestOwner(r)
	group, err := owner.QuantitySchedule(r)
	if err != nil {
		return web.Fail(err)
	}
	related := []storefront.Card{}
	query, err = catalog.PublicRelated(r, models.CatalogProduct{ID: item.ID, BrandID: item.BrandID, RelatedMode: item.RelatedMode})
	if err != nil {
		return web.Fail(err)
	}
	if query != nil {
		related, err = storefront.Cards(r, query).Get[storefront.Card](r)
		if err != nil {
			return web.Fail(err)
		}
		if err := storefront.PrepareCards(r, related, tariff.Country, group.Tiers); err != nil {
			return web.Fail(err)
		}
	}
	presentations, err := media.Presentations(r, urls)
	if err != nil {
		return web.Fail(err)
	}
	firstQuantity := catalog.FirstQuantity(item.MinimumQuantity, item.Packs)
	quantity := firstQuantity
	if filter.Quantity != nil {
		quantity = *filter.Quantity
	}
	var inCart map[int64]int
	if item.ManageStock {
		_, inCart, err = owner.ConfigurationCapacity(r, item.ID)
		if err != nil && !errors.Is(err, cart.ErrMergeLimit) {
			return web.Fail(err)
		}
	}
	limits := item.quantityLimits(variants, inCart)
	if group.QuantityMarkup {
		existing, err := owner.QuantityForPreview(r, group, item.ID)
		if err != nil {
			return web.Fail(err)
		}
		if err := item.applyMarkup(r, variants, group, promo, tariff, existing, limits); err != nil {
			return web.Fail(err)
		}
	}
	var preview *unitPreview
	if len(axes) == 0 || selected != nil {
		var variantID int64
		unit := item.PriceCents
		if selected != nil {
			variantID, unit = selected.ID, selected.PriceCents
		}
		if limit := limits[variantID]; limit > 0 {
			quantity = min(quantity, limit)
		}
		totals, err := owner.PreviewUnit(r, group, item.ID, quantity, unit, variantID, promo, tariff)
		if err != nil {
			return web.Fail(err)
		}
		if totals != nil {
			preview = &unitPreview{VariantID: variantID, Country: tariff.Country, Quantity: quantity, Totals: *totals}
		}
	}
	configurator, err := quoteExamples(r, promo, item, variants, tariff, owner, group, inCart)
	if err != nil {
		return web.Fail(err)
	}
	var extension, views *shopmodules.Extension
	if configurator != nil {
		views = services.From(r).ConfiguratorViews()
	}
	if len(variants) > 0 {
		extension = services.From(r).ProductExtension(r)
	}
	brandName := ""
	if brand != nil {
		brandName = brand.Name
	}
	meta, err := storefront.SEO(r, "products", item.Slug, item.Name, brandName, storefront.Metadata{Title: item.SEOTitle, Description: item.SEODescription})
	if err != nil {
		return web.Fail(err)
	}
	item.SEOTitle = cmp.Or(meta.Title, fallback.Title)
	item.SEODescription = cmp.Or(meta.Description, fallback.Description)
	if native {
		head.Merge(r, head.Head{Title: cmp.Or(item.SEOTitle, item.Name), TitleTemplate: "%s", Description: item.SEODescription})
	} else {
		productHead(r, editions, item, brandName, variants, photos, settings.Currency, settings.PriceDisplay, models.CurrentCustomer(r) == nil && len(inCart) == 0 && tariff.Country == settings.Country && !group.QuantityMarkup && len(group.Tiers) == 0)
	}
	props := inertia.Props{"product": item, "brand": brand, "gallery": photos, "photoSizes": presentations, "photoKeys": photoKeys,
		"axes": axes, "variants": variants, "selection": detailSelection{Values: values, Photo: filter.Photo, Quantity: quantity}, "unitPreview": preview,
		"quantityLimits": limits, "quantityPricing": len(group.Tiers) > 0, "configurator": configurator, "productExtension": extension, "configuratorViews": views,
		"tariff": tariff, "taxCountries": countries, "defaultTaxCountry": settings.Country, "specifications": specifications, "related": related,
		"minimumQuantity": item.MinimumQuantity, "firstQuantity": firstQuantity, "packs": item.Packs, "publicOrigin": storefront.Origin(r),
		"csrfToken": r.Session().Token()}
	render := func(fragment map[string]string) *web.Response {
		if len(fragment) > 0 {
			props["nativeQuote"] = fragment
		}
		response := inertia.Render("Shop/Products/Show", props).WithHeader("Cache-Control", "private, no-store")
		if editions[locale].Excluded {
			response.WithHeader("X-Robots-Tag", storefront.NoIndex)
		}
		return response
	}
	if views != nil && configurator.Native && (native || r.Header.Get("X-Inertia") == "") {
		return nativeQuote(r, item, axes, variants, limits, tariff, configurator, selected, quantity, views.Digest, settings.PriceDisplay, render)
	}
	if native {
		return web.Abort(404)
	}
	return render(nil)
}

func translateProduct(r *web.Request, item *product, preferEnglish bool) (storefront.Metadata, error) {
	code := storefront.Locale(r)
	if !preferEnglish {
		code = shoplocale.For(r).Primary
	}
	english, err := db.Table("catalog_products_translations").WhereEq("entity_id", item.ID).WhereEq("locale", code).First[catalog.Translation](r)
	if errors.Is(err, sql.ErrNoRows) {
		english = catalog.Translation{}
	} else if err != nil {
		return storefront.Metadata{}, err
	}
	if english.Name != "" && (preferEnglish || item.Name == "") {
		item.Name = english.Name
	}
	if english.Description != "" && (preferEnglish || item.Description == "") {
		item.Description = english.Description
		item.DescriptionRich = english.DescriptionRich != nil && *english.DescriptionRich
	}
	if preferEnglish {
		item.SEOTitle, english.SEOTitle = english.SEOTitle, item.SEOTitle
		item.SEODescription, english.SEODescription = english.SEODescription, item.SEODescription
	}
	return storefront.Metadata{Title: english.SEOTitle, Description: english.SEODescription}, nil
}

func Image(r *web.Request) *web.Response {
	id, err := r.PathInt("file")
	if err != nil {
		return web.Fail(err)
	}
	size := r.PathValue("size")
	if !media.ValidProfile(size) {
		return web.Abort(404)
	}
	productIDs := published.Select("id")
	visible := published.Select("media_id").WhereEq("media_id", id).
		UnionAll(db.Table("catalog_product_images").Select("media_id").WhereEq("media_id", id).WhereIn("product_id", productIDs)).
		UnionAll(db.Table("catalog_variants").Select("media_id").WhereEq("media_id", id).WhereEq("active", true).WhereIn("product_id", productIDs))
	visible = visible.UnionAll(storecontent.Banners.Select("media_id").WhereEq("active", true).WhereEq("media_id", id)).
		UnionAll(homepage.PublicMedia(r, id)).
		UnionAll(storecontent.ActivePopups(r).Select("media_id").WhereEq("media_id", id)).
		UnionAll(catalog.ActiveBrands.Select("logo_media_id AS media_id").WhereEq("logo_media_id", id)).
		UnionAll(storecontent.IdentityTable.Select("logo_media_id AS media_id").WhereEq("logo_media_id", id)).
		UnionAll(storecontent.IdentityTable.Select("favicon_media_id AS media_id").WhereEq("favicon_media_id", id)).
		UnionAll(media.PageImages.Select("media_id").WhereEq("media_id", id).
			WhereIn("page_id", storecontent.Pages.WhereEq("published", true).Select("id")))
	file, err := media.Images.WhereNull("trashed_at").WhereEq("purging", false).WhereIn("id", visible).Find[media.File](r, id)
	if err != nil {
		return web.Fail(err)
	}
	path, kind, etag, err := file.Representation(r, size)
	if errors.Is(err, fs.ErrNotExist) {
		return web.Abort(404)
	}
	if err != nil {
		return web.Fail(err)
	}
	cache := "public, max-age=0, must-revalidate"
	if size == "original" || size == "thumbnail" {
		cache = "no-cache"
	}
	return web.DiskFile(storage.Use(media.Disk), path).WithHeader("Content-Type", kind).
		WithHeader("ETag", etag).WithHeader("Cache-Control", cache)
}

func attachSwatches(ctx context.Context, productID int64, axes []publicAxis) error {
	swatches, err := catalog.ProductSwatches(ctx, productID)
	if err != nil {
		return err
	}
	for _, axis := range axes {
		if axis.Kind != catalog.OptionColor {
			continue
		}
		for i := range axis.Values {
			axis.Values[i].Swatch = swatches[axis.Values[i].ID]
		}
	}
	return nil
}

func productAxes(ctx context.Context, productID int64, english bool) ([]publicAxis, error) {
	// The stored position still identifies values in existing links and variants.
	return db.Table("catalog_product_options AS po").Join("catalog_options AS o", "po.option_id", "=", "o.id").
		WhereEq("po.product_id", productID).Select("o.id", "o.kind", "po.position").
		SelectRaw(shoplocale.Column("o", "name", "CASE WHEN ? AND o.name_en <> '' THEN o.name_en ELSE o.name END", shoplocale.Current(ctx))+" AS name", english).
		OrderBy("o.sort_order").OrderBy("po.position").Get[publicAxis](ctx)
}

func axisValues(ctx context.Context, productID int64, english bool, axes []publicAxis, variants []variant) error {
	if len(variants) == 0 {
		return nil
	}
	ids := map[int64]bool{}
	for _, v := range variants {
		for _, id := range v.ValueIDs.V {
			ids[id] = true
		}
	}
	values := make([]int64, 0, len(ids))
	for id := range ids {
		values = append(values, id)
	}
	label := shoplocale.Column("catalog_option_values", "name", "CASE WHEN ? AND name_en <> '' THEN name_en ELSE name END", shoplocale.Current(ctx))
	choices, err := db.Table("catalog_option_values").WhereIn("id", values).Select("id", "option_id", "sort_order").
		SelectRaw(label+" AS name", english).OrderBy("sort_order").OrderByRaw("lower("+label+")", english).
		OrderBy("id").Get[catalog.OptionValue](ctx)
	if err != nil {
		return err
	}
	for i := range axes {
		for _, choice := range choices {
			if axes[i].ID == choice.OptionID {
				axes[i].Values = append(axes[i].Values, choice)
			}
		}
	}
	return attachSwatches(ctx, productID, axes)
}
