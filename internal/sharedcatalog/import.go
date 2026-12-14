package sharedcatalog

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	k "app/internal/koalaprotocol"
	"app/support/media"
)

// The supplier mapping is explicit because a Koala manufacturer is a brand.
type Feed struct {
	AllTerms          bool `json:"all_terms"`
	selection         *selection
	ListPrices        map[int64]string   `json:"list_prices"`
	VariantListPrices map[int64]string   `json:"variant_list_prices"`
	Categories        map[int64]string   `json:"categories"`
	Currency          string             `json:"currency"`
	DocumentRoot      string             `json:"document_root"`
	Documents         map[int64][]string `json:"documents"`
	ExpectedProducts  int                `json:"expected_products"`

	Supplier string       `json:"supplier"`
	Brands   []int64      `json:"brands"`
	Database k.Database   `json:"database"`
	Files    k.FileServer `json:"files"`
}
type Asset struct {
	Digest    string
	Thumbnail string
}
type Editorial struct {
	Slug, SEOTitle, SEODescription, Attributes, Related, Categories string
}
type Item struct {
	CategoryID int64      `json:",omitempty"`
	Status     string     `json:",omitempty"`
	Base       *Item      `json:",omitempty"`
	LockPrices bool       `json:",omitempty"`
	Editorial  *Editorial `json:",omitempty"`
	Manual     bool       `json:",omitempty"`

	PublishedAt  time.Time        `json:"-"`
	List         string           `json:",omitempty"`
	VariantLists map[int64]string `json:",omitempty"`
	Category     string
	Currency     string
	Brand        k.Brand
	Product      k.Product
	Assets       map[string]Asset
}

