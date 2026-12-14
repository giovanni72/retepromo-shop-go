package platform

import (
	k "app/internal/koalaprotocol"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	stdimage "image"
	"image/png"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"app/internal/sharedcatalog"
)

func consoleRequest(p panel, path, method, body, origin string, verified bool) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "https://"+panelDomain+path, strings.NewReader(body))
	r.Header.Set("X-Inertia", "true")
	r.Header.Set("Origin", origin)
	r.Header.Set("X-Platform-Confirm", "publish")
	r.Header.Set("Content-Type", "application/json")
	if verified {
		cert := &x509.Certificate{Raw: []byte("operator")}
		r.TLS = &tls.ConnectionState{ServerName: panelDomain, VerifiedChains: [][]*x509.Certificate{{cert}}, PeerCertificates: []*x509.Certificate{cert}}
	}
	w := httptest.NewRecorder()
	p.serve(w, r, &consoleAssets{js: []byte("demo")})
	return w
}

func TestCentralAccess(t *testing.T) {
	p := panel{panelDomain, func(context.Context, action) (report, error) { t.Fatal("unexpected access"); return report{}, nil }}
	for _, path := range []string{"/catalog", "/catalog/image", "/panel.js", "/panel.css"} {
		if w := consoleRequest(p, path, "GET", "", "", false); w.Code != 404 {
			t.Error(path, w.Code)
		}
	}
	for _, path := range []string{"/catalog?sort=bad", "/catalog?price_op=bad", "/catalog?per_page=501", "/catalog?page=-1", "/catalog?id=5&id=4", "/catalog?digest=1", "/catalog?brand=name"} {
		if w := consoleRequest(p, path, "GET", "", "", true); w.Code != 400 {
			t.Error(path, w.Code)
		}
	}
	if w := consoleRequest(p, "/catalog", "POST", "{}", "https://shop.test", true); w.Code != 403 {
		t.Fatal("cross origin")
	}
	if w := consoleRequest(p, "/catalog", "POST", `{"Domain":"unexpected"}`, "https://"+panelDomain, true); w.Code != 400 {
		t.Fatal("extra fields")
	}
}

