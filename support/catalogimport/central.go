package catalogimport

import (
	"app/support/adminaccess"
	"app/support/shoplocale"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"

	"app/models"
	"app/support/catalog"
	"app/support/fiscal"
	"app/support/media"
)

var links = db.Table("catalog_central_links")

type CentralSource struct {
	MediaRoot string
	Archive   media.SharedArchive
}

type CentralProduct struct {
	CategorySlugs       []string
	ID                  int64
	Item                Product
	Brand               *centralBrand
	Colors              []centralColor
	AxisKinds           []string
	TaxClass            CentralTaxClass
	ManageStock         bool
	Currency, PriceMode string
}

func price(cents int64) string { return fmt.Sprintf("%d.%02d", cents/100, cents%100) }

// Export reads only the public catalog. Never forward a central database ID as a local media reference.
func (s CentralSource) Export(ctx context.Context, id int64) (CentralProduct, error) {
	return s.export(ctx, id, nil)
}

// ExportForSync leaves local brands and tax classes untouched.
func (s CentralSource) ExportForSync(ctx context.Context, id int64, opts SyncOptions) (CentralProduct, error) {
	return s.export(ctx, id, &opts)
}

func (s CentralSource) export(ctx context.Context, id int64, sync *SyncOptions) (CentralProduct, error) {
	var result CentralProduct
	p, err := catalog.PublicProducts.WhereEq("id", id).First[models.CatalogProduct](ctx)
	if err != nil {
		return result, err
	}
	if sync == nil || sync.Prices {
		result.TaxClass, err = activeTaxClasses.WhereEq("c.id", p.TaxClassID).Select("c.name", "r.basis_points").First[CentralTaxClass](ctx)
		if err != nil {
			return result, err
		}
	}
	if sync == nil {
		result.CategorySlugs, err = catalog.ActiveCategories.WhereIn("id", catalog.ProductCategories.WhereEq("product_id", id).Select("category_id")).OrderBy("slug").Pluck[string](ctx, "slug")
		if err != nil {
			return result, err
		}
	}
	item := Product{Translation: catalog.Translation{Name: p.Name, Description: p.Description, DescriptionRich: &p.DescriptionRich, SEOTitle: p.SEOTitle, SEODescription: p.SEODescription}, Model: p.Model, Slug: p.Slug, Price: price(p.PriceCents), Stock: p.Stock, MinimumQuantity: p.MinimumQuantity, Packs: p.Packs}
	translations, err := db.Table("catalog_products_translations").WhereEq("entity_id", id).WhereEq("locale", "en").Get[catalog.Translation](ctx)
	if err != nil {
		return result, err
	}
	item.Translations, err = catalog.ExtraTranslations(ctx, id)
	if err != nil {
		return result, err
	}
	if len(translations) > 0 {
		item.English = &translations[0]
	}
	if sync == nil || sync.Translations {
		item.Related, err = exportRelated(ctx, id)
		if err != nil {
			return result, err
		}
	}
	seen := map[int64]*string{}
	publish := func(ref media.Reference) (*string, error) {
		if ref.MediaID == nil {
			if ref.ImageKey != nil && !strings.HasPrefix(*ref.ImageKey, "https://") {
				return nil, errors.New("immagine centrale non trasferibile")
			}
			return ref.ImageKey, nil
		}
		if url := seen[*ref.MediaID]; url != nil {
			return url, nil
		}
		file, e := media.Images.WhereEq("id", *ref.MediaID).WhereNull("trashed_at").WhereEq("purging", false).First[media.File](ctx)
		if e != nil {
			return nil, e
		}
		url, e := s.Archive.Publish(ctx, s.MediaRoot, file)
		if e != nil {
			return nil, e
		}
		seen[*ref.MediaID] = &url
		return &url, nil
	}
	axes, err := db.Select[struct{ Name, Kind string }](ctx, `SELECT o.name,o.kind FROM catalog_product_options po JOIN catalog_options o ON o.id=po.option_id WHERE po.product_id=? ORDER BY po.position`, id)
	if err != nil {
		return result, err
	}
	for _, axis := range axes {
		item.NamedAxes = append(item.NamedAxes, axis.Name)
		result.AxisKinds = append(result.AxisKinds, axis.Kind)
	}
	if sync == nil || sync.Colors {
		result.Colors, err = exportColors(ctx, id, publish)
		if err != nil {
			return result, err
		}
		if sync != nil && sync.ColorsOnly() {
			result.ID, result.Item = id, item
			return result, nil
		}
	}
	if sync == nil && p.BrandID != nil {
		result.Brand, err = exportBrand(ctx, *p.BrandID, publish)
		if err != nil {
			return result, err
		}
	}
	item.ImageKey, err = publish(media.Reference{MediaID: p.MediaID, ImageKey: p.ImageKey})
	if err != nil {
		return result, err
	}
	gallery, err := catalog.ProductGallery(ctx, id)
	if err != nil {
		return result, err
	}
	var images []string
	for _, key := range gallery {
		ref, ok := media.ParseReference(&key, catalog.ValidImage)
		if !ok {
			return result, errors.New("immagine galleria non valida")
		}
		url, e := publish(ref)
		if e != nil {
			return result, e
		}
		if url != nil && (item.ImageKey == nil || *url != *item.ImageKey) && !slices.Contains(images, *url) {
			images = append(images, *url)
		}
	}
	item.Gallery = &images
	rows, err := variants.WhereEq("product_id", id).WhereEq("active", true).OrderBy("id").Get[models.CatalogVariant](ctx)
	if err != nil {
		return result, err
	}
	if len(rows) > 0 {
		labels, err := db.Select[catalog.OptionValue](ctx, `SELECT DISTINCT v.id,v.name FROM catalog_option_values v JOIN catalog_variant_values vv ON vv.value_id=v.id JOIN catalog_variants cv ON cv.id=vv.variant_id WHERE cv.product_id=?`, id)
		if err != nil {
			return result, err
		}
		names := map[int64]string{}
		for _, label := range labels {
			names[label.ID] = label.Name
		}
		for _, v := range rows {
			url, e := publish(media.Reference{MediaID: v.MediaID, ImageKey: v.ImageKey})
			if e != nil {
				return result, e
			}
			variant := Variant{SKU: v.SKU, Price: price(v.PriceCents), Stock: v.Stock, Active: true, ImageKey: url}
			for _, value := range v.ValueIDs.V {
				variant.ValueNames = append(variant.ValueNames, names[value])
			}
			item.Variants = append(item.Variants, variant)
		}
	}
	settings, err := fiscal.Load(ctx)
	if err != nil {
		return result, err
	}
	result.ID, result.Item, result.ManageStock = id, item, p.ManageStock
	result.Currency, result.PriceMode = settings.Currency, settings.PriceMode
	return result, nil
}

