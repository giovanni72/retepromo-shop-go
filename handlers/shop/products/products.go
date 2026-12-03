package products

import (
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"app/models"
	"app/support/catalog"
	"app/support/media"
)

var published = db.Table("catalog_products").WhereEq("status", models.CatalogPublished)

type card struct {
	Name  string `json:"name"`
	Slug  string `json:"slug"`
	Image string `json:"image"`
}

// Legacy public URLs and managed files share one presentation format.
const imageColumn = "COALESCE('/catalog-media/' || media_id || '/original', image_key, '') AS image"

func Index(r *web.Request) *web.Response {
	page, err := published.Select("slug", "name").SelectRaw(imageColumn).OrderBy("name").OrderBy("id").Paginate[card](r, r.Page(24))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Shop/Products/Index", inertia.Props{"products": page})
}

type product struct {
	ID              int64  `json:"-"`
	Name            string `json:"name"`
	Model           string `json:"model"`
	Description     string `json:"description"`
	Image           string `json:"image"`
	PriceCents      int64  `json:"price_cents"`
	Stock           int    `json:"-"`
	ManageStock     bool   `json:"-"`
	MinimumQuantity int    `json:"-"`
	Packs           int    `json:"-"`
	Available       bool   `json:"available" db:"-"`
	SEOTitle        string `json:"seo_title"`
	SEODescription  string `json:"seo_description"`
}

type variant struct {
	SKU        string           `json:"sku"`
	ValueIDs   db.JSON[[]int64] `json:"value_ids" db:"value_ids"`
	Image      string           `json:"image"`
	PriceCents int64            `json:"price_cents"`
	Stock      int              `json:"-"`
	Available  bool             `json:"available" db:"-"`
}

func (p product) available(stock int) bool {
	if !p.ManageStock {
		stock = catalog.MaxQuantity
	}
	firstQuantity := ((p.MinimumQuantity + p.Packs - 1) / p.Packs) * p.Packs
	return stock >= firstQuantity
}

func Show(r *web.Request) *web.Response {
	item, err := published.WhereEq("slug", r.PathValue("slug")).Select("id", "name", "model", "description", "price_cents", "stock", "manage_stock", "minimum_quantity", "packs", "seo_title", "seo_description").SelectRaw(imageColumn).First[product](r)
	if err != nil {
		return web.Fail(err)
	}
	photos, err := db.Table("catalog_product_images").WhereEq("product_id", item.ID).SelectRaw(imageColumn).OrderBy("position").Get[string](r)
	if err != nil {
		return web.Fail(err)
	}
	axes, err := db.Table("catalog_product_options AS po").Join("catalog_options AS o", "po.option_id", "=", "o.id").WhereEq("po.product_id", item.ID).Select("o.id", "o.name").OrderBy("po.position").Get[catalog.Option](r)
	if err != nil {
		return web.Fail(err)
	}
	variants, err := db.Table("catalog_variants").WhereEq("product_id", item.ID).WhereEq("active", true).Select("sku", "value_ids", "stock", "price_cents").SelectRaw(imageColumn).OrderBy("sku").Get[variant](r)
	if err != nil {
		return web.Fail(err)
	}
	item.Available = item.available(item.Stock)
	for i := range variants {
		variants[i].Available = item.available(variants[i].Stock)
	}
	if len(variants) > 0 {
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
		choices, err := db.Table("catalog_option_values").WhereIn("id", values).OrderBy("sort_order").OrderBy("name").OrderBy("id").Get[catalog.OptionValue](r)
		if err != nil {
			return web.Fail(err)
		}
		for i := range axes {
			for _, choice := range choices {
				if axes[i].ID == choice.OptionID {
					axes[i].Values = append(axes[i].Values, choice)
				}
			}
		}
	}
	return inertia.Render("Shop/Products/Show", inertia.Props{"product": item, "gallery": photos, "axes": axes, "variants": variants})
}

func Image(r *web.Request) *web.Response {
	id, err := r.PathInt("file")
	if err != nil {
		return web.Fail(err)
	}
	size := r.PathValue("size")
	if size != "original" && size != "thumbnail" {
		return web.Abort(404)
	}
	productIDs := published.Select("id")
	visible := published.Select("media_id").WhereEq("media_id", id).
		UnionAll(db.Table("catalog_product_images").Select("media_id").WhereEq("media_id", id).WhereIn("product_id", productIDs)).
		UnionAll(db.Table("catalog_variants").Select("media_id").WhereEq("media_id", id).WhereEq("active", true).WhereIn("product_id", productIDs))
	file, err := media.Files.WhereNull("trashed_at").WhereIn("id", visible).Find[media.File](r, id)
	if err != nil {
		return web.Fail(err)
	}
	path, kind := file.Original(), file.ContentType
	if size == "thumbnail" {
		path, kind = file.Thumbnail(), "image/png"
	}
	return web.DiskFile(storage.Use(media.Disk), path).WithHeader("Content-Type", kind).WithHeader("Cache-Control", "no-cache")
}
