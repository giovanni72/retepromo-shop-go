package suppliers

import (
	"app/internal/supplierconnectors/koala"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"app/support/catalog"
	"app/support/catalogimport"
	"app/support/fiscal"
	"app/support/operationlog"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"
)

func (r Run) apply(ctx context.Context) error {
	ch, err := Changes.WhereEq("run_id", r.ID).WhereIn("state", []string{"ready", "warning"}).OrderBy("item_id").First[Change](ctx)
	if errors.Is(err, sql.ErrNoRows) {
		failures, err := Changes.WhereEq("run_id", r.ID).WhereRaw("(state='error' OR (state='applied' AND message<>'' AND after_data->'StockCheck' IS NULL))").Count(ctx)
		if err != nil {
			return err
		}
		state := "completed"
		if failures > 0 {
			state = "partial"
		}
		msg := fmt.Sprintf("Elaborati %d · anomalie %d", r.Cursor, failures)
		if r.Operation == "stock" || r.direct() {
			msg = r.Message + " · " + msg
		}
		return r.progress(ctx, state, r.Cursor, r.Total, msg)
	}
	if err != nil {
		return err
	}
	item, err := Items.Find[Item](ctx, ch.ItemID)
	if err != nil {
		return err
	}
	next := ch.After.V
	next.Variants = maps.Clone(next.Variants)
	next.Gallery = slices.Clone(next.Gallery)
	if next.Source != 0 && next.Source != item.RunID {
		return r.reject(ctx, item.ID, "Catalogo cambiato dopo l’anteprima")
	}
	if r.Operation == "outlet" {
		if err := r.checkOutlet(ctx, item); err != nil {
			if temporary(err.Error()) {
				return err
			}
			return r.reject(ctx, item.ID, err.Error())
		}
	}
	warning := ""
	if next.StockCheck != nil && (r.Operation == "stock" || ch.State == "warning") {
		warning = ch.Message
	}
	if next.Images {
		if err := r.attach(ctx, item, &next); err != nil {
			if r.direct() && r.Operation == "images" {
				return r.reject(ctx, item.ID, "Foto incomplete, immagini precedenti mantenute")
			}
			warning = "Alcune immagini non disponibili"
		}
	}
	err = operationlog.Transaction(operationlog.WithActor(ctx, r.Actor), func(tx context.Context) error {
		if err := Authorize(tx, r.Actor); err != nil {
			return err
		}
		settings, err := fiscal.Lock(tx)
		if err != nil {
			return err
		}
		currentItem, err := Items.SharedLock().Find[Item](tx, item.ID)
		if err != nil {
			return err
		}
		actual, err := Current(tx, item, true)
		if err != nil {
			return err
		}
		if currentItem.RunID != item.RunID || !reflect.DeepEqual(actual, ch.Before.V) {
			return errConflict
		}
		planned, state, _, err := r.plan(tx, currentItem, actual, settings)
		if err != nil {
			return err
		}
		if state == "error" || !reflect.DeepEqual(planned, ch.After.V) {
			return errConflict
		}
		if r.Operation != "reconcile" {
			if err := save(tx, actual, next, item); err != nil {
				return err
			}
		}
		if r.Operation == "prices" {
			_, err = db.Exec(tx, `INSERT INTO supplier_values(supplier,sku,net,price_run)
 SELECT ?,q.sku,q.amount,q.run_id FROM supplier_proposals q JOIN catalog_variants v ON v.sku=q.sku
 WHERE v.product_id=? AND q.run_id=? AND NOT q.invalid
 ON CONFLICT(supplier,sku) DO UPDATE SET net=excluded.net,price_run=excluded.price_run
 WHERE supplier_values.price_run IS NULL OR supplier_values.price_run<excluded.price_run`, r.Supplier, actual.ID, r.ID)
			if err != nil {
				return err
			}
		}
		if next.StockCheck != nil {
			for _, sku := range next.StockCheck.Expired {
				_, err = db.Exec(tx, `INSERT INTO supplier_values(supplier,sku,stock,stock_run) VALUES(?,?,0,?)
 ON CONFLICT(supplier,sku) DO UPDATE SET stock=0,stock_run=excluded.stock_run
 WHERE supplier_values.stock_run IS NULL OR supplier_values.stock_run<excluded.stock_run`, r.Supplier, sku, r.ID)
				if err != nil {
					return err
				}
			}
		}
		applied, err := Current(tx, item, true)
		if err != nil {
			return err
		}
		if applied.ID == 0 {
			return errConflict
		}
		if r.Operation != "outlet" && actual.Status == applied.Status || actual.ID == 0 {
			ids := map[string]int64{}
			for sku, v := range applied.Variants {
				ids[sku] = v.ID
			}
			baseline := applied
			baseline.Source = item.RunID
			prior, err := Links.WhereEq("item_id", item.ID).First[Link](tx)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if prior.ProductID != 0 {
				old := prior.Baseline.V
				if r.Supplier != "camac" {
					baseline.Variants = maps.Clone(applied.Variants)
					for sku, previous := range old.Variants {
						current, ok := actual.Variants[sku]
						saved, kept := baseline.Variants[sku]
						if ok && kept && current.Price != previous.Price && current.Price == saved.Price {
							saved.Price = previous.Price
							baseline.Variants[sku] = saved
						}
					}
				}
				if actual.Name != old.Name && applied.Name == actual.Name {
					baseline.Name = old.Name
				}
				if (actual.Description != old.Description || actual.Rich != old.Rich) && applied.Description == actual.Description && actual.Rich == applied.Rich {
					baseline.Description = old.Description
					baseline.Rich = old.Rich
				}
				if actual.Packs != old.Packs && applied.Packs == actual.Packs {
					baseline.Packs = old.Packs
				}
			}
			if r.Operation == "reconcile" || r.direct() && prior.ProductID == 0 && actual.ID != 0 {
				baseline.Rich = false
				baseline.Name = item.Data.V.Name
				baseline.Description = item.Data.V.Description
				baseline.Packs = int(item.Data.V.Packs)
			}
			_, err = Links.Upsert(tx, []db.Values{{"item_id": item.ID, "product_id": applied.ID, "baseline": db.NewJSON(baseline), "variant_ids": db.NewJSON(ids)}}, []string{"item_id"}, []string{"baseline", "variant_ids"})
			if err != nil {
				return err
			}
		}
		if _, err = Changes.WhereEq("run_id", r.ID).WhereEq("item_id", item.ID).Update(tx, db.Values{"state": "applied", "applied": db.NewJSON(applied), "message": warning}); err != nil {
			return err
		}
		return r.progress(tx, r.State, r.Cursor+1, r.Total, r.Message)
	})
	var invalid *web.InputError
	if errors.As(err, &invalid) {
		return r.reject(ctx, item.ID, fmt.Sprint(invalid.Fields))
	}
	if errors.Is(err, errConflict) || db.IsUniqueViolation(err) || errors.As(err, &invalid) {
		return r.reject(ctx, item.ID, "Dati incompatibili o modificati dopo l’anteprima")
	}
	return err
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)
var errConflict = errors.New("conflitto sul prodotto")