func exerciseCentral(t *testing.T, r *Registry, dsn string) {
	t.Helper()
	ctx := t.Context()
	p := panel{panelDomain, operator{registry: r}.handle}
	get := func(path string) *catalogView {
		t.Helper()
		w := consoleRequest(p, path, "GET", "", "", true)
		var response struct {
			Props struct {
				Report report `json:"report"`
			} `json:"props"`
		}
		if w.Code != 200 || w.Header().Get("X-Inertia") != "true" || json.Unmarshal(w.Body.Bytes(), &response) != nil || response.Props.Report.Catalog == nil || strings.Contains(w.Body.String(), "postgres://") {
			t.Fatalf("catalog status %d", w.Code)
		}
		return response.Props.Report.Catalog
	}
	list := get("/catalog?supplier=supplier&q=maglia&brand=7&category=Sport")
	if len(list.Products) != 1 || len(list.Products[0].Shops) != 3 || list.Editable || len(list.Unavailable) > 0 {
		t.Fatalf("unexpected catalog %+v", list)
	}
	if len(get("/catalog?q=absent").Products) > 0 {
		t.Fatal("search")
	}
	detail := get("/catalog?id=99").Products[0]
	if detail.Detail == nil || detail.Thumbnail == "" {
		t.Fatal("missing details")
	}
	path := fmt.Sprintf("/catalog/image?id=99&revision=%d&digest=%s", list.Revision, detail.Thumbnail)
	if w := consoleRequest(p, path, "GET", "", "", true); w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
		t.Fatal("image")
	}
	if w := consoleRequest(p, strings.Replace(path, "id=99", "id=998", 1), "GET", "", "", true); w.Code == 200 {
		t.Fatal("unrelated image")
	}
	edit := sharedcatalog.Correction{Supplier: "supplier", ProductID: 99, Revision: list.Revision, Name: "Nuova maglia", Description: "Descrizione", Cost: "12.30", List: "21.10", Category: "Abbigliamento"}
	for _, v := range detail.Detail.Product.Variants {
		edit.Variants = append(edit.Variants, sharedcatalog.VariantPrice{ID: v.ID, Cost: "12", List: "20"})
	}
	post := func(want int) {
		t.Helper()
		body, _ := json.Marshal(edit)
		w := consoleRequest(p, "/catalog", "POST", string(body), "https://"+panelDomain, true)
		if w.Code != want {
			t.Fatalf("save %d want %d", w.Code, want)
		}
	}
	post(409)
	catalogDSN := strings.Replace(dsn, "/retepromo_platform_test?", "/retepromo_catalog_test?", 1)
	if bad, err := sharedcatalog.OpenEditor(ctx, catalogDSN); err == nil {
		bad.Close()
		t.Fatal("privileged editor")
	}
	admin, err := pgx.Connect(ctx, catalogDSN)
	if err != nil {
		t.Fatal(err)
	}
	pw := rand.Text()
	_, err = admin.Exec(ctx, "CREATE ROLE catalog_editor LOGIN PASSWORD '"+pw+"'; GRANT CONNECT ON DATABASE retepromo_catalog_test TO catalog_editor; GRANT SELECT, INSERT ON catalog_events,catalog_entries,catalog_objects,catalog_attachments,catalog_files TO catalog_editor; GRANT SELECT, INSERT(id,supplier,actor,options) ON catalog_import_requests TO catalog_editor; GRANT SELECT ON catalog_import_preview,catalog_terms TO catalog_editor")
	admin.Close(ctx)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(catalogDSN)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword("catalog_editor", pw)
	writer, err := sharedcatalog.OpenEditor(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	r.editor = writer
	defer func() { r.editor = nil }()
	edit.Cost = "-1"
	post(409)
	edit.Cost = "12.30"
	post(200)
	post(409)
	history := get("/catalog?view=history")
	if len(history.Publications) < 2 || !history.Publications[0].Manual || history.Publications[1].Manual {
		t.Fatal("revision history")
	}
	next := get("/catalog?id=99")
	item := next.Products[0]
	if next.Revision <= list.Revision || item.Name != edit.Name || item.Cost != edit.Cost || item.Thumbnail != detail.Thumbnail || item.Detail.Product.Variants[0].Price != "12" || !next.Publications[0].Manual || next.Publications[0].StockDate != list.Publications[0].StockDate {
		t.Fatal("correction lost")
	}
	old, err := r.catalog.Batch(ctx, list.Revision, []int64{99})
	if err != nil || old[99].Product.Italian.Name == edit.Name {
		t.Fatal("history changed")
	}

	edit = sharedcatalog.Correction{Revision: next.Revision, Supplier: "supplier", ProductID: 99, Create: true, Form: &sharedcatalog.Form{Product: item.Detail.Product, Brand: item.Detail.Brand, Category: "Sport"}}
	post(409)
	edit.Form.Product.Model = "COPIA"
	post(200)
	copies := get("/catalog?model=COPIA&sort=stock&per_page=500")
	if copies.Total != 1 || len(copies.Products) != 1 || copies.Products[0].ID == 99 {
		t.Fatal("duplicazione")
	}
	edit.Revision = copies.Revision
	edit.ProductID = 0
	edit.Form.Brand.ID = 0
	edit.Form.Brand.Name = "Nuovo marchio"
	edit.Form.Editorial.Attributes = "Peso 150 g"
	edit.Form.Product.Model = "NUOVO"
	edit.Form.Product.Variants = nil
	edit.Form.Product.Image = ""
	edit.Form.Product.Gallery = nil
	image := consoleRequest(p, path, "GET", "", "", true).Body.Bytes()
	name := fmt.Sprintf("central/%x.png", sha256.Sum256(image))
	edit.Uploads = map[string][]byte{name: []byte("invalid")}
	edit.Form.Product.Image = name
	post(409)
	edit.Uploads[name] = image
	post(200)
	if get("/catalog?model=NUOVO&type=simple").Total != 1 {
		t.Fatal("creazione")
	}
	if len(get("/catalog?view=options").Vocabulary["attribute"]) != 1 || len(get("/catalog?view=brands").Brands) < 2 {
		t.Fatal("riferimenti")
	}

	latest := get("/catalog")
	edit = sharedcatalog.Correction{Supplier: "supplier", Revision: latest.Revision, Bulk: &sharedcatalog.Bulk{IDs: []int64{copies.Products[0].ID, 9999}, Field: "draft"}}
	post(409)
	edit.Bulk.IDs = []int64{copies.Products[0].ID, 4000000000002}
	post(200)
	post(409)
	drafts := get("/catalog?status=draft")
	if drafts.Total != 2 {
		t.Fatal("bozze")
	}
	visible, e := r.catalog.Batch(ctx, drafts.Revision, edit.Bulk.IDs)
	if e != nil || len(visible) > 0 {
		t.Fatal("bozze visibili")
	}

	edit = sharedcatalog.Correction{Import: true, Supplier: "supplier", Selection: &sharedcatalog.ImportOptions{Mode: "full"}}
	post(409)
	r.feeds = []string{"supplier"}
	post(200)
	post(409)
	jobs := get("/catalog?view=imports").Imports
	if len(jobs) != 1 || jobs[0].Supplier != "supplier" {
		t.Fatal("coda import")
	}
	worker, e := sharedcatalog.Open(ctx, catalogDSN, true)
	if e != nil {
		t.Fatal(e)
	}
	defer worker.Close()
	called := 0
	for range 2 {
		if e = worker.ProcessImport(ctx, func(name, id string, opts sharedcatalog.ImportOptions) (int, error) {
			called++
			if opts.Mode != "full" || name != "supplier" || !strings.HasPrefix(id, "ops-import-") {
				t.Fatal("profilo")
			}
			return 2, nil
		}); e != nil {
			t.Fatal(e)
		}
	}
	if called != 1 || get("/catalog?view=imports").Imports[0].Status != "Pubblicata" {
		t.Fatal("esecuzione import")
	}

	r.feeds = append(r.feeds, "sample")
	var buf bytes.Buffer
	if err := png.Encode(&buf, stdimage.NewRGBA(stdimage.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	source := &testKoala{image: buf.Bytes()}
	feed := sharedcatalog.Feed{Supplier: "sample", Currency: "EUR", Brands: []int64{7}, ExpectedProducts: 2}
	queue := func(o sharedcatalog.ImportOptions) {
		t.Helper()
		edit = sharedcatalog.Correction{Import: true, Supplier: "sample", Selection: &o}
		post(200)
		if err := worker.ProcessImport(ctx, func(name, id string, opts sharedcatalog.ImportOptions) (int, error) {
			return worker.RunImport(ctx, source, feed, id, opts)
		}); err != nil {
			t.Fatal(o.Mode, err)
		}
	}
	for _, mode := range []string{"categories", "brands", "colors", "scan"} {
		queue(sharedcatalog.ImportOptions{Mode: mode})
	}
	view := func() *sharedcatalog.Preview {
		return get("/catalog?view=imports&supplier=sample&category=colors&brand=7&q=M-B&id=99").Preview
	}
	if history := get("/catalog?view=imports&supplier=supplier").Imports; len(history) != 1 || history[0].Supplier != "supplier" {
		t.Fatal("cronologia mescolata")
	}
	v := view()
	if v.Total != 1 || len(v.Photos) != 2 || len(v.Categories) != 2 || len(v.Manufacturers) != 1 || len(v.Colors) != 1 || v.Colors[0].Hex[0] != "#ff0000" {
		t.Fatalf("preview %+v", v)
	}
	queue(sharedcatalog.ImportOptions{Mode: "photos", Scan: v.Scan, Products: []int64{99}})
	if len(view().Thumbnails) != 2 {
		t.Fatal("anteprime")
	}
	if rev, err := worker.Latest(ctx, "sample"); err != nil || rev != 0 {
		t.Fatal("anteprima pubblicata")
	}
	for _, bad := range []sharedcatalog.ImportOptions{{Mode: "select", Scan: v.Scan, Brands: []int64{77}}, {Mode: "select", Scan: "old", Products: []int64{99}}, {Mode: "select", Scan: v.Scan, Products: []int64{99}, Omit: map[int64][]string{99: {"invalid"}}}} {
		edit.Selection = &bad
		post(409)
	}
	queue(sharedcatalog.ImportOptions{Mode: "select", Scan: v.Scan, Brands: []int64{7}, Category: 2, Images: []string{"cover", "gallery"}, Omit: map[int64][]string{99: {"gallery:0"}}})
	read := func() map[int64]sharedcatalog.Item {
		rev, err := worker.Latest(ctx, "sample")
		if err != nil {
			t.Fatal(err)
		}
		items, err := worker.Batch(ctx, rev, []int64{99, 100})
		if err != nil {
			t.Fatal(err)
		}
		return items
	}
	before := read()
	if len(before) != 2 || len(before[99].Product.Gallery) != 0 || before[99].CategoryID != 2 || len(before[100].Product.Gallery) != 1 {
		t.Fatal("selezione immagini")
	}
	feed.Categories = map[int64]string{99: "Categoria profilo"}
	source.extended = true
	source.image = nil
	source.retired = true
	queue(sharedcatalog.ImportOptions{Mode: "select", Scan: v.Scan, Products: []int64{99}})
	after := read()
	if len(after) != 2 || after[99].CategoryID != 2 || after[99].Category != "Figlia" || !after[100].PublishedAt.Equal(before[100].PublishedAt) || after[99].Product.Image == "" || after[99].Product.Italian.Name != "Nuovo titolo" {
		t.Fatal("importazione parziale")
	}
	source.retired = false
	source.image = buf.Bytes()
	queue(sharedcatalog.ImportOptions{Mode: "full"})
	if full := read(); full[99].CategoryID != 2 || full[99].Category != "Figlia" {
		t.Fatal("categoria persa durante riallineamento")
	}
	queue(sharedcatalog.ImportOptions{Mode: "scan"})
	edit.Selection = &sharedcatalog.ImportOptions{Mode: "select", Scan: v.Scan, Products: []int64{99}}
	post(409)
}
func (*testKoala) Categories(context.Context, k.Database) ([]k.Category, error) {
	parent := int64(1)
	return []k.Category{{ID: 2, ParentID: &parent, SelectedName: "Figlia", Active: true}, {ID: 1, SelectedName: "Radice", Active: true}}, nil
}
func (*testKoala) BrandColors(context.Context, k.Database) ([]k.BrandColor, error) {
	return []k.BrandColor{{BrandID: 7, Name: "Rosso", Hex: `["#F00"]`}, {BrandID: 9, Name: "Altro", Hex: `["#FFF"]`}}, nil
}
