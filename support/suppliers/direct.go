package suppliers

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"app/internal/supplierconnectors/camac"
	"app/models"
	"app/support/fiscal"
	"go.laravel.com/db"
)

// StartBrand runs in the same transaction as the brand mapping. Selections,
// limits and force flags from the advanced import are deliberately ignored.
func StartBrand(ctx context.Context, actor int64, op, brand string, tax int64) (int64, error) {
	if err := Authorize(ctx, actor); err != nil {
		return 0, err
	}
	if !slices.Contains([]string{"import", "refresh", "descriptions", "images", "outlet"}, op) {
		return 0, errors.New("azione sul marchio non valida")
	}
	b, err := BrandsWithCategories.WhereEq("supplier", "camac").WhereEq("code", brand).LockForUpdate().First[Brand](ctx)
	if err != nil || b.BrandID == nil || b.Excluded {
		return 0, errors.New("seleziona un marchio centrale abilitato")
	}
	active, err := Sources.WhereEq("id", "camac").WhereEq("active", true).Exists(ctx)
	if err != nil || !active {
		return 0, errors.New("attiva Camac prima di procedere")
	}
	busy, err := Runs.WhereEq("supplier", "camac").WhereRaw("options->>'brand'=? AND state IN ('queued','previewing','applying','paused_queued','paused_previewing','paused_applying')", brand).Exists(ctx)
	if err != nil {
		return 0, err
	}
	if busy {
		return 0, errors.New("operazione già in corso per questo marchio")
	}
	o := Options{DirectBrand: *b.BrandID, Brand: brand}
	if op == "import" {
		if tax == 0 {
			settings, e := fiscal.Load(ctx)
			if e != nil {
				return 0, e
			}
			if settings.DefaultClassID == nil {
				return 0, errors.New("seleziona l’IVA per i nuovi prodotti")
			}
			tax = *settings.DefaultClassID
		}
		o.TaxID = tax
		o.Fields = []string{"name", "description", "packs", "prices", "stock", "images", "variants"}
	}
	return Runs.InsertGetID(ctx, db.Values{"supplier": "camac", "actor": actor, "state": "queued", "operation": op, "options": db.NewJSON(o)})
}

func (r Run) direct() bool { return r.Options.V.DirectBrand > 0 }

// Mark candidates even for products originally imported via Koala. Only a
// complete brand download followed by a missing individual SKU can retire one.
func (r Run) outletCandidates(ctx context.Context) error {
	o := r.Options.V
	products, err := db.Table("catalog_products").WhereEq("brand_id", o.DirectBrand).WhereEq("status", models.CatalogPublished).WhereRaw("model ~ '^CMC-[A-Z0-9]+$'").Select("model").Get[string](ctx)
	if err != nil {
		return err
	}
	for _, model := range products {
		p := camac.Product{Model: model, Name: model, Excluded: "Assente dal catalogo Camac"}
		_, err = Items.InsertOrIgnore(ctx, db.Values{"supplier": r.Supplier, "brand": o.Brand, "model": model, "name": model, "missing": true, "data": db.NewJSON(p), "run_id": r.ID})
		if err != nil {
			return err
		}
	}
	_, err = Items.WhereEq("supplier", r.Supplier).WhereEq("brand", o.Brand).WhereEq("missing", true).WhereIn("model", products).Update(ctx, db.Values{"run_id": r.ID})
	return err
}

func (r Run) checkOutlet(ctx context.Context, item Item) error {
	_, err := r.fetch(ctx, camac.Request{Operation: "base", Path: strings.TrimPrefix(item.Model, camac.Prefix)})
	if err == nil {
		return errors.New("Scheda ancora presente presso Camac")
	}
	if strings.TrimSpace(err.Error()) != "Camac HTTP 404" {
		return fmt.Errorf("assenza non verificata: %w", err)
	}
	return nil
}

// TransferBrand keeps the item missing until a complete destination catalogue confirms it.
func TransferBrand(ctx context.Context, id int64, from, to string) error {
	invalid := errors.New("trasferimento marchio non consentito")
	if from == to || to == "" {
		return invalid
	}
	brands, err := BrandsWithCategories.WhereEq("supplier", "camac").WhereIn("code", []string{from, to}).OrderBy("code").LockForUpdate().Get[Brand](ctx)
	if err != nil {
		return err
	}
	var old, next *int64
	for _, b := range brands {
		if b.Code == from {
			old = b.BrandID
		} else if !b.Excluded {
			next = b.BrandID
		}
	}
	if next == nil {
		return invalid
	}
	item, err := Items.WhereEq("supplier", "camac").WhereEq("missing", true).WhereEq("brand", from).LockForUpdate().Find[Item](ctx, id)
	if err != nil || !item.Missing || item.Brand != from || item.Excluded {
		return invalid
	}
	busy, err := Runs.WhereIn("state", Pending).WhereRaw("options->>'brand' IN (?,?)", from, to).Exists(ctx)
	if err != nil {
		return err
	}
	if busy {
		return invalid
	}
	linked, err := Links.WhereEq("item_id", id).LockForUpdate().Get[Link](ctx)
	if err != nil {
		return err
	}
	if len(linked) == 0 {
		product, err := db.Table("catalog_products").WhereEq("model", item.Model).LockForUpdate().Select("id").Get[int64](ctx)
		if err != nil {
			return err
		}
		if len(product) > 0 {
			busy, err := Links.WhereEq("product_id", product[0]).Exists(ctx)
			if err != nil {
				return err
			}
			if busy {
				return invalid
			}
			linked = append(linked, Link{ProductID: product[0]})
		}
	}
	if len(linked) > 0 {
		if old == nil {
			return invalid
		}
		n, e := db.Table("catalog_products").WhereEq("id", linked[0].ProductID).WhereEq("model", item.Model).WhereEq("brand_id", *old).Update(ctx, db.Values{"brand_id": *next, "revision": db.Raw("revision+1"), "updated_at": db.Raw("now()")})
		if e != nil {
			return e
		}
		if n != 1 {
			return invalid
		}
	}
	_, err = Items.WhereEq("id", id).Update(ctx, db.Values{"brand": to, "updated_at": db.Raw("now()")})
	return err
}
