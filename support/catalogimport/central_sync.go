package catalogimport

import (
	"app/support/shoplocale"
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"

	"app/models"
	"app/support/catalog"
	"app/support/fiscal"
)

type SyncOptions struct {
	Brands, Categories bool

	Translations        bool
	TranslationLocale   string
	RestoreTranslations bool
	Conflicts           *[]string `json:"-"`
	Colors              bool
	Images              bool
	Restore             bool
	Stock               bool
	Prices              bool
}

func (o SyncOptions) ColorsOnly() bool {
	return o.Colors && !o.Translations && !o.Images && !o.Stock && !o.Prices
}

type centralLink struct {
	ProductID int64            `json:"product_id"`
	Baseline  db.JSON[Product] `json:"baseline"`
}

func (p *CentralProduct) preparePrices(ctx context.Context, settings fiscal.Settings, current *models.CatalogProduct) error {
	if p.Currency == "" && p.PriceMode == "" {
		return nil
	}
	if p.Currency != settings.Currency {
		return catalog.Invalid("currency", fmt.Sprintf(lang.Get(ctx, "The central catalogue currency (%s) differs from the store currency (%s). Currency conversion is not supported."), p.Currency, settings.Currency))
	}
	if p.PriceMode == settings.PriceMode {
		return nil
	}
	rate := p.TaxClass.BasisPoints
	if p.TaxClass.Name == "" || rate < 0 || rate > 10000 || (p.PriceMode != fiscal.Inclusive && p.PriceMode != fiscal.Exclusive) {
		return catalog.Invalid("price", lang.Get(ctx, "The central catalogue VAT data is incomplete. Prices cannot be converted."))
	}
	if current != nil {
		matches, err := activeTaxClasses.WhereEq("c.id", current.TaxClassID).WhereEq("r.basis_points", rate).SharedLock().Pluck[int64](ctx, "c.id")
		if err != nil {
			return err
		}
		if len(matches) == 0 {
			return catalog.Invalid("tax_class_id", lang.Get(ctx, "Prices not synced. Assign an active VAT class with the same rate as the central catalogue to the product."))
		}
	}
	tariff := fiscal.Tariff{PriceMode: p.PriceMode, BasisPoints: rate}
	convert := func(field *string) error {
		cents, ok := catalog.PriceCents(*field)
		if !ok {
			return catalog.Invalid("price", lang.Get(ctx, "Invalid central catalogue price."))
		}
		amounts := tariff.Line(cents, 1)
		converted := amounts.Net
		if settings.PriceMode == fiscal.Inclusive {
			converted = amounts.Gross
		}
		if converted > catalog.MaxPrice {
			return catalog.Invalid("price", lang.Get(ctx, "The converted price exceeds the limit. Reduce the markup."))
		}
		*field = price(converted)
		return nil
	}
	if len(p.Item.Variants) == 0 || p.Item.Price != "" {
		if err := convert(&p.Item.Price); err != nil {
			return err
		}
	}
	p.Item.Variants = slices.Clone(p.Item.Variants)
	for i := range p.Item.Variants {
		if err := convert(&p.Item.Variants[i].Price); err != nil {
			return err
		}
	}
	return nil
}

