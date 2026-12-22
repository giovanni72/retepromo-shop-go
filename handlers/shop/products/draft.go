package products

import (
	texts "app/resources/translations"
	"fmt"
	"strings"

	"go.laravel.com/db"

	"go.laravel.com/web"

	"app/support/adminaccess"
	"app/support/cart"
	"app/support/catalog"
	"app/support/checkout"
	"app/support/fiscal"
)

func DraftConfigurator(r *web.Request) *web.Response {
	draft, err := r.PathInt("draft")
	if err != nil {
		return web.Fail(err)
	}
	id, err := r.PathInt("product")
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Bind[struct {
		Draft     checkout.DraftSelection `json:"draft"`
		Country   string                  `json:"country"`
		VariantID int64                   `json:"variant_id"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if input.Country != "" && !fiscal.ValidCountry(input.Country) {
		return web.Abort(400)
	}
	q, err := input.Draft.Quantities(r, draft, id)
	if err != nil {
		return web.Fail(err)
	}
	p, err := published.WhereEq("id", id).Select("id", "name", "model", "tax_class_id", "minimum_quantity", "packs", "manage_stock").
		SelectRaw("COALESCE('/admin/orders/drafts/images/' || media_id, image_key, '') AS image").First[product](r)
	if err != nil {
		return web.Fail(err)
	}
	english := adminaccess.Locale(r) == "en"
	axes, err := productAxes(r, id, english)
	if err != nil {
		return web.Fail(err)
	}
	if len(axes) == 0 {
		return web.Abort(404)
	}
	variants, err := db.Table("catalog_variants").WhereEq("product_id", id).WhereEq("active", true).
		Select("id", "sku", "value_ids", "stock", "price_cents").SelectRaw("COALESCE('/admin/orders/drafts/images/' || media_id, image_key, '') AS image").OrderBy("sku").Get[variant](r)
	if err != nil {
		return web.Fail(err)
	}
	var selected []int64
	for i, v := range variants {
		variants[i].Stock += q.Credits[cart.ItemKey{ProductID: id, VariantID: v.ID}]
		variants[i].Available = p.available(variants[i].Stock - q.Existing[v.ID])
		if v.ID == input.VariantID {
			selected = v.ValueIDs.V
		}
	}
	if selected == nil {
		return web.Invalid("lines", texts.Get(r, "Select a available variant."))
	}
	if err := axisValues(r, id, english, axes, variants); err != nil {
		return web.Fail(err)
	}
	appendColorPhotos(nil, axes, variants)
	for _, axis := range axes {
		for _, value := range axis.Values {
			if sw := value.Swatch; sw != nil && strings.HasPrefix(sw.Image, "/catalog-media/") {
				sw.Image = axis.ColorPhotos[value.ID]
			}
		}
	}
	tariff, err := fiscal.Resolve(r, p.TaxClassID, input.Country)
	if err != nil {
		return web.Fail(err)
	}
	promos, err := catalog.ActivePromotions(r, []int64{id})
	if err != nil {
		return web.Fail(err)
	}
	var owner cart.Owner
	if q.CustomerID != nil {
		owner.CustomerID = *q.CustomerID
	}
	group, err := owner.QuantitySchedule(r)
	if err != nil {
		return web.Fail(err)
	}
	data, err := quoteExamples(r, promos[id], p, variants, tariff, owner, group, q.Existing)
	if err != nil {
		return web.Fail(err)
	}
	if data == nil {
		return web.Invalid("lines", texts.Get(r, "Configuration not available. Check availability of variants."))
	}
	return web.JSON(map[string]any{
		"productId": id, "productName": p.Name, "productCode": p.Model, "productImage": p.Image,
		"axes": axes, "variants": variants, "selectedValues": selected, "catalog": data,
		"country": tariff.Country, "currency": tariff.Currency, "locale": adminaccess.Locale(r),
		"firstQuantity": catalog.FirstQuantity(p.MinimumQuantity, p.Packs), "packs": p.Packs,
		"endpoint": fmt.Sprintf("/admin/orders/drafts/%d/products/%d/quote", draft, id),
	})
}
