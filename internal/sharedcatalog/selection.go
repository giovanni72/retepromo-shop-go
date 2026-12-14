package sharedcatalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	k "app/internal/koalaprotocol"
)

type ImportOptions struct {
	Mode, Scan       string
	Offset           int
	Brands, Products []int64
	Images           []string
	Omit             map[int64][]string
	Category         int64
}
type Photo struct {
	Key, Group, Label, Path string
	Thumbnail               string `json:",omitempty"`
}
type candidate struct {
	brand  int64
	model  string
	photos []Photo
}
type selection struct {
	ImportOptions
	rows     map[int64]candidate
	category string
}

func photos(brand k.Brand, p k.Product) []Photo {
	list := []Photo{}
	add := func(key, group, label, path string) {
		if path != "" {
			list = append(list, Photo{Key: key, Group: group, Label: label, Path: path})
		}
	}
	add("logo", "logo", "Logo", brand.Logo)
	add("cover", "cover", "Copertina", p.Image)
	for i, path := range p.Gallery {
		add(fmt.Sprint("gallery:", i), "gallery", fmt.Sprint("Galleria ", i+1), path)
	}
	for _, v := range p.Variants {
		add(fmt.Sprint("variant:", v.ID), "variant", v.SKU+" "+v.Color+" "+v.Size, v.Image)
	}
	return list
}