func (p CentralProduct) Sync(ctx context.Context, opts SyncOptions) error {
	if !opts.Translations && !opts.Images && !opts.Stock && !opts.Prices && !opts.Colors {
		return errors.New("nessun campo da aggiornare")
	}
	return db.Transaction(ctx, func(tx context.Context) error {
		var settings fiscal.Settings
		if opts.Prices {
			var err error
			settings, err = fiscal.Lock(tx)
			if err != nil {
				return err
			}
		}
		link, err := links.WhereEq("central_id", p.ID).First[centralLink](tx)
		if err != nil {
			return err
		}
		current, err := catalog.ProductForUpdate(tx, link.ProductID)
		if err != nil {
			return err
		}
		if opts.Prices {
			if err = p.preparePrices(tx, settings, &current); err != nil {
				return err
			}
		}
		query := links.WhereEq("central_id", p.ID).WhereEq("product_id", current.ID)
		link, err = query.LockForUpdate().First[centralLink](tx)
		if err != nil {
			return err
		}
		base := link.Baseline.V
		next := p.Item
		if current.Model != base.Model || base.Model != next.Model || !slices.Equal(base.NamedAxes, next.NamedAxes) {
			return catalog.Invalid("variants", lang.Get(ctx, "Sync cancelled. The code or options changed."))
		}
		axes, err := db.Select[string](tx, `SELECT o.name FROM catalog_product_options po JOIN catalog_options o ON o.id=po.option_id WHERE po.product_id=? ORDER BY po.position`, current.ID)
		if err != nil {
			return err
		}
		if !slices.EqualFunc(axes, base.NamedAxes, strings.EqualFold) {
			return catalog.Invalid("variants", lang.Get(ctx, "Sync cancelled. Local options changed."))
		}
		if opts.Translations {
			if err = syncRelated(tx, current.ID, &base.Related, next.Related, opts); err != nil {
				return err
			}
			local, e := catalog.ExtraTranslations(tx, current.ID)
			if e != nil {
				return e
			}
			if base.Translations == nil {
				base.Translations = map[string]catalog.Translation{}
			}
			incoming := map[string]catalog.Translation{}
			for code, v := range next.Translations {
				incoming[code] = v
			}
			if next.English != nil {
				incoming["en"] = *next.English
			}
			if _, ok := incoming["en"]; ok {
				existing, e := db.Table("catalog_products_translations").WhereEq("entity_id", current.ID).WhereEq("locale", "en").Get[catalog.Translation](tx)
				if e != nil {
					return e
				}
				if len(existing) > 0 {
					local["en"] = existing[0]
				}
			}
			registry, e := shoplocale.Load(tx)
			if e != nil {
				return e
			}
			for code, value := range incoming {
				if !registry.Available(code) {
					continue
				}
				if opts.TranslationLocale != "" && code != opts.TranslationLocale {
					continue
				}
				old, tracked := base.Translations[code]
				if code == "en" && base.English != nil {
					old, tracked = *base.English, true
				}
				present, exists := local[code]
				if !opts.RestoreTranslations && (exists != tracked || !reflect.DeepEqual(old, present)) {
					if opts.Conflicts != nil {
						*opts.Conflicts = append(*opts.Conflicts, code)
					}
					continue
				}
				if err = catalog.SaveTranslation(tx, current.ID, code, &value); err != nil {
					return err
				}
				if code == "en" {
					base.English = &value
				} else {
					base.Translations[code] = value
				}
			}
		}
		if opts.Colors {
			if err = p.saveColors(tx, current.ID, true); err != nil {
				return err
			}
			if opts.ColorsOnly() {
				return nil
			}
		}
		now := date.Now(tx)
		values := db.Values{"revision": current.Revision + 1, "updated_at": now}
		if opts.Images {
			if opts.Restore || sameImage(current.MediaID, current.ImageKey, base.ImageKey) {
				values["image_key"], values["media_id"] = next.ImageKey, nil
			}
			gallery, e := catalog.ProductGallery(tx, current.ID)
			if e != nil {
				return e
			}
			incoming := mergeGallery(gallery, base.Gallery, next.Gallery, opts.Restore)
			form := catalog.ProductFields{Gallery: &incoming}
			if _, ok := values["image_key"]; ok {
				form.ImageKey.Value = next.ImageKey
				form.ImageKey.Present = true
			}
			refs, e := form.ValidateImages(tx, current, true)
			if e != nil {
				return e
			}
			if e = catalog.SaveProductContent(tx, current.ID, nil, &incoming, refs); e != nil {
				return e
			}
			base.Gallery, base.ImageKey = next.Gallery, next.ImageKey
		}
		if len(next.NamedAxes) == 0 {
			if err = syncAmounts(values, opts, next.Price, next.Stock, current.Stock, current.StockRevision, current.ManageStock && p.ManageStock); err != nil {
				return err
			}
		} else if err = syncVariants(tx, current, base.Variants, next.Variants, opts, now, p.ManageStock); err != nil {
			return err
		}
		if _, err = products.WhereEq("id", current.ID).Update(tx, values); err != nil {
			return err
		}
		if opts.Images {
			if err = grantImages(tx, current.ID, base); err != nil {
				return err
			}
		}
		_, err = query.Update(tx, db.Values{"baseline": db.NewJSON(base), "updated_at": now})
		return err
	})
}

