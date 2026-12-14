package platform

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"image"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	k "app/internal/koalaprotocol"
	"app/internal/sharedcatalog"
)

type testKoala struct {
	k.Connector
	image                          []byte
	calls                          int
	retired, interrupted, extended bool
}

func (f *testKoala) BrandRows(context.Context, k.Database, bool) ([]k.Brand, error) {
	return []k.Brand{{ID: 7, Name: "Marca"}}, nil
}
func (f *testKoala) Page(_ context.Context, _ k.Database, brand, cursor int64, images bool) (k.ProductPage, error) {
	f.calls++
	if cursor != 0 {
		return k.ProductPage{}, errors.New("source interrupted")
	}
	p := k.Product{ID: 99, Model: "M", Kind: "configurable", Italian: k.Translation{Name: "Maglia"}, Price: "10.12340", Image: "catalog/front.png", Gallery: []string{"catalog/other.png"}, Variants: []k.Variant{{ID: 74, SKU: "M-B", Size: "M", Stock: 10, Active: true, Price: "11.50"}, {ID: 76, SKU: "S-B", Size: "S", Stock: 12, Active: true, Price: "11.50"}}}
	if f.extended {
		p.Italian.Name = "Nuovo titolo"
		p.Variants[0].Price = "16.00"
		p.Variants = append(p.Variants, k.Variant{ID: 75, SKU: "L-B", Size: "L", Price: "9.80", Active: true})
	}
	rows := []k.Product{p}
	if !f.retired {
		p.ID = 100
		p.Model = "M2"
		p.Variants = nil
		p.Kind = "simple"
		rows = append(rows, p)
	}
	if f.interrupted {
		for len(rows) < k.PageSize {
			p.ID++
			rows = append(rows, p)
		}
	}
	return k.ProductPage{Rows: rows, NextCursor: p.ID, HasMore: f.interrupted}, nil
}
func (f *testKoala) Download(context.Context, k.FileServer, string) ([]byte, error) {
	return f.image, nil
}

