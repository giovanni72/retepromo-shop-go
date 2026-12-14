package sharedcatalog

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
)

type Bulk struct {
	IDs          []int64
	Field, Value string
}

func (b Bulk) publish(ctx context.Context, tx *sql.Tx, rev int64, request string) (int64, error) {
	if len(b.IDs) == 0 || len(b.IDs) > 500 {
		return 0, ErrCorrection
	}
	var next int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO catalog_events(source,supplier,request_id,published_at)
SELECT source,supplier,$1,published_at FROM catalog_events WHERE revision=$2 RETURNING revision`, request, rev).Scan(&next); err != nil {
		return 0, err
	}
	value := strings.TrimSpace(b.Value)
	if len(value) > 120 {
		return 0, ErrCorrection
	}
	for _, id := range b.IDs {
		var raw []byte
		var old string
		var item Item
		err := tx.QueryRowContext(ctx, `SELECT body,digest FROM catalog_entries JOIN catalog_objects ON digest=object_digest WHERE revision=$1 AND original_id=$2`, rev, id).Scan(&raw, &old)
		if err != nil || json.Unmarshal(raw, &item) != nil {
			return 0, ErrCorrection
		}
		if !item.Manual && item.Base == nil {
			if err = json.Unmarshal(raw, &item.Base); err != nil {
				return 0, err
			}
		}
		switch b.Field {
		case "draft", "published":
			item.Status = b.Field
		case "category":
			item.Category = value
			if err = tx.QueryRowContext(ctx, "SELECT CASE WHEN count(*)=1 THEN min(source_id) ELSE 0 END FROM catalog_terms JOIN catalog_events USING(supplier) WHERE revision=$1 AND kind='categories' AND name=$2", rev, value).Scan(&item.CategoryID); err != nil {
				return 0, err
			}
		case "attribute":
			if value == "" {
				return 0, ErrCorrection
			}
			if item.Editorial == nil {
				item.Editorial = &Editorial{}
			}
			item.Editorial.Attributes = strings.TrimSpace(item.Editorial.Attributes + "\n" + value)
		case "brand":
			if err = tx.QueryRowContext(ctx, `SELECT body#>>'{Brand,id}',body#>>'{Brand,name}',coalesce(body#>>'{Brand,logo}','') FROM catalog_entries JOIN catalog_objects ON digest=object_digest WHERE revision=$1 AND body#>>'{Brand,id}'=$2 UNION ALL SELECT source_id::text,name,'' FROM catalog_terms JOIN catalog_events USING(supplier) WHERE revision=$1 AND kind='brands' AND source_id::text=$2 LIMIT 1`, rev, value).Scan(&item.Brand.ID, &item.Brand.Name, &item.Brand.Logo); err != nil {
				return 0, err
			}
		case "list", "cost":
			value = strings.Replace(value, ",", ".", 1)
			if !amount.MatchString(value) {
				return 0, ErrCorrection
			}
			if b.Field == "cost" {
				item.Product.Price = value
			} else {
				item.List = value
			}
		default:
			return 0, ErrCorrection
		}
		raw, err = json.Marshal(item)
		if err != nil {
			return 0, err
		}
		digest := fmt.Sprintf("%x", sha256.Sum256(raw))
		if _, err = tx.ExecContext(ctx, "INSERT INTO catalog_objects VALUES($1,$2) ON CONFLICT DO NOTHING", digest, string(raw)); err != nil {
			return 0, err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO catalog_attachments SELECT $1,file_digest FROM catalog_attachments WHERE object_digest=$2 ON CONFLICT DO NOTHING", digest, old); err != nil {
			return 0, err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO catalog_entries SELECT $1,$2,$3,stock_at FROM catalog_entries WHERE revision=$4 AND original_id=$2", next, id, digest, rev); err != nil {
			return 0, err
		}
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO catalog_entries SELECT $1,original_id,object_digest,stock_at FROM catalog_entries WHERE revision=$2 AND NOT(original_id=ANY($3::bigint[]))", next, rev, b.IDs); err != nil {
		return 0, err
	}
	return next, tx.Commit()
}