func (p CentralProduct) Import(ctx context.Context) (int64, bool, error) {
	var id int64
	created := false
	err := db.Transaction(ctx, func(tx context.Context) error {
		prior, err := links.WhereEq("central_id", p.ID).Pluck[int64](tx, "product_id")
		if err != nil {
			return err
		}
		if len(prior) > 0 {
			id = prior[0]
			return nil
		}
		settings, err := fiscal.Lock(tx)
		if err != nil {
			return err
		}
		if err = p.preparePrices(tx, settings, nil); err != nil {
			return err
		}
		if len(p.Item.Translations) > 0 {
			registry, e := shoplocale.Load(tx)
			if e != nil {
				return e
			}
			available := map[string]catalog.Translation{}
			for k, v := range p.Item.Translations {
				if registry.Available(k) {
					available[k] = v
				}
			}
			p.Item.Translations = available
		}
		item := p.Item
		// Only match existing store categories. Central IDs have no meaning in the store.
		item.CategoryIDs, item.LegacyCategoryID = nil, nil
		if len(p.CategorySlugs) > 0 {
			item.CategoryIDs, err = catalog.ActiveCategories.WhereIn("slug", p.CategorySlugs).Pluck[int64](tx, "id")
			if err != nil {
				return err
			}
		}
		item.TaxClassID, err = p.TaxClass.localID(tx)
		if err != nil {
			return err
		}
		canWriteBrand := false
		if p.Brand != nil {
			brandID, e := p.Brand.resolve(tx)
			_, permission := adminaccess.CheckActor(tx, adminaccess.BrandsWrite)
			canWriteBrand = permission == nil
			if e != nil {
				return e
			}
			item.BrandID = &brandID
		}
		item.Variants = slices.Clone(item.Variants)
		if err = resolveNamedOptions(tx, &item, p.AxisKinds); err != nil {
			return err
		}
		plan, err := planProduct(tx, item, map[string]bool{}, false)
		if err != nil {
			return err
		}
		plan.Values["manage_stock"] = p.ManageStock
		id, err = createProduct(tx, plan)
		if err != nil {
			return err
		}
		created = true
		if len(item.Related) > 0 {
			p.Item.Related = nil
			if err = syncRelated(tx, id, &p.Item.Related, item.Related, SyncOptions{Brands: canWriteBrand}); err != nil {
				return err
			}
		}
		if err = links.Insert(tx, db.Values{"product_id": id, "central_id": p.ID, "baseline": db.NewJSON(p.Item)}); err != nil {
			return err
		}
		if err = p.saveColors(tx, id, false); err != nil {
			return err
		}
		return grantImages(tx, id, p.Item)
	})
	if err != nil {
		return 0, false, fmt.Errorf("importazione centrale %s: %w", strconv.FormatInt(p.ID, 10), err)
	}
	return id, created, nil
}
