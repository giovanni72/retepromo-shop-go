package sharedcatalog

import (
	k "app/internal/koalaprotocol"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

type Form struct {
	Status       string
	LockPrices   bool
	Product      k.Product
	Brand        k.Brand
	Editorial    Editorial
	List         string
	VariantLists map[int64]string
	Category     string
}
type Correction struct {
	Import    bool
	Selection *ImportOptions
	Bulk      *Bulk
	Uploads   map[string][]byte
	Form      *Form
	Create    bool

	Supplier                                string
	Revision, ProductID                     int64
	Name, Description, Category, Cost, List string
	Variants                                []VariantPrice
}

type VariantPrice struct {
	ID         int64
	Cost, List string
}

var ErrCorrection = errors.New("scheda non valida o revisione superata")

func (edit Correction) apply(item *Item) error {
	if edit.Form != nil {
		return edit.full(item)
	}
	p := &item.Product
	name := strings.TrimSpace(edit.Name)
	if name == "" || len(edit.Variants) != len(p.Variants) || utf8.RuneCountInString(edit.Category) > 120 || edit.List != "" && !amount.MatchString(edit.List) {
		return ErrCorrection
	}
	p.Italian.Name = name
	p.Italian.Description = strings.TrimSpace(edit.Description)
	p.Price = edit.Cost
	if item.Category != strings.TrimSpace(edit.Category) {
		item.CategoryID = 0
	}
	item.Category = strings.TrimSpace(edit.Category)
	item.List = edit.List
	item.VariantLists = nil
	for i, v := range edit.Variants {
		if v.ID != p.Variants[i].ID || v.List != "" && !amount.MatchString(v.List) {
			return ErrCorrection
		}
		p.Variants[i].Price = v.Cost
		if v.List != "" {
			if item.VariantLists == nil {
				item.VariantLists = map[int64]string{}
			}
			item.VariantLists[v.ID] = v.List
		}
	}
	return validate(*p)
}

// Correct publishes an immutable snapshot using the same lock as Koala imports.
// The supplier timestamp must not make old stock look newly verified.
func (c *Catalog) Correct(ctx context.Context, edit Correction, actor, nonce string) (int64, error) {
	if !c.writer || !key.MatchString(edit.Supplier) || edit.Revision <= 0 || (edit.ProductID <= 0 && !edit.Create && edit.Bulk == nil) || edit.Create && edit.Form == nil || !key.MatchString(actor) || !key.MatchString(nonce) {
		return 0, ErrCorrection
	}
	tx, err := c.conn.Pool().BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(827462982114)"); err != nil {
		return 0, err
	}
	var raw []byte
	var old string
	var item Item
	var latest int64
	if err = tx.QueryRowContext(ctx, "SELECT max(revision) FROM catalog_events WHERE source='koala' AND supplier=$1 AND published_at IS NOT NULL", edit.Supplier).Scan(&latest); err != nil || latest != edit.Revision {
		return 0, ErrCorrection
	}
	if edit.Bulk != nil {
		return edit.Bulk.publish(ctx, tx, latest, "ops:"+actor+":"+nonce)
	}
	if edit.Create && edit.ProductID == 0 {
		err = tx.QueryRowContext(ctx, `SELECT body->>'Currency' FROM catalog_entries JOIN catalog_objects ON digest=object_digest WHERE revision=$1 LIMIT 1`, latest).Scan(&item.Currency)
		item.Assets = map[string]Asset{}
	} else {
		err = tx.QueryRowContext(ctx, `SELECT body,digest FROM catalog_entries JOIN catalog_objects ON digest=object_digest WHERE original_id=$1 AND revision=$2`, edit.ProductID, latest).Scan(&raw, &old)
		if err == nil {
			err = json.Unmarshal(raw, &item)
		}
	}
	if err != nil {
		return 0, err
	}
	if edit.Create {
		item.Manual = true
		item.Base = nil
		err = tx.QueryRowContext(ctx, `SELECT greatest(4000000000000,coalesce(max(original_id),0))+1 FROM catalog_entries JOIN catalog_events USING(revision) WHERE supplier=$1`, edit.Supplier).Scan(&edit.ProductID)
		if err != nil {
			return 0, err
		}
		item.Product.ID = edit.ProductID
	}
	if !item.Manual && item.Base == nil {
		var base Item
		if json.Unmarshal(raw, &base) != nil {
			return 0, ErrCorrection
		}
		item.Base = &base
	}
	if len(edit.Uploads) > 12 {
		return 0, ErrCorrection
	}
	total := 0
	for name, data := range edit.Uploads {
		total += len(data)
		if total > 5<<20 || edit.Form == nil || !k.ValidImagePath(name) || !strings.HasPrefix(name, fmt.Sprintf("central/%x.", sha256.Sum256(data))) || strings.Count(name, ".") != 1 {
			return 0, ErrCorrection
		}
		asset, e := storeAsset(ctx, tx, name, data)
		if e != nil {
			return 0, e
		}
		if item.Assets == nil {
			item.Assets = map[string]Asset{}
		}
		item.Assets[name] = asset
	}
	if item.Product.ID != edit.ProductID || edit.apply(&item) != nil {
		return 0, ErrCorrection
	}
	if item.CategoryID == 0 && item.Category != "" {
		err = tx.QueryRowContext(ctx, "SELECT CASE WHEN count(*)=1 THEN min(source_id) ELSE 0 END FROM catalog_terms WHERE supplier=$1 AND kind='categories' AND name=$2", edit.Supplier, item.Category).Scan(&item.CategoryID)
		if err != nil {
			return 0, err
		}
	}
	if edit.Form != nil {
		if item.Brand.ID == 0 {
			err = tx.QueryRowContext(ctx, "SELECT coalesce(min(source_id),0) FROM catalog_terms WHERE supplier=$1 AND kind='brands' AND lower(name)=lower($2)", edit.Supplier, item.Brand.Name).Scan(&item.Brand.ID)
			if err != nil {
				return 0, err
			}
		}
		if item.Brand.ID == 0 {
			err = tx.QueryRowContext(ctx, `SELECT coalesce(min((body#>>'{Brand,id}')::bigint) FILTER(WHERE lower(body#>>'{Brand,name}')=lower($2)),greatest(4000000000000,max((body#>>'{Brand,id}')::bigint))+1) FROM catalog_entries JOIN catalog_objects ON digest=object_digest WHERE revision=$1`, latest, item.Brand.Name).Scan(&item.Brand.ID)
			if err != nil {
				return 0, err
			}
		} else {
			err = tx.QueryRowContext(ctx, `SELECT body#>>'{Brand,name}',coalesce(body#>>'{Brand,logo}','') FROM catalog_entries JOIN catalog_objects ON digest=object_digest WHERE revision=$1 AND body#>>'{Brand,id}'=$2 UNION ALL SELECT name,'' FROM catalog_terms WHERE supplier=$3 AND kind='brands' AND source_id::text=$2 LIMIT 1`, latest, fmt.Sprint(item.Brand.ID), edit.Supplier).Scan(&item.Brand.Name, &item.Brand.Logo)
			if err != nil {
				return 0, err
			}
		}
		var duplicate bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM catalog_entries JOIN catalog_objects ON digest=object_digest WHERE revision=$1 AND original_id<>$2 AND lower(body#>>'{Product,model}')=lower($3))`, latest, edit.ProductID, item.Product.Model).Scan(&duplicate)
		if err != nil || duplicate {
			return 0, ErrCorrection
		}
	}
	raw, err = json.Marshal(item)
	if err != nil {
		return 0, err
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(raw))
	if digest == old {
		return 0, ErrCorrection
	}
	var next int64
	err = tx.QueryRowContext(ctx, `INSERT INTO catalog_events(source,supplier,request_id,published_at)
 SELECT source,supplier,$1,published_at FROM catalog_events WHERE revision=$2 RETURNING revision`, "ops:"+actor+":"+nonce, edit.Revision).Scan(&next)
	if err != nil {
		return 0, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO catalog_objects VALUES ($1,$2) ON CONFLICT DO NOTHING", digest, string(raw)); err != nil {
		return 0, err
	}
	for name := range edit.Uploads {
		a := item.Assets[name]
		for _, file := range []string{a.Digest, a.Thumbnail} {
			if file != "" {
				if _, err = tx.ExecContext(ctx, "INSERT INTO catalog_attachments VALUES($1,$2) ON CONFLICT DO NOTHING", digest, file); err != nil {
					return 0, err
				}
			}
		}
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO catalog_attachments SELECT $1,file_digest FROM catalog_attachments WHERE object_digest=$2 ON CONFLICT DO NOTHING`, digest, old); err != nil {
		return 0, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO catalog_entries SELECT $1,original_id,CASE WHEN original_id=$2 THEN $3 ELSE object_digest END,stock_at FROM catalog_entries WHERE revision=$4`, next, edit.ProductID, digest, edit.Revision); err != nil {
		return 0, err
	}
	if edit.Create {
		if _, err = tx.ExecContext(ctx, "INSERT INTO catalog_entries VALUES($1,$2,$3)", next, edit.ProductID, digest); err != nil {
			return 0, err
		}
	}
	return next, tx.Commit()
}

type Publication struct {
	Supplier           string
	Revision, Products int64
	Created, StockDate string
	Manual             bool
}

func (c *Catalog) Publications(ctx context.Context, history bool) ([]Publication, error) {
	source := `SELECT DISTINCT ON (supplier) * FROM catalog_events WHERE source='koala' AND published_at IS NOT NULL ORDER BY supplier,revision DESC`
	order := "supplier"
	if history {
		source = `SELECT * FROM catalog_events WHERE source='koala' AND published_at IS NOT NULL ORDER BY revision DESC LIMIT 50`
		order = "revision DESC"
	}
	rows, err := c.conn.Pool().QueryContext(ctx, `SELECT supplier,revision,(SELECT count(*) FROM catalog_entries e WHERE e.revision=r.revision),
 to_char(created_at AT TIME ZONE 'UTC','YYYY-MM-DD HH24:MI'),to_char(published_at AT TIME ZONE 'UTC','YYYY-MM-DD HH24:MI'),request_id LIKE 'ops:%'
 FROM (`+source+`) r ORDER BY `+order)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Publication{}
	for rows.Next() {
		var p Publication
		if err := rows.Scan(&p.Supplier, &p.Revision, &p.Products, &p.Created, &p.StockDate, &p.Manual); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

// OpenEditor permits appending snapshots only. Existing objects, images and
// published prices must not be mutable through this connection.
func OpenEditor(ctx context.Context, dsn string) (*Catalog, error) {
	c, err := Open(ctx, dsn, true)
	if err != nil {
		return nil, err
	}
	var safe bool
	err = c.conn.Pool().QueryRowContext(ctx, `SELECT NOT (rolsuper OR rolcreaterole OR rolcreatedb OR rolbypassrls OR rolreplication)
 AND NOT has_database_privilege(current_database(),'CREATE')
 AND NOT has_schema_privilege('public','CREATE')
 AND NOT EXISTS(SELECT 1 FROM pg_tables WHERE schemaname='public' AND (
 has_table_privilege(quote_ident(schemaname)||'.'||quote_ident(tablename),'DELETE,TRUNCATE')
 OR has_any_column_privilege(quote_ident(schemaname)||'.'||quote_ident(tablename),'UPDATE')
 OR (tablename NOT IN ('catalog_events','catalog_entries','catalog_objects','catalog_attachments','catalog_files','catalog_import_requests') AND has_any_column_privilege(quote_ident(schemaname)||'.'||quote_ident(tablename),'INSERT'))))
 AND (SELECT bool_and(has_table_privilege(t,'INSERT') AND has_table_privilege(t,'SELECT')) FROM unnest(ARRAY['catalog_events','catalog_objects','catalog_entries','catalog_attachments']) AS t)
 FROM pg_roles WHERE rolname=current_user`).Scan(&safe)
	if err != nil || !safe {
		c.Close()
		return nil, errors.New("serve un ruolo dedicato alla pubblicazione di revisioni")
	}
	return c, nil
}

func (edit Correction) full(item *Item) error {
	f := edit.Form
	if f.Status != "" {
		if f.Status != "draft" && f.Status != "published" {
			return ErrCorrection
		}
		item.Status = f.Status
	}
	item.LockPrices = f.LockPrices
	p := f.Product
	p.ID = item.Product.ID
	p.Model = strings.TrimSpace(p.Model)
	p.Kind = "simple"
	if len(p.Variants) > 0 {
		p.Kind = "configurable"
	}
	if validate(p) != nil || p.Minimum < 0 || p.Packs < 0 || f.Brand.ID < 0 || strings.TrimSpace(f.Brand.Name) == "" || utf8.RuneCountInString(f.Brand.Name) > 120 || utf8.RuneCountInString(f.Category) > 120 || len(f.Editorial.Attributes) > 16000 || strings.Count(f.Editorial.Attributes, "\n") >= 100 || len(f.Editorial.Related) > 1000 || utf8.RuneCountInString(f.Editorial.SEOTitle) > 120 || utf8.RuneCountInString(f.Editorial.SEODescription) > 255 || f.List != "" && !amount.MatchString(f.List) {
		return ErrCorrection
	}
	images := append([]string{p.Image}, p.Gallery...)
	lists := map[int64]string{}
	for _, v := range p.Variants {
		images = append(images, v.Image)
		if price := f.VariantLists[v.ID]; price != "" {
			if !amount.MatchString(price) {
				return ErrCorrection
			}
			lists[v.ID] = price
		}
	}
	for _, name := range images {
		if name != "" && (item.Assets[name].Digest == "" || !k.ValidImagePath(name)) {
			return ErrCorrection
		}
	}
	if f.Brand.ID != item.Brand.ID {
		item.Brand.Logo = ""
	}
	item.Brand.ID, item.Brand.Name = f.Brand.ID, strings.TrimSpace(f.Brand.Name)
	if item.Category != strings.TrimSpace(f.Category) {
		item.CategoryID = 0
	}
	item.Product, item.Category, item.Editorial, item.List, item.VariantLists = p, strings.TrimSpace(f.Category), &f.Editorial, f.List, lists
	return nil
}
