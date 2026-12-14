package sharedcatalog

import (
	"context"
	"encoding/json"
	"strings"
)

type readerKey struct{}

func WithReader(ctx context.Context, c *Catalog) context.Context {
	if c == nil || c.writer {
		return ctx
	}
	return context.WithValue(ctx, readerKey{}, c)
}
func Reader(ctx context.Context) *Catalog { c, _ := ctx.Value(readerKey{}).(*Catalog); return c }

type Filters struct {
	Supplier string            `json:"supplier"`
	Brand    int64             `json:"brand"`
	Category string            `json:"category"`
	Search   string            `json:"q"`
	Advanced map[string]string `json:"advanced"`
	Page     int               `json:"page"`
}
type Choice struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}
type Option struct {
	ID    int64  `json:"id"`
	SKU   string `json:"sku"`
	Color string `json:"color"`
	Size  string `json:"size"`
}
type Summary struct {
	Photos   []Photo  `json:"photos,omitempty"`
	ID       int64    `json:"id"`
	Model    string   `json:"model"`
	Name     string   `json:"name"`
	Brand    string   `json:"brand"`
	Cost     string   `json:"cost"`
	Currency string   `json:"currency"`
	Variants []Option `json:"variants"`
}
type Results struct {
	BrandColors    int         `json:"brand_colors"`
	Directory      []BrandLink `json:"directory"`
	ImportedBrands []int64     `json:"imported_brands"`
	TreeSize       int         `json:"tree_size"`
	Suppliers      []string    `json:"suppliers"`
	Brands         []Choice    `json:"brands"`
	Categories     []string    `json:"categories"`
	Revision       int64       `json:"revision"`
	Items          []Summary   `json:"items"`
	Total          int
	Modified       map[int64]string
	More           bool `json:"more"`
}

const PageSize = 25

func (c *Catalog) Browse(ctx context.Context, f *Filters) (Results, error) {
	out := Results{Suppliers: []string{}, Brands: []Choice{}, Categories: []string{}, Items: []Summary{}}
	pool := c.conn.Pool()
	rows, err := pool.QueryContext(ctx, `SELECT supplier,max(revision) FROM (SELECT supplier,revision FROM catalog_events WHERE published_at IS NOT NULL UNION ALL SELECT DISTINCT supplier,0 FROM catalog_terms) sources GROUP BY supplier ORDER BY EXISTS(SELECT FROM catalog_terms t WHERE t.supplier=sources.supplier) DESC,supplier`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var supplier string
		var revision int64
		if err := rows.Scan(&supplier, &revision); err != nil {
			return out, err
		}
		out.Suppliers = append(out.Suppliers, supplier)
		if f.Supplier == "" {
			f.Supplier = supplier
		}
		if supplier == f.Supplier {
			out.Revision = revision
		}
	}
	if rows.Err() != nil || f.Supplier == "" {
		return out, rows.Err()
	}
	out.Directory, err = c.Directory(ctx)
	if err != nil {
		return out, err
	}
	facets, err := pool.QueryContext(ctx, `SELECT DISTINCT (body->'Brand'->>'id')::bigint,body->'Brand'->>'name',COALESCE(body->>'Category','') FROM catalog_entries JOIN catalog_objects ON digest=object_digest WHERE revision=$1 ORDER BY 2,3`, out.Revision)
	if err != nil {
		return out, err
	}
	defer facets.Close()
	brands := map[int64]bool{}
	categories := map[string]bool{}
	for facets.Next() {
		var b Choice
		var category string
		if err := facets.Scan(&b.ID, &b.Name, &category); err != nil {
			return out, err
		}
		if !brands[b.ID] {
			out.Brands = append(out.Brands, b)
			brands[b.ID] = true
		}
		if category != "" && !categories[category] {
			out.Categories = append(out.Categories, category)
			categories[category] = true
		}
	}
	if err = facets.Err(); err != nil {
		return out, err
	}
	if f.Brand > 0 {
		if err = pool.QueryRowContext(ctx, "SELECT count(*) FROM catalog_terms WHERE supplier=$1 AND kind='colors' AND brand=$2", f.Supplier, f.Brand).Scan(&out.BrandColors); err != nil {
			return out, err
		}
	}
	names, err := pool.QueryContext(ctx, "SELECT name FROM catalog_terms WHERE supplier=$1 AND kind='categories' ORDER BY name", f.Supplier)
	if err != nil {
		return out, err
	}
	defer names.Close()
	for names.Next() {
		var name string
		if err = names.Scan(&name); err != nil {
			return out, err
		}
		out.TreeSize++
		if !categories[name] {
			categories[name] = true
			out.Categories = append(out.Categories, name)
		}
	}
	if err = names.Err(); err != nil {
		return out, err
	}
	terms, err := c.Terms(ctx, f.Supplier, "brands", 0)
	if err != nil {
		return out, err
	}
	for _, term := range terms {
		out.ImportedBrands = append(out.ImportedBrands, term.ID)
		if !brands[term.ID] {
			out.Brands = append(out.Brands, Choice{ID: term.ID, Name: term.Name})
		}
	}
	f.Page = max(1, min(1000000, f.Page))
	if f.Advanced != nil {
		return c.list(ctx, f, out)
	}
	products, err := pool.QueryContext(ctx, `SELECT body FROM catalog_entries JOIN catalog_objects ON digest=object_digest
 WHERE revision=$1 AND body->>'Status' IS DISTINCT FROM 'draft' AND ($2::bigint=0 OR (body->'Brand'->>'id')::bigint=$2)
 AND ($3::text='' OR body->>'Category'=$3)
 AND ($4::text='' OR lower(coalesce(body#>>'{Product,model}','')||' '||coalesce(body#>>'{Product,italian,name}','')||' '||coalesce(body#>>'{Product,english,name}','')) LIKE '%'||lower($4)||'%' ESCAPE '!')
 ORDER BY original_id LIMIT $5 OFFSET $6`, out.Revision, f.Brand, f.Category, strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(strings.TrimSpace(f.Search)), PageSize+1, (f.Page-1)*PageSize)
	if err != nil {
		return out, err
	}
	defer products.Close()
	for products.Next() {
		if len(out.Items) == PageSize {
			out.More = true
			break
		}
		var raw []byte
		if err := products.Scan(&raw); err != nil {
			return out, err
		}
		var item Item
		if err := json.Unmarshal(raw, &item); err != nil {
			return out, err
		}
		p := item.Product
		name := p.Italian.Name
		if name == "" {
			name = p.English.Name
		}
		row := Summary{ID: p.ID, Model: p.Model, Name: name, Brand: item.Brand.Name, Cost: p.Price, Currency: item.Currency, Variants: []Option{}}
		row.Photos = item.Pictures()
		for _, v := range p.Variants {
			row.Variants = append(row.Variants, Option{v.ID, v.SKU, v.Color, v.Size})
		}
		out.Items = append(out.Items, row)
	}
	return out, products.Err()
}

