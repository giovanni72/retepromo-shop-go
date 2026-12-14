package sharedcatalog

import (
	k "app/internal/koalaprotocol"
	"context"
	"encoding/json"
	"html"
	"slices"
	"strings"
	"unicode/utf8"
)

type Term struct {
	ID, Brand  int64
	Name, Code string
	Hex        []string
	Category   *k.Category
	Logo       string
}

func (c *Catalog) importTerms(ctx context.Context, conn k.Connector, f Feed, kind string) (int, error) {
	var terms []Term
	switch kind {
	case "categories":
		rows, err := conn.Categories(ctx, f.Database)
		if err != nil {
			return 0, err
		}
		parents := map[int64]int64{}
		for _, r := range rows {
			name := strings.TrimSpace(r.SelectedName)
			if name == "" {
				name = strings.TrimSpace(r.Italian.Name)
			}
			if name == "" {
				name = strings.TrimSpace(r.English.Name)
			}
			parents[r.ID] = 0
			if r.ParentID != nil {
				parents[r.ID] = *r.ParentID
			}
			terms = append(terms, Term{ID: r.ID, Name: name, Category: &r})
		}
		for id := range parents {
			for depth := 0; id != 0; depth++ {
				parent, ok := parents[id]
				if !ok || depth >= 16 {
					return 0, ErrCorrection
				}
				id = parent
			}
		}
	case "brands":
		rows, err := conn.BrandRows(ctx, f.Database, true)
		if err != nil {
			return 0, err
		}
		for _, r := range rows {
			if f.AllTerms || slices.Contains(f.Brands, r.ID) {
				terms = append(terms, Term{ID: r.ID, Brand: r.ID, Name: strings.TrimSpace(r.Name), Logo: r.Logo})
			}
		}
		if !f.AllTerms && len(terms) != len(f.Brands) {
			return 0, ErrCorrection
		}
	case "colors":
		rows, err := conn.BrandColors(ctx, f.Database)
		if err != nil {
			return 0, err
		}
		for _, r := range rows {
			hex := k.ColorLook(r.Hex)
			name := strings.TrimSpace(r.Name)
			if (f.AllTerms || slices.Contains(f.Brands, r.BrandID)) && len(hex) > 0 && name != "" && utf8.RuneCountInString(name) <= 80 {
				code := []rune(strings.TrimSpace(html.UnescapeString(r.Code)))
				terms = append(terms, Term{ID: int64(len(terms) + 1), Brand: r.BrandID, Name: name, Code: string(code[:min(40, len(code))]), Hex: hex})
			}
		}
	}
	if len(terms) == 0 {
		return 0, ErrCorrection
	}
	tx, err := c.conn.Pool().BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM catalog_terms WHERE supplier=$1 AND kind=$2", f.Supplier, kind); err != nil {
		return 0, err
	}
	for _, t := range terms {
		t.Name = html.UnescapeString(t.Name)
		if t.ID <= 0 || t.Name == "" || utf8.RuneCountInString(t.Name) > 120 {
			return 0, ErrCorrection
		}
		raw, err := json.Marshal(t)
		if err != nil {
			return 0, err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO catalog_terms VALUES($1,$2,$3,$4,$5,$6)", f.Supplier, kind, t.ID, t.Brand, t.Name, string(raw)); err != nil {
			return 0, err
		}
	}
	return len(terms), tx.Commit()
}

func (c *Catalog) Terms(ctx context.Context, supplier, kind string, brand int64) ([]Term, error) {
	rows, err := c.conn.Pool().QueryContext(ctx, "SELECT body FROM catalog_terms WHERE supplier=$1 AND kind=$2 AND ($3::bigint=0 OR brand=$3) ORDER BY name,source_id", supplier, kind, brand)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Term
	for rows.Next() {
		var t Term
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

type BrandLink struct {
	Supplier, Name string
	ID             int64
}

func (c *Catalog) Directory(ctx context.Context) ([]BrandLink, error) {
	rows, err := c.conn.Pool().QueryContext(ctx, `WITH latest AS (SELECT supplier,max(revision) revision FROM catalog_events WHERE published_at IS NOT NULL GROUP BY supplier), brands AS (
 SELECT supplier,source_id,name,0 priority FROM catalog_terms WHERE kind='brands'
 UNION ALL SELECT DISTINCT supplier,(body#>>'{Brand,id}')::bigint,body#>>'{Brand,name}',1 FROM latest JOIN catalog_entries USING(revision) JOIN catalog_objects ON digest=object_digest WHERE body->>'Status' IS DISTINCT FROM 'draft')
 SELECT supplier,source_id,name FROM (SELECT DISTINCT ON (supplier,source_id) * FROM brands ORDER BY supplier,source_id,priority,name) b ORDER BY lower(name),supplier`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []BrandLink
	for rows.Next() {
		var b BrandLink
		if err = rows.Scan(&b.Supplier, &b.ID, &b.Name); err != nil {
			return nil, err
		}
		result = append(result, b)
	}
	return result, rows.Err()
}