func (r Run) reject(ctx context.Context, id int64, msg string) error {
	return db.Transaction(ctx, func(tx context.Context) error {
		if _, err := Changes.WhereEq("run_id", r.ID).WhereEq("item_id", id).Update(tx, db.Values{"state": "error", "message": msg}); err != nil {
			return err
		}
		return r.progress(tx, r.State, r.Cursor+1, r.Total, r.Message)
	})
}
func save(ctx context.Context, before, next State, item Item) error {
	if before.ID != 0 && next.Status != "" && before.Status != next.Status {
		_, err := db.Table("catalog_products").WhereEq("id", before.ID).Update(ctx, db.Values{"status": next.Status, "revision": db.Raw("revision + 1"), "updated_at": date.Now(ctx)})
		return err
	}
	p := catalogimport.Product{Model: next.Model, BrandID: next.Brand, CategoryIDs: next.Categories, TaxClassID: next.Tax, Packs: next.Packs, MinimumQuantity: max(1, item.Data.V.Minimum), Slug: strings.ToLower(next.Model), NamedAxes: []string{"Colore", "Taglia"}, Translation: catalog.Translation{Name: next.Name, Description: next.Description}}
	if koala.Supported(item.Supplier) && !catalog.ValidSlug(p.Slug) {
		stem := strings.Trim(nonSlug.ReplaceAllString(p.Slug, "-"), "-")
		sum := sha256.Sum256([]byte(next.Model))
		p.Slug = fmt.Sprintf("%.140s-%x", stem, sum[:5])
	}
	if item.Supplier == "logica" {
		p.NamedAxes = []string{"Taglia"}
	}
	if (item.Supplier == "innova" || item.Supplier == "stamina" || koala.Supported(item.Supplier)) && len(item.Data.V.Variants) > 0 {
		colorOnly := true
		for _, v := range item.Data.V.Variants {
			if v.Size != "" || v.Color == "" {
				colorOnly = false
				break
			}
		}
		if colorOnly {
			p.NamedAxes = []string{"Colore"}
		}
	}
	now := date.Now(ctx)
	for _, sku := range slices.Sorted(maps.Keys(next.Variants)) {
		v := next.Variants[sku]
		old, exists := before.Variants[sku]
		if !exists {
			names := []string{v.Color, v.Size}[:len(p.NamedAxes)]
			if item.Supplier == "logica" {
				names = []string{v.Size}
			}
			p.Variants = append(p.Variants, catalogimport.Variant{SKU: sku, Stock: v.Stock, Price: fmt.Sprintf("%d.%02d", v.Price/100, v.Price%100), Active: true, ValueNames: names})
			continue
		}
		if reflect.DeepEqual(old, v) {
			continue
		}
		values := db.Values{"price_cents": v.Price, "image_key": v.Key, "media_id": v.Media, "revision": db.Raw("revision + 1"), "updated_at": now}
		if old.Stock != v.Stock {
			values["stock"] = v.Stock
			values["stock_revision"] = db.Raw("stock_revision + 1")
		}
		if _, err := db.Table("catalog_variants").WhereEq("id", old.ID).Update(ctx, values); err != nil {
			return err
		}
	}
	id := before.ID
	if id == 0 || len(p.Variants) > 0 {
		var err error
		id, err = catalogimport.SaveSupplierVariants(ctx, id, p)
		if err != nil {
			return err
		}
		for _, v := range p.Variants {
			if media := next.Variants[v.SKU].Media; media != nil {
				if _, err := db.Table("catalog_variants").WhereEq("product_id", id).WhereEq("sku", v.SKU).Update(ctx, db.Values{"media_id": media}); err != nil {
					return err
				}
			}
		}
	}
	if !slices.Equal(before.Gallery, next.Gallery) {
		gallery := db.Table("catalog_product_images")
		if _, err := gallery.WhereEq("product_id", id).Delete(ctx); err != nil {
			return err
		}
		for i, key := range next.Gallery {
			row := db.Values{"product_id": id, "position": i + 1}
			if raw, ok := strings.CutPrefix(key, "media:"); ok {
				media, err := strconv.ParseInt(raw, 10, 64)
				if err != nil {
					return err
				}
				row["media_id"] = media
			} else {
				row["image_key"] = key
			}
			if err := gallery.Insert(ctx, row); err != nil {
				return err
			}
		}
	}
	_, err := db.Table("catalog_products").WhereEq("id", id).Update(ctx, db.Values{"name": next.Name, "description": next.Description, "description_rich": next.Rich, "packs": next.Packs, "image_key": next.Key, "media_id": next.Media, "revision": db.Raw("revision + 1"), "updated_at": now})
	return err
}