func (c *Catalog) selection(ctx context.Context, supplier string, o ImportOptions) (*selection, error) {
	if o.Offset < 0 || o.Offset > 10000 || o.Offset != 0 && o.Mode != "photos" {
		return nil, ErrCorrection
	}
	switch o.Mode {
	case "full", "scan", "categories", "brands", "colors":
		if o.Scan != "" || len(o.Brands)+len(o.Products)+len(o.Images)+len(o.Omit) != 0 || o.Category != 0 {
			return nil, ErrCorrection
		}
		return nil, nil
	case "photos":
		if len(o.Products) != 1 || len(o.Images)+len(o.Omit) != 0 || o.Category != 0 {
			return nil, ErrCorrection
		}
	case "select":
	default:
		return nil, ErrCorrection
	}
	if !key.MatchString(o.Scan) || (len(o.Brands) == 0) == (len(o.Products) == 0) || len(o.Brands) > 1000 || len(o.Products) > 10000 {
		return nil, ErrCorrection
	}
	for i, g := range o.Images {
		if !slices.Contains([]string{"logo", "cover", "gallery", "variant"}, g) || slices.Contains(o.Images[:i], g) {
			return nil, ErrCorrection
		}
	}
	s := &selection{ImportOptions: o, rows: map[int64]candidate{}}
	if o.Category != 0 {
		if err := c.conn.Pool().QueryRowContext(ctx, "SELECT name FROM catalog_terms WHERE supplier=$1 AND kind='categories' AND source_id=$2", supplier, o.Category).Scan(&s.category); err != nil {
			return nil, ErrCorrection
		}
	}
	rows, err := c.conn.Pool().QueryContext(ctx, `SELECT original_id,brand,model,photos FROM catalog_import_preview WHERE supplier=$1 AND scan=$2 AND (brand=ANY($3::bigint[]) OR original_id=ANY($4::bigint[]))`, supplier, o.Scan, o.Brands, o.Products)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[int64]bool{}
	for rows.Next() {
		var id int64
		var row candidate
		var raw []byte
		if err = rows.Scan(&id, &row.brand, &row.model, &raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &row.photos); err != nil {
			return nil, err
		}
		s.rows[id] = row
		seen[row.brand] = true
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if len(o.Products) > 0 && len(o.Products) != len(s.rows) || len(o.Brands) > 0 && len(o.Brands) != len(seen) {
		return nil, ErrCorrection
	}
	for id, names := range o.Omit {
		row, ok := s.rows[id]
		if !ok {
			return nil, ErrCorrection
		}
		valid := map[string]bool{}
		for _, p := range row.photos {
			valid[p.Key] = true
		}
		for _, name := range names {
			if !valid[name] {
				return nil, ErrCorrection
			}
			delete(valid, name)
		}
	}
	return s, nil
}

func (c *Catalog) RunImport(ctx context.Context, conn k.Connector, f Feed, request string, o ImportOptions) (int, error) {
	if !c.writer || !key.MatchString(f.Supplier) || !key.MatchString(request) || len(f.Brands) == 0 || !currency.MatchString(f.Currency) {
		return 0, ErrCorrection
	}
	sel, err := c.selection(ctx, f.Supplier, o)
	if err != nil {
		return 0, err
	}
	switch o.Mode {
	case "scan":
		return c.scan(ctx, conn, f, request)
	case "categories", "brands", "colors":
		return c.importTerms(ctx, conn, f, o.Mode)
	case "photos", "select":
		needed := map[int64]bool{}
		for _, r := range sel.rows {
			needed[r.brand] = true
		}
		var brands []int64
		for _, id := range f.Brands {
			if needed[id] {
				brands = append(brands, id)
				delete(needed, id)
			}
		}
		if len(needed) > 0 {
			return 0, ErrCorrection
		}
		if o.Mode == "photos" {
			return c.thumbnails(ctx, conn, f, sel)
		}
		f.selection = sel
		f.Brands = brands
	}
	rev, err := c.Import(ctx, conn, f, request)
	if err != nil {
		return 0, err
	}
	if sel != nil {
		return len(sel.rows), nil
	}
	var count int
	err = c.conn.Pool().QueryRowContext(ctx, "SELECT count(*) FROM catalog_entries WHERE revision=$1", rev).Scan(&count)
	return count, err
}

func (b *batch) selectedProduct(ctx context.Context, brand k.Brand, p k.Product) error {
	if s := b.feed.selection; s != nil {
		row, ok := s.rows[p.ID]
		if !ok {
			return nil
		}
		if brand.ID != row.brand || row.model != p.Model || !slices.Equal(row.photos, photos(brand, p)) {
			return ErrCorrection
		}
	}
	return b.add(ctx, brand, p)
}

func (b *batch) chooseImages(ctx context.Context, item *Item) error {
	s := b.feed.selection
	p := &item.Product
	var raw []byte
	var prior Item
	err := b.tx.QueryRowContext(ctx, "SELECT body FROM catalog_entries JOIN catalog_objects ON digest=object_digest WHERE revision=$1 AND original_id=$2", b.previous, p.ID).Scan(&raw)
	if err == nil {
		if err = json.Unmarshal(raw, &prior); err != nil {
			return err
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if prior.Base != nil {
		prior = *prior.Base
	}
	if s.Category > 0 {
		item.Category = s.category
		item.CategoryID = s.Category
	} else if item.Category == "" {
		item.Category, item.CategoryID = prior.Category, prior.CategoryID
	}
	keep := func(path string) string {
		if a := prior.Assets[path]; a.Digest != "" {
			item.Assets[path] = a
			return path
		}
		return ""
	}
	enabled := func(group, key string) bool {
		return slices.Contains(s.Images, group) && !slices.Contains(s.Omit[p.ID], key)
	}
	if !enabled("logo", "logo") {
		item.Brand.Logo = ""
		if item.Brand.ID == prior.Brand.ID {
			item.Brand.Logo = keep(prior.Brand.Logo)
		}
	}
	if !enabled("cover", "cover") {
		p.Image = keep(prior.Product.Image)
	}
	var gallery []string
	if !slices.Contains(s.Images, "gallery") {
		for _, name := range prior.Product.Gallery {
			gallery = append(gallery, keep(name))
		}
	} else {
		for i, name := range p.Gallery {
			if enabled("gallery", fmt.Sprint("gallery:", i)) {
				gallery = append(gallery, name)
			} else if slices.Contains(prior.Product.Gallery, name) {
				gallery = append(gallery, keep(name))
			}
		}
	}
	p.Gallery = gallery
	previous := map[int64]string{}
	for _, v := range prior.Product.Variants {
		previous[v.ID] = v.Image
	}
	for i, v := range p.Variants {
		if !enabled("variant", fmt.Sprint("variant:", v.ID)) {
			p.Variants[i].Image = keep(previous[v.ID])
		}
	}
	return nil
}
