package catalogimport

import (
	"context"
	"encoding/json"

	"go.laravel.com/db"
)

// Only automatically reusable, safe schedules have a nonempty stamp. Lock the
// local product while checking its revision, just as a full update would.
func advanceUnchanged(ctx context.Context, s Supplier, rev int64, stamps map[int64]string) (map[int64]bool, error) {
	reused := map[int64]bool{}
	if len(stamps) == 0 || s.Synced == 0 {
		return reused, nil
	}
	raw, err := json.Marshal(stamps)
	if err != nil {
		return nil, err
	}
	rows, err := db.Select[struct{ OriginalID, ProductID int64 }](ctx, `SELECT o.original_id,o.product_id
 FROM jsonb_each_text(?::jsonb) i
 JOIN shop_offers o ON o.original_id=i.key::bigint AND o.supplier=?
 JOIN shop_offer_sync m ON m.product_id=o.product_id AND m.stamp=i.value
 JOIN catalog_products p ON p.id=o.product_id AND p.revision=m.product_revision
 WHERE o.enabled AND NOT o.retired AND o.revision=? ORDER BY p.id FOR UPDATE OF p,o`, string(raw), s.Code, s.Synced)
	if err != nil || len(rows) == 0 {
		return reused, err
	}
	var products []int64
	for _, row := range rows {
		reused[row.OriginalID] = true
		products = append(products, row.ProductID)
	}
	if _, err := offers.WhereIn("product_id", products).Update(ctx, db.Values{"revision": rev}); err != nil {
		return nil, err
	}
	// A signature refers to one proposal revision only. Applied safe schedules
	// need no approval and must not carry a signature from the previous revision.
	_, err = db.Table("shop_selling_prices").WhereIn("product_id", products).WhereEq("revision", s.Synced).WhereEq("state", "applied").Update(ctx, db.Values{"revision": rev, "signature": ""})
	return reused, err
}

func recordPage(ctx context.Context, supplier string, rev, cursor int64, processed, reused int, stamps map[int64]string) error {
	if len(stamps) > 0 {
		raw, err := json.Marshal(stamps)
		if err != nil {
			return err
		}
		_, err = db.Exec(ctx, `INSERT INTO shop_offer_sync(product_id,product_revision,stamp)
 SELECT o.product_id,p.revision,i.value FROM jsonb_each_text(?::jsonb) i
 JOIN shop_offers o ON o.original_id=i.key::bigint AND o.supplier=?
 JOIN catalog_products p ON p.id=o.product_id
 ON CONFLICT(product_id) DO UPDATE SET product_revision=excluded.product_revision,stamp=excluded.stamp`, string(raw), supplier)
		if err != nil {
			return err
		}
	}
	_, err := db.Exec(ctx, `INSERT INTO shop_sync_status AS t(supplier,revision,processed,reused,started_at,updated_at)
 VALUES(?,?,?,?,now(),clock_timestamp()) ON CONFLICT(supplier) DO UPDATE SET
 revision=excluded.revision,failed=false,updated_at=clock_timestamp(),
 started_at=CASE WHEN ? OR t.revision<>excluded.revision THEN now() ELSE t.started_at END,
 processed=excluded.processed+CASE WHEN ? OR t.revision<>excluded.revision THEN 0 ELSE t.processed END,
 reused=excluded.reused+CASE WHEN ? OR t.revision<>excluded.revision THEN 0 ELSE t.reused END`, supplier, rev, processed, reused, cursor == 0, cursor == 0, cursor == 0)
	return err
}