func (c *Catalog) Latest(ctx context.Context, supplier string) (int64, error) {
	var rev int64
	err := c.conn.Pool().QueryRowContext(ctx, "SELECT COALESCE(max(revision),0) FROM catalog_events WHERE source='koala' AND supplier=$1 AND published_at IS NOT NULL", supplier).Scan(&rev)
	return rev, err
}

func (c *Catalog) SyncPage(ctx context.Context, rev, after int64) ([]int64, map[int64]string, error) {
	rows, err := c.conn.Pool().QueryContext(ctx, "SELECT original_id,object_digest FROM catalog_entries JOIN catalog_objects ON digest=object_digest WHERE revision=$1 AND body->>'Status' IS DISTINCT FROM 'draft' AND original_id>$2 ORDER BY original_id LIMIT 100", rev, after)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	digests := map[int64]string{}
	var ids []int64
	for rows.Next() {
		var id int64
		var digest string
		if err := rows.Scan(&id, &digest); err != nil {
			return nil, nil, err
		}
		ids = append(ids, id)
		digests[id] = digest
	}
	return ids, digests, rows.Err()
}

// Image resolves only media attached to the requested supplier record.
func (c *Catalog) Image(ctx context.Context, rev, original int64, digest string) ([]byte, string, error) {
	var data []byte
	var mime string
	err := c.conn.Pool().QueryRowContext(ctx, `SELECT content,content_type FROM catalog_entries
 JOIN catalog_events USING(revision) JOIN catalog_attachments USING(object_digest)
 JOIN catalog_files ON digest=file_digest WHERE revision=$1 AND original_id=$2 AND digest=$3 AND published_at IS NOT NULL AND content_type LIKE 'image/%'`, rev, original, digest).Scan(&data, &mime)
	return data, mime, err
}

func (c *Catalog) Vocabulary(ctx context.Context, rev int64) (map[string][]string, error) {
	rows, err := c.conn.Pool().QueryContext(ctx, `WITH data AS (SELECT body FROM catalog_entries JOIN catalog_objects ON digest=object_digest WHERE revision=$1),options AS (SELECT jsonb_array_elements(nullif(body#>'{Product,variants}','null')) v FROM data)
SELECT DISTINCT kind,val FROM (SELECT 'color' kind,v->>'color' val FROM options UNION ALL SELECT 'size',v->>'size' FROM options UNION ALL SELECT 'attribute',regexp_split_to_table(body#>>'{Editorial,Attributes}',chr(10)) FROM data) a WHERE coalesce(val,'')<>'' ORDER BY 1,2`, rev)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var kind, v string
		if err = rows.Scan(&kind, &v); err != nil {
			return nil, err
		}
		out[kind] = append(out[kind], v)
	}
	return out, rows.Err()
}

func (c *Catalog) RelatedIDs(ctx context.Context, rev int64, codes string) ([]int64, error) {
	var models []string
	for code := range strings.SplitSeq(codes, ",") {
		if v := strings.TrimSpace(code); v != "" {
			models = append(models, v)
		}
	}
	rows, err := c.conn.Pool().QueryContext(ctx, `SELECT original_id FROM catalog_entries JOIN catalog_objects ON digest=object_digest WHERE revision=$1 AND body#>>'{Product,model}'=ANY($2::text[]) AND body->>'Status' IS DISTINCT FROM 'draft' ORDER BY original_id LIMIT 100`, rev, models)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