var currency = regexp.MustCompile(`^[A-Z]{3}$`)
var key = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,95}$`)
var amount = regexp.MustCompile(`^[0-9]{1,14}([.][0-9]{1,12})?$`)

func validate(p k.Product) error {
	if p.ID < 1 || strings.TrimSpace(p.Model) == "" || utf8.RuneCountInString(p.Model) > 64 ||
		strings.TrimSpace(p.Italian.Name+p.English.Name) == "" || !amount.MatchString(p.Price) || p.Stock < 0 {
		return errors.New("scheda, costo o disponibilità non validi")
	}
	for _, t := range []k.Translation{p.Italian, p.English} {
		if utf8.RuneCountInString(t.Name) > 120 || utf8.RuneCountInString(t.Description) > 16000 {
			return errors.New("traduzione troncata")
		}
	}
	if p.Kind == "simple" && len(p.Variants) == 0 {
		return nil
	}
	if p.Kind != "configurable" || len(p.Variants) == 0 || len(p.Variants) > k.VariantLimit {
		return errors.New("varianti incomplete")
	}
	ids := map[int64]bool{}
	skus := map[string]bool{}
	for _, v := range p.Variants {
		sku := strings.ToUpper(strings.TrimSpace(v.SKU))
		if v.ID < 1 || ids[v.ID] || sku == "" || skus[sku] || utf8.RuneCountInString(sku) > 64 || !amount.MatchString(v.Price) || v.Stock < 0 ||
			utf8.RuneCountInString(v.Color) > 80 || utf8.RuneCountInString(v.Size) > 80 {
			return errors.New("identificativo, SKU, costo o disponibilità variante non validi")
		}
		ids[v.ID], skus[sku] = true, true
	}
	return nil
}

func put(ctx context.Context, tx *sql.Tx, data []byte, mime string) (string, error) {
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	_, err := tx.ExecContext(ctx, "INSERT INTO catalog_files VALUES($1,$2,$3) ON CONFLICT DO NOTHING", digest, mime, data)
	return digest, err
}

func storeAsset(ctx context.Context, tx *sql.Tx, name string, data []byte) (Asset, error) {
	file, copies, err := media.InspectFile(ctx, name, bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return Asset{}, err
	}
	var a Asset
	a.Digest, err = put(ctx, tx, data, file.ContentType)
	if err == nil {
		if thumb := copies.ThumbnailBytes(); len(thumb) > 0 {
			a.Thumbnail, err = put(ctx, tx, thumb, "image/png")
		}
	}
	return a, err
}

type batch struct {
	assigned  map[int64]Choice
	previous  int64
	overrides map[int64]Item
	tx        *sql.Tx
	revision  int64
	connector k.Connector
	feed      Feed
	loaded    map[string]Asset
	docs      *os.Root
	matched   int
	count     int
}

func (b *batch) add(ctx context.Context, brand k.Brand, p k.Product) error {
	if err := validate(p); err != nil {
		return fmt.Errorf("prodotto %d: %w", p.ID, err)
	}
	item := Item{Category: strings.TrimSpace(b.feed.Categories[p.ID]), Currency: b.feed.Currency, Brand: brand, Product: p, Assets: map[string]Asset{}}
	if category, ok := b.assigned[p.ID]; ok {
		item.CategoryID, item.Category = category.ID, category.Name
	}
	if b.feed.selection != nil {
		if err := b.chooseImages(ctx, &item); err != nil {
			return err
		}
		p, brand = item.Product, item.Brand
	}
	if list, ok := b.feed.ListPrices[p.ID]; ok {
		if !amount.MatchString(list) {
			return errors.New("listino vendita non valido")
		}
		item.List = list
	}
	for _, v := range p.Variants {
		if list, ok := b.feed.VariantListPrices[v.ID]; ok {
			if !amount.MatchString(list) {
				return errors.New("listino vendita variante non valido")
			}
			if item.VariantLists == nil {
				item.VariantLists = map[int64]string{}
			}
			item.VariantLists[v.ID] = list
		}
	}
	paths := append([]string{brand.Logo, p.Image}, p.Gallery...)
	for _, v := range p.Variants {
		paths = append(paths, v.Image)
	}
	for _, name := range paths {
		if name == "" || item.Assets[name].Digest != "" {
			continue
		}
		if !k.ValidImagePath(name) {
			return k.ErrFTPImageInvalid
		}
		a, ok := b.loaded[name]
		if !ok {
			data, err := b.connector.Download(ctx, b.feed.Files, name)
			if err != nil {
				return err
			}
			a, err = storeAsset(ctx, b.tx, name, data)
			if err != nil {
				return err
			}
			b.loaded[name] = a
		}
		item.Assets[name] = a
	}
	if docs, ok := b.feed.Documents[p.ID]; ok {
		b.matched++
		for _, name := range docs {
			if !k.ValidPath(name) || k.ValidImagePath(name) {
				return errors.New("percorso documento non valido")
			}
			data, err := readDocument(b.docs, name)
			if err != nil {
				return err
			}
			a, err := storeAsset(ctx, b.tx, name, data)
			if err != nil {
				return err
			}
			item.Assets[name] = a
		}
	}
	if prior, ok := b.overrides[p.ID]; ok {
		if err := mergeSupplier(&item, prior); err != nil {
			return err
		}
	}
	b.count++
	raw, err := json.Marshal(item)
	if err != nil {
		return err
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(raw))
	if _, err = b.tx.ExecContext(ctx, "INSERT INTO catalog_objects VALUES ($1,$2) ON CONFLICT DO NOTHING", digest, string(raw)); err != nil {
		return err
	}
	for _, a := range item.Assets {
		for _, file := range []string{a.Digest, a.Thumbnail} {
			if file == "" {
				continue
			}
			if _, err = b.tx.ExecContext(ctx, "INSERT INTO catalog_attachments VALUES($1,$2) ON CONFLICT DO NOTHING", digest, file); err != nil {
				return err
			}
		}
	}
	_, err = b.tx.ExecContext(ctx, "INSERT INTO catalog_entries VALUES($1,$2,$3)", b.revision, p.ID, digest)
	return err
}

func (b *batch) walk(ctx context.Context, visit func(context.Context, k.Brand, k.Product) error) error {
	brands, err := b.connector.BrandRows(ctx, b.feed.Database, true)
	if err != nil {
		return err
	}
	byID := map[int64]k.Brand{}
	for _, brand := range brands {
		byID[brand.ID] = brand
	}
	for _, id := range b.feed.Brands {
		brand, ok := byID[id]
		if !ok || id <= 0 || strings.TrimSpace(brand.Name) == "" || utf8.RuneCountInString(brand.Name) > 120 {
			return errors.New("marchio mancante o duplicato")
		}
		delete(byID, id)
		var cursor int64
		for {
			page, err := b.connector.Page(ctx, b.feed.Database, id, cursor, true)
			if err != nil {
				return err
			}
			if len(page.Rows) == 0 || len(page.Rows) > k.PageSize || (page.HasMore && len(page.Rows) != k.PageSize) {
				return errors.New("pagina vuota o non valida, pubblicazione interrotta")
			}
			for _, p := range page.Rows {
				if p.ID <= cursor {
					return errors.New("ordine prodotti incoerente")
				}
				if err = visit(ctx, brand, p); err != nil {
					return err
				}
				cursor = p.ID
			}
			if page.NextCursor != cursor {
				return errors.New("cursore Koala incoerente")
			}
			if !page.HasMore {
				break
			}
		}
	}
	return nil
}

func (c *Catalog) Import(ctx context.Context, connector k.Connector, feed Feed, request string) (int64, error) {
	if !c.writer || !key.MatchString(feed.Supplier) || !key.MatchString(request) || len(feed.Brands) == 0 || feed.ExpectedProducts < 0 || !currency.MatchString(feed.Currency) {
		return 0, errors.New("importazione non configurata")
	}
	tx, err := c.conn.Pool().BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	// Serialize writers so generated event IDs also follow commit order.
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(827462982114)"); err != nil {
		return 0, err
	}
	var rev int64
	err = tx.QueryRowContext(ctx, "SELECT revision FROM catalog_events WHERE source='koala' AND supplier=$1 AND request_id=$2", feed.Supplier, request).Scan(&rev)
	if err == nil {
		return rev, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	err = tx.QueryRowContext(ctx, "INSERT INTO catalog_events(source,supplier,request_id) VALUES('koala',$1,$2) RETURNING revision", feed.Supplier, request).Scan(&rev)
	if err != nil {
		return 0, err
	}
	b := batch{tx: tx, revision: rev, connector: connector, feed: feed, loaded: map[string]Asset{}}
	if len(feed.Documents) > 0 {
		if !filepath.IsAbs(feed.DocumentRoot) || filepath.Clean(feed.DocumentRoot) == "/" {
			return 0, errors.New("directory documenti non valida")
		}
		b.docs, err = os.OpenRoot(feed.DocumentRoot)
		if err != nil {
			return 0, err
		}
		defer b.docs.Close()
	}
	if err = b.loadOverrides(ctx); err != nil {
		return 0, err
	}
	if err = b.walk(ctx, b.selectedProduct); err != nil {
		return 0, err
	}
	if feed.selection != nil {
		if b.count != len(feed.selection.rows) {
			return 0, ErrCorrection
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO catalog_entries SELECT $1,original_id,object_digest,coalesce(stock_at,published_at) FROM catalog_entries JOIN catalog_events USING(revision) WHERE revision=$2 ON CONFLICT DO NOTHING`, rev, b.previous)
		if err != nil {
			return 0, err
		}
	} else if b.matched != len(feed.Documents) || (feed.ExpectedProducts > 0 && feed.ExpectedProducts != b.count) {
		return 0, errors.New("conteggio articoli o collegamenti ai documenti non corrispondenti")
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO catalog_retirements SELECT $1::bigint,original_id FROM catalog_entries
 WHERE revision=(SELECT max(revision) FROM catalog_events WHERE source='koala' AND supplier=$2 AND published_at IS NOT NULL)
 EXCEPT SELECT $1::bigint,original_id FROM catalog_entries WHERE revision=$1`, rev, feed.Supplier)
	if err != nil {
		return 0, err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE catalog_events SET published_at=clock_timestamp() WHERE revision=$1", rev); err != nil {
		return 0, err
	}
	return rev, tx.Commit()
}

func readDocument(root *os.Root, name string) ([]byte, error) {
	info, err := root.Stat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > media.MaxDocumentBytes {
		return nil, media.ErrFileFormat
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, media.MaxDocumentBytes+1))
}
