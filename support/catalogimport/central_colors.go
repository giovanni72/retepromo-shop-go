package catalogimport

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"

	"go.laravel.com/db"

	"app/support/catalog"
	"app/support/media"
)

// Position and name identify a value across shops. Only a brand link can map a brand ID.
type centralColor struct {
	Position int               `json:"position"`
	Name     string            `json:"name"`
	BrandID  *int64            `json:"brand_id"`
	Code     string            `json:"code"`
	HexCodes db.JSON[[]string] `json:"hex_codes"`
	ImageKey *string           `json:"image_key"`
	MediaID  *int64            `json:"-" db:"media_id"`
}

func exportColors(ctx context.Context, id int64, publish func(media.Reference) (*string, error)) ([]centralColor, error) {
	rows, err := db.Select[centralColor](ctx, `SELECT pc.position, v.name, c.brand_id, c.code, c.hex_codes, c.image_key, c.media_id
 FROM catalog_product_colors pc
 JOIN catalog_option_values v ON v.id=pc.value_id
 JOIN catalog_brand_colors c ON c.id=pc.color_id AND c.active
 WHERE pc.product_id=?`, id)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		c := &rows[i]
		if c.MediaID != nil {
			url, e := publish(media.Reference{MediaID: c.MediaID})
			if errors.Is(e, sql.ErrNoRows) || errors.Is(e, os.ErrNotExist) {
				// Keep a usable HEX fallback when a texture is unavailable.
				continue
			}
			if e != nil {
				return nil, e
			}
			thumbnail := strings.TrimSuffix(*url, "/original") + "/thumbnail"
			c.ImageKey = &thumbnail
		} else if c.ImageKey != nil && (!strings.HasPrefix(*c.ImageKey, "https://") || !catalog.ValidImage(*c.ImageKey)) {
			c.ImageKey = nil
		}
	}
	return rows, nil
}

func (p CentralProduct) saveColors(ctx context.Context, productID int64, refresh bool) error {
	var general, branded []centralColor
	for _, c := range p.Colors {
		if c.ImageKey == nil && len(c.HexCodes.V) == 0 {
			continue
		}
		if c.BrandID == nil {
			general = append(general, c)
		} else {
			branded = append(branded, c)
		}
	}
	if err := writeSwatches(ctx, productID, general, refresh, "(value_id) WHERE brand_id IS NULL"); err != nil {
		return err
	}
	return writeSwatches(ctx, productID, branded, refresh, "(value_id,brand_id) WHERE brand_id IS NOT NULL")
}

// One write per palette lets the catalog refresh its materialized colors once per batch.
func writeSwatches(ctx context.Context, productID int64, colors []centralColor, refresh bool, conflict string) error {
	if len(colors) == 0 {
		return nil
	}
	changed, err := db.Select[struct {
		ID       int64   `db:"id"`
		ImageKey *string `db:"image_key"`
	}](ctx, fmt.Sprintf(`INSERT INTO catalog_brand_colors AS c
 (value_id,brand_id,code,hex_codes,image_key,imported,from_central,created_at,updated_at)
 SELECT pc.value_id,b.brand_id,s.code,s.hex_codes,s.image_key,true,true,now(),now()
 FROM jsonb_to_recordset(?::jsonb) AS s(position int,name text,brand_id bigint,code text,hex_codes jsonb,image_key text)
 JOIN catalog_product_colors pc ON pc.product_id=? AND pc.position=s.position
 JOIN catalog_option_values v ON v.id=pc.value_id AND lower(v.name)=lower(s.name)
 JOIN catalog_products p ON p.id=pc.product_id
 LEFT JOIN catalog_central_brands b ON b.central_id=s.brand_id AND b.brand_id=p.brand_id
 WHERE s.brand_id IS NULL OR b.brand_id IS NOT NULL
 ORDER BY pc.value_id
 ON CONFLICT %s DO UPDATE SET code=excluded.code,hex_codes=excluded.hex_codes,image_key=excluded.image_key,updated_at=now()
 WHERE ? AND c.from_central AND c.active AND c.edited_at IS NULL
 AND (c.code,c.hex_codes,c.image_key) IS DISTINCT FROM (excluded.code,excluded.hex_codes,excluded.image_key)
 RETURNING id,image_key`, conflict), db.NewJSON(colors), productID, refresh)
	if err != nil || len(changed) == 0 {
		return err
	}
	ids := make([]int64, 0, len(changed))
	var rows []db.Values
	for _, row := range changed {
		ids = append(ids, row.ID)
		if row.ImageKey != nil {
			if hash := media.SharedHash(*row.ImageKey); hash != "" {
				rows = append(rows, db.Values{"color_id": row.ID, "digest": hash})
			}
		}
	}
	if _, err = grants.WhereIn("color_id", ids).Delete(ctx); err != nil {
		return err
	}
	if len(rows) > 0 {
		return grants.Insert(ctx, rows...)
	}
	return nil
}

// Check the final shop palette, including local overrides and intentional deactivations.
func (p CentralProduct) MissingColors(ctx context.Context) ([]string, error) {
	// A local list with the same name as a central color axis has no materialized swatches.
	return db.Select[string](ctx, `WITH linked AS (SELECT product_id FROM catalog_central_links WHERE central_id=?)
 SELECT v.name FROM linked l
 JOIN catalog_product_colors pc ON pc.product_id=l.product_id
 JOIN catalog_option_values v ON v.id=pc.value_id
 WHERE pc.color_id IS NULL
 UNION
 SELECT v.name FROM linked l
 JOIN catalog_product_options po ON po.product_id=l.product_id
 JOIN catalog_options o ON o.id=po.option_id
 JOIN catalog_variants cv ON cv.product_id=l.product_id AND cv.active
 JOIN catalog_option_values v ON v.id=(cv.value_ids ->> (po.position-1))::bigint
 WHERE o.kind <> 'color' AND (?::jsonb ->> (po.position-1))='color'
 ORDER BY 1`, p.ID, db.NewJSON(p.AxisKinds))
}
