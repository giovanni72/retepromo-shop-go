package customization

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	p "app/internal/configprotocol"
	"go.laravel.com/db"
)

// Snapshot reads one product and its price matrix in a single PostgreSQL snapshot.
// No customer identifiers, attachments or database handles cross the socket.
func Snapshot(ctx context.Context, id int64) (p.Catalog, error) {
	rows, err := db.Select[struct{ Data db.JSON[p.Catalog] }](ctx, `
 SELECT jsonb_build_object(
 'ProductID',product.id,'Revision',product.revision,
 'HasOptions',EXISTS(SELECT FROM catalog_product_options WHERE product_id=product.id),
 'HasVariants',EXISTS(SELECT FROM catalog_variants WHERE product_id=product.id AND active),
 'ArtworkRequired',(SELECT artwork_required FROM shop_checkout_settings WHERE id=1),
 'CodeID',c.id,'CodeRevision',c.revision,'CodeActive',c.active,'Minimum',a.minimum,
 'Tiers',(SELECT jsonb_agg(jsonb_build_object('ID',id,'Revision',revision,'Minimum',minimum,'Active',active) ORDER BY minimum) FROM print_tiers),
 'Combinations',(SELECT jsonb_agg(jsonb_build_object(
 'Active',b.active,'TypeActive',t.active,'PositionActive',pos.active,'SupportsFormat',t.supports_format,
 'Revision',b.revision,'TypeRevision',t.revision,'PositionRevision',pos.revision,
 'Excluded',EXISTS(SELECT FROM product_print_exclusions e WHERE e.product_id=product.id AND e.combination_id=b.id),
 'Offer',jsonb_build_object('combination_id',b.id,'type_id',t.id,'technique',t.name,
 'position_id',pos.id,'position',pos.name,'position_code',pos.code,'position_image',pos.image,
 'allows_upload',pos.allows_upload,'a3_percent_bp',pos.a3_percent_bp,
 'guaranteed_quantity',b.guaranteed_quantity,'guaranteed_cents',b.guaranteed_cents),
 'Prices',(SELECT jsonb_agg(to_jsonb(r) ORDER BY tier_id) FROM print_prices r WHERE r.combination_id=b.id)
 ) ORDER BY pos.sort_order,pos.id,t.sort_order,t.id)
 FROM print_combinations b JOIN print_types t ON t.id=b.type_id JOIN print_positions pos ON pos.id=b.position_id
 WHERE b.code_id=c.id)) AS data
 FROM catalog_products product LEFT JOIN product_print_codes a ON a.product_id=product.id
 LEFT JOIN print_codes c ON c.id=a.code_id WHERE product.id=?`, id)
	if err != nil || len(rows) == 0 {
		return p.Catalog{}, err
	}
	return rows[0].Data.V, nil
}

// Revision binds the exact selection and ordinary price sources to the print catalog.
// The cart still recomputes taxes and all totals independently.
func Revision(c p.Catalog, quantities map[int64]int, variants []p.Variant) string {
	revisions := map[int64]int64{}
	for _, v := range variants {
		revisions[v.ID] = v.Revision
	}
	data, _ := json.Marshal(struct {
		Rules      int
		Catalog    p.Catalog
		Quantities map[int64]int
		Revisions  map[int64]int64
	}{p.Version, c, quantities, revisions})
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func CurrentRevision(ctx context.Context, id int64, quantities map[int64]int) (string, error) {
	ids := make([]int64, 0, len(quantities))
	for id := range quantities {
		ids = append(ids, id)
	}

	variants, err := db.Table("catalog_variants").WhereEq("product_id", id).WhereEq("active", true).WhereRaw("id IN (SELECT value::bigint FROM jsonb_array_elements_text(?::jsonb))", db.NewJSON(ids)).Select("id", "revision").OrderBy("id").SharedLock().Get[p.Variant](ctx)
	if err != nil {
		return "", err
	}
	snapshot, err := Snapshot(ctx, id)
	if err != nil {
		return "", err
	}
	return Revision(snapshot, quantities, variants), nil
}
