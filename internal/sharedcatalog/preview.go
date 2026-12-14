package sharedcatalog

import (
	k "app/internal/koalaprotocol"
	"app/support/media"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path"
	"strings"
)

type Preview struct {
	Scan                              string
	Brands                            []SourceBrand
	Products                          []SourceProduct
	Total                             int
	Photos                            []Photo
	Thumbnails                        map[string][]byte
	Categories, Manufacturers, Colors []Term
}
type SourceBrand struct {
	ID    int64
	Name  string
	Count int
}
type SourceProduct struct {
	ID, Brand                   int64
	Model, Name, Cost, Currency string
	Variants, Photos            int
}

func (c *Catalog) scan(ctx context.Context, conn k.Connector, f Feed, request string) (int, error) {
	tx, err := c.conn.Pool().BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM catalog_import_preview WHERE supplier=$1", f.Supplier); err != nil {
		return 0, err
	}
	b := batch{feed: f, connector: conn}
	err = b.walk(ctx, func(ctx context.Context, brand k.Brand, p k.Product) error {
		name := p.Italian.Name
		if name == "" {
			name = p.English.Name
		}
		skus := []string{}
		for _, v := range p.Variants {
			skus = append(skus, v.SKU)
		}
		raw, err := json.Marshal(photos(brand, p))
		if err != nil {
			return err
		}
		b.count++
		_, err = tx.ExecContext(ctx, "INSERT INTO catalog_import_preview(supplier,scan,brand,brand_name,original_id,model,name,sku,cost,currency,variants,photos) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)", f.Supplier, request, brand.ID, brand.Name, p.ID, p.Model, name, strings.Join(skus, " "), p.Price, f.Currency, len(p.Variants), string(raw))
		return err
	})
	if err != nil {
		return 0, err
	}
	return b.count, tx.Commit()
}

func (c *Catalog) thumbnails(ctx context.Context, conn k.Connector, f Feed, s *selection) (int, error) {
	id := s.Products[0]
	thumbs := map[string][]byte{}
	total := 0
	for i, p := range s.rows[id].photos {
		if i < s.Offset || i >= s.Offset+12 || !k.ValidImagePath(p.Path) {
			continue
		}
		data, err := conn.Download(ctx, f.Files, p.Path)
		if err != nil {
			return 0, err
		}
		_, copies, err := media.InspectFile(ctx, p.Path, bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return 0, err
		}
		thumb := copies.ThumbnailBytes()
		total += len(thumb)
		if total > 6<<20 || len(thumb) == 0 {
			return 0, ErrCorrection
		}
		thumbs[p.Key] = thumb
	}
	if len(thumbs) == 0 {
		return 0, ErrCorrection
	}
	raw, err := json.Marshal(thumbs)
	if err != nil {
		return 0, err
	}
	_, err = c.conn.Pool().ExecContext(ctx, "UPDATE catalog_import_preview SET previews=$1 WHERE supplier=$2 AND scan=$3 AND original_id=$4", string(raw), f.Supplier, s.Scan, id)
	return len(thumbs), err
}

func (c *Catalog) Preview(ctx context.Context, f Filters, id int64) (*Preview, error) {
	v := &Preview{}
	var err error
	if v.Categories, err = c.Terms(ctx, f.Supplier, "categories", 0); err != nil {
		return nil, err
	}
	for i := range v.Categories {
		if v.Categories[i].Category == nil {
			return nil, ErrCorrection
		}
		v.Categories[i].Category.Italian.Description = ""
		v.Categories[i].Category.English.Description = ""
	}
	if v.Manufacturers, err = c.Terms(ctx, f.Supplier, "brands", 0); err != nil {
		return nil, err
	}
	if f.Category == "colors" {
		if v.Colors, err = c.Terms(ctx, f.Supplier, "colors", f.Brand); err != nil {
			return nil, err
		}
	}
	pool := c.conn.Pool()
	rows, err := pool.QueryContext(ctx, "SELECT scan,brand,brand_name,count(*) FROM catalog_import_preview WHERE supplier=$1 GROUP BY scan,brand,brand_name ORDER BY brand_name", f.Supplier)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var b SourceBrand
		if err = rows.Scan(&v.Scan, &b.ID, &b.Name, &b.Count); err != nil {
			return nil, err
		}
		v.Brands = append(v.Brands, b)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if v.Scan == "" {
		return v, nil
	}
	if id > 0 {
		var raw, thumbs []byte
		err = pool.QueryRowContext(ctx, "SELECT photos,previews FROM catalog_import_preview WHERE supplier=$1 AND original_id=$2 AND scan=$3", f.Supplier, id, v.Scan).Scan(&raw, &thumbs)
		if err == nil {
			if err = json.Unmarshal(raw, &v.Photos); err != nil {
				return nil, err
			}
			for i, p := range v.Photos {
				v.Photos[i].Path = path.Base(p.Path)
			}
			if err = json.Unmarshal(thumbs, &v.Thumbnails); err != nil {
				return nil, err
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
	}
	products, err := pool.QueryContext(ctx, `SELECT original_id,brand,model,name,cost,currency,variants,jsonb_array_length(photos),count(*) OVER() FROM catalog_import_preview WHERE supplier=$1 AND scan=$2 AND ($3::bigint=0 OR brand=$3) AND position(lower($4) in lower(model||' '||name||' '||sku||' '||original_id::text))>0 ORDER BY original_id LIMIT 20 OFFSET $5`, f.Supplier, v.Scan, f.Brand, f.Search, (max(1, f.Page)-1)*20)
	if err != nil {
		return nil, err
	}
	defer products.Close()
	for products.Next() {
		var p SourceProduct
		if err = products.Scan(&p.ID, &p.Brand, &p.Model, &p.Name, &p.Cost, &p.Currency, &p.Variants, &p.Photos, &v.Total); err != nil {
			return nil, err
		}
		v.Products = append(v.Products, p)
	}
	return v, products.Err()
}