func prepareCatalog(t *testing.T, r *Registry, dsn string) (int64, int64) {
	t.Helper()
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := r.conn.Pool().ExecContext(ctx, "CREATE DATABASE retepromo_catalog_test TEMPLATE template0")
	check(err)
	dsn = strings.Replace(dsn, "/retepromo_platform_test?", "/retepromo_catalog_test?", 1)
	catalog, err := sharedcatalog.Open(ctx, dsn, true)
	check(err)
	defer catalog.Close()
	check(catalog.Init(ctx))
	admin, err := pgx.Connect(ctx, dsn)
	check(err)
	defer admin.Close(ctx)
	password := rand.Text()
	_, err = admin.Exec(ctx, "CREATE ROLE catalog_test_reader LOGIN PASSWORD '"+password+"';GRANT CONNECT ON DATABASE retepromo_catalog_test TO catalog_test_reader;GRANT SELECT ON catalog_events,catalog_entries,catalog_objects,catalog_files,catalog_attachments,catalog_retirements,catalog_terms,catalog_shared_variants TO catalog_test_reader")
	check(err)
	addr, err := url.Parse(dsn)
	check(err)
	addr.User = url.UserPassword("catalog_test_reader", password)
	for _, table := range []string{"catalog_import_preview", "catalog_import_requests"} {
		_, err = admin.Exec(ctx, "GRANT SELECT(supplier) ON "+table+" TO catalog_test_reader")
		check(err)
		if leaked, e := sharedcatalog.Open(ctx, addr.String(), false); e == nil {
			leaked.Close()
			t.Fatal("accesso privato consentito", table)
		}
		_, err = admin.Exec(ctx, "REVOKE SELECT(supplier) ON "+table+" FROM catalog_test_reader")
		check(err)
	}
	r.catalog, err = sharedcatalog.Open(ctx, addr.String(), false)
	check(err)
	t.Cleanup(func() { r.catalog.Close() })
	var img bytes.Buffer
	check(png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 2, 2))))
	source := &testKoala{image: img.Bytes()}
	root := t.TempDir()
	for _, name := range []string{"a.pdf", "b.pdf"} {
		check(os.WriteFile(filepath.Join(root, name), []byte("%PDF-1.4\n%%EOF"), 0600))
	}
	feed := sharedcatalog.Feed{VariantListPrices: map[int64]string{74: "20", 76: "20"}, Categories: map[int64]string{99: "Sport"}, Currency: "EUR", ExpectedProducts: 2, DocumentRoot: root, Documents: map[int64][]string{99: {"a.pdf", "b.pdf"}}, Supplier: "supplier", Brands: []int64{7}}
	first, err := catalog.Import(ctx, source, feed, "start")
	check(err)
	again, err := catalog.Import(ctx, source, feed, "start")
	check(err)
	if again != first || source.calls != 1 {
		t.Fatal("duplicate import")
	}
	source.interrupted = true
	if _, err = catalog.Import(ctx, source, feed, "partial"); err == nil {
		t.Fatal("partial publication")
	}
	if source.calls != 3 {
		t.Fatal("interruption on second page not exercised")
	}
	events, err := r.catalog.Events(ctx, 0)
	check(err)
	if len(events) != 1 || events[0].Revision != first {
		t.Fatal("partial revision visible")
	}
	source.interrupted = false
	source.retired = true
	if _, err = catalog.Import(ctx, source, feed, "truncated"); err == nil {
		t.Fatal("truncated source accepted")
	}
	feed.ExpectedProducts = 1
	second, err := catalog.Import(ctx, source, feed, "next")
	check(err)
	old, err := r.catalog.Batch(ctx, first, []int64{99, 100})
	check(err)
	current, err := r.catalog.Batch(ctx, second, []int64{99, 100})
	check(err)
	if len(old) != 2 || len(current) != 1 || current[99].Product.Variants[0].ID != 74 || current[99].Product.Price != "10.12340" {
		t.Fatal("immutable history or original identity lost")
	}
	var retired, objects, files int
	check(admin.QueryRow(ctx, "SELECT (SELECT count(*) FROM catalog_retirements WHERE original_id=100),(SELECT count(*) FROM catalog_objects),(SELECT count(*) FROM catalog_files)").Scan(&retired, &objects, &files))
	a := current[99].Assets["catalog/front.png"]
	if a.Digest == "" || a.Thumbnail == "" || a != current[99].Assets["catalog/other.png"] || retired != 1 || objects != 2 || files > 3 || current[99].Assets["a.pdf"].Digest == "" || current[99].Assets["a.pdf"] != current[99].Assets["b.pdf"] {
		t.Fatal("content not deduplicated")
	}
	keys, err := r.catalog.VariantKeys(ctx, feed.Supplier, first, []int64{99})
	check(err)
	next, err := r.catalog.VariantKeys(ctx, feed.Supplier, second, []int64{99})
	check(err)
	foreign, err := r.catalog.VariantKeys(ctx, "another", second, []int64{99})
	check(err)
	if keys[99][74] < sharedcatalog.FirstSharedVariant || keys[99][74] != next[99][74] || next[99][76] == next[99][74] || len(foreign) != 0 {
		t.Fatal("identità variante non stabile o non isolata")
	}
	if err = r.catalog.Check(ctx, []int64{second + 1}); err == nil {
		t.Fatal("missing revision accepted")
	}
	return first, second
}

func extendCatalog(t *testing.T, dsn string) {
	t.Helper()
	ctx := t.Context()
	catalog, err := sharedcatalog.Open(ctx, strings.Replace(dsn, "/retepromo_platform_test?", "/retepromo_catalog_test?", 1), true)
	if err != nil {
		t.Fatal(err)
	}
	defer catalog.Close()
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	_, err = catalog.Import(ctx, &testKoala{image: img.Bytes(), retired: true, extended: true}, sharedcatalog.Feed{Supplier: "supplier", Brands: []int64{7}, Currency: "EUR", Categories: map[int64]string{99: "Sport"}}, "extended")
	if err != nil {
		t.Fatal(err)
	}

	rev, err := catalog.Latest(ctx, "supplier")
	if err != nil {
		t.Fatal(err)
	}
	items, err := catalog.AdminBatch(ctx, rev, []int64{99, 4000000000001, 4000000000002})
	item := items[99]
	if err != nil || len(items) != 3 || item.Base == nil || item.Product.Italian.Name != "Nuova maglia" || item.Base.Product.Italian.Name != "Nuovo titolo" || item.Product.Variants[0].Price != "16.00" || !items[4000000000001].Manual {
		t.Fatal("personalizzazioni, prezzo o prodotti manuali persi")
	}
}
