package sharedcatalog

import (
	k "app/internal/koalaprotocol"
	"context"
	"encoding/json"
	"slices"
)

func (b *batch) loadOverrides(ctx context.Context) error {
	var rev int64
	if err := b.tx.QueryRowContext(ctx, "SELECT coalesce(max(revision),0) FROM catalog_events WHERE source='koala' AND supplier=$1 AND published_at IS NOT NULL", b.feed.Supplier).Scan(&rev); err != nil {
		return err
	}
	b.previous = rev
	if _, err := b.tx.ExecContext(ctx, `INSERT INTO catalog_entries SELECT $1,original_id,object_digest,coalesce(stock_at,published_at) FROM catalog_entries JOIN catalog_events USING(revision) JOIN catalog_objects ON digest=object_digest WHERE revision=$2 AND body->>'Manual'='true'`, b.revision, rev); err != nil {
		return err
	}
	rows, err := b.tx.QueryContext(ctx, `SELECT original_id,CASE WHEN body ? 'Base' THEN body END,
 coalesce((body->>'CategoryID')::bigint,0),coalesce(body->>'Category','')
 FROM catalog_entries JOIN catalog_objects ON digest=object_digest
 WHERE revision=$1 AND (body ? 'Base' OR body ? 'CategoryID')`, rev)
	if err != nil {
		return err
	}
	defer rows.Close()
	b.overrides = map[int64]Item{}
	b.assigned = map[int64]Choice{}
	for rows.Next() {
		var raw []byte
		var item Item
		var id int64
		var assigned Choice
		if err := rows.Scan(&id, &raw, &assigned.ID, &assigned.Name); err != nil {
			return err
		}
		if assigned.ID > 0 {
			b.assigned[id] = assigned
		}
		if len(raw) == 0 {
			continue
		}
		if err := json.Unmarshal(raw, &item); err != nil {
			return err
		}
		b.overrides[item.Product.ID] = item
	}
	return rows.Err()
}

func inherit[T comparable](next *T, old, base T) {
	if old != base {
		*next = old
	}
}
func mergeSupplier(next *Item, old Item) error {
	base := old.Base
	if base == nil || next.Currency != old.Currency {
		return ErrCorrection
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(raw, &next.Base); err != nil {
		return err
	}
	next.Status = old.Status
	next.Editorial = old.Editorial
	next.LockPrices = old.LockPrices
	p, o, b := &next.Product, old.Product, base.Product
	inherit(&p.Model, o.Model, b.Model)
	inherit(&p.Minimum, o.Minimum, b.Minimum)
	inherit(&p.Packs, o.Packs, b.Packs)
	inherit(&p.Italian.Name, o.Italian.Name, b.Italian.Name)
	inherit(&p.Italian.Description, o.Italian.Description, b.Italian.Description)
	inherit(&p.English.Name, o.English.Name, b.English.Name)
	inherit(&p.English.Description, o.English.Description, b.English.Description)
	if old.Category != base.Category || old.CategoryID != base.CategoryID {
		next.CategoryID, next.Category = old.CategoryID, old.Category
	}
	inherit(&next.Brand, old.Brand, base.Brand)
	inherit(&p.Image, o.Image, b.Image)
	if !slices.Equal(o.Gallery, b.Gallery) {
		p.Gallery = o.Gallery
	}
	if next.LockPrices {
		inherit(&p.Price, o.Price, b.Price)
		inherit(&next.List, old.List, base.List)
	}
	previous := map[int64]k.Variant{}
	original := map[int64]k.Variant{}
	for _, v := range o.Variants {
		previous[v.ID] = v
	}
	for _, v := range b.Variants {
		original[v.ID] = v
	}
	var variants []k.Variant
	for _, v := range p.Variants {
		a, exists := previous[v.ID]
		src, known := original[v.ID]
		if known && !exists {
			continue
		}
		if known {
			inherit(&v.SKU, a.SKU, src.SKU)
			inherit(&v.Size, a.Size, src.Size)
			inherit(&v.Color, a.Color, src.Color)
			inherit(&v.Image, a.Image, src.Image)
			if !a.Active && src.Active {
				v.Active = false
			}
			if next.LockPrices {
				inherit(&v.Price, a.Price, src.Price)
				if old.VariantLists[v.ID] != base.VariantLists[v.ID] {
					if next.VariantLists == nil {
						next.VariantLists = map[int64]string{}
					}
					next.VariantLists[v.ID] = old.VariantLists[v.ID]
				}
			}
		}
		variants = append(variants, v)
	}
	for _, v := range o.Variants {
		if _, known := original[v.ID]; !known {
			variants = append(variants, v)
			if price := old.VariantLists[v.ID]; price != "" {
				if next.VariantLists == nil {
					next.VariantLists = map[int64]string{}
				}
				next.VariantLists[v.ID] = price
			}
		}
	}
	p.Variants = variants
	if len(variants) > 0 {
		p.Kind = "configurable"
	}
	names := append([]string{p.Image, next.Brand.Logo}, p.Gallery...)
	for _, v := range variants {
		names = append(names, v.Image)
	}
	for _, name := range names {
		if _, ok := next.Assets[name]; name != "" && !ok {
			next.Assets[name] = old.Assets[name]
		}
	}
	return validate(*p)
}