func sameImage(local *int64, current, old *string) bool {
	return local == nil && (current == old || current != nil && old != nil && *current == *old)
}

func mergeGallery(local []string, old, next *[]string, restore bool) []string {
	var before, after []string
	if old != nil {
		before = *old
	}
	if next != nil {
		after = *next
	}
	if restore || slices.Equal(local, before) {
		return after
	}
	// A reordered or shortened gallery is a local editorial choice.
	if len(local) != len(before) || len(after) != len(before) {
		return local
	}
	for i, key := range local {
		if key == before[i] {
			local[i] = after[i]
		}
	}
	return local
}

func syncAmounts(values db.Values, opts SyncOptions, price string, stock, current int, revision int64, managed bool) error {
	if opts.Prices {
		amount, valid := catalog.PriceCents(price)
		if !valid {
			return errors.New("prezzo non valido")
		}
		values["price_cents"] = amount
	}
	if opts.Stock && managed && stock != current {
		values["stock"], values["stock_revision"] = stock, revision+1
	}
	return nil
}

func syncVariants(ctx context.Context, p models.CatalogProduct, base, next []Variant, opts SyncOptions, now time.Time, managed bool) error {
	local, err := variants.WhereEq("product_id", p.ID).OrderBy("id").LockForUpdate().Get[models.CatalogVariant](ctx)
	if err != nil {
		return err
	}
	labels, err := db.Select[catalog.OptionValue](ctx, `SELECT DISTINCT v.id,v.name FROM catalog_option_values v JOIN catalog_variant_values vv ON vv.value_id=v.id JOIN catalog_variants cv ON cv.id=vv.variant_id WHERE cv.product_id=?`, p.ID)
	if err != nil {
		return err
	}
	names := map[int64]string{}
	for _, label := range labels {
		names[label.ID] = label.Name
	}
	incoming := map[string]Variant{}
	previous := map[string]*Variant{}
	for _, v := range next {
		incoming[v.SKU] = v
	}
	for i, v := range base {
		previous[v.SKU] = &base[i]
	}
	if len(incoming) != len(previous) {
		return catalog.Invalid("variants", lang.Get(ctx, "Sync cancelled. Central catalogue variants changed."))
	}
	for _, v := range local {
		old := previous[v.SKU]
		if old == nil {
			continue
		}
		if len(v.ValueIDs.V) != len(old.ValueNames) {
			return catalog.Invalid("variants", lang.Get(ctx, "Sync cancelled. The local combination changed."))
		}
		for i, value := range v.ValueIDs.V {
			if !strings.EqualFold(names[value], old.ValueNames[i]) {
				return catalog.Invalid("variants", lang.Get(ctx, "Sync cancelled. The local combination changed."))
			}
		}
		n, ok := incoming[v.SKU]
		if !ok || !slices.Equal(n.ValueNames, old.ValueNames) {
			return catalog.Invalid("variants", lang.Get(ctx, "Sync cancelled. The combination changed."))
		}
		values := db.Values{"revision": v.Revision + 1, "updated_at": now}
		if opts.Images {
			if opts.Restore || sameImage(v.MediaID, v.ImageKey, old.ImageKey) {
				values["image_key"], values["media_id"] = n.ImageKey, nil
			}
			old.ImageKey = n.ImageKey
		}
		if err = syncAmounts(values, opts, n.Price, n.Stock, v.Stock, v.StockRevision, p.ManageStock && managed); err != nil {
			return err
		}
		if _, err = variants.WhereEq("id", v.ID).Update(ctx, values); err != nil {
			return err
		}
		delete(incoming, v.SKU)
	}
	if len(incoming) > 0 {
		return catalog.Invalid("variants", lang.Get(ctx, "Sync cancelled. Local variants changed."))
	}
	return nil
}
