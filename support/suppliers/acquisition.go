package suppliers

import (
	"app/internal/supplierconnectors/gor"
	"app/internal/supplierconnectors/koala"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"app/internal/supplierconnectors/camac"
	"app/internal/supplierconnectors/innova"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
	"go.laravel.com/db"
	"go.laravel.com/lang"
)

type Options struct {
	Discount    string   `json:"discount,omitempty"`
	DirectBrand int64    `json:"direct_brand,omitempty"`
	TaxID       int64    `json:"tax_id"`
	Brand       string   `json:"brand"`
	Query       string   `json:"query"`
	Filter      string   `json:"filter"`
	Fields      []string `json:"fields"`
	IDs         []int64  `json:"ids"`
	Limit       int      `json:"limit"`
	Restore     int64    `json:"restore"`
	Force       bool     `json:"force"`
}
type Run struct {
	Retryable  bool             `json:"retryable"`
	MassOutlet bool             `json:"mass_outlet" db:"mass_outlet"`
	Attempts   int              `json:"attempts"`
	RetryAt    *time.Time       `json:"retry_at" db:"retry_at"`
	ProfileID  *int64           `json:"profile_id" db:"profile_id"`
	ID         int64            `json:"id"`
	Supplier   string           `json:"supplier"`
	Actor      int64            `json:"actor"`
	Operation  string           `json:"operation"`
	State      string           `json:"state"`
	Options    db.JSON[Options] `json:"options"`
	Cursor     int              `json:"cursor"`
	Total      int              `json:"total"`
	Message    string           `json:"message"`
	Automatic  bool             `json:"automatic"`
	Created    time.Time        `json:"created_at" db:"created_at"`
	Updated    time.Time        `json:"updated_at" db:"updated_at"`
}

var Runs = db.Table("supplier_runs")
var Items = db.Table("supplier_products")
var Brands = db.Table("supplier_brands")
var Changes = db.Table("supplier_changes")
var Snapshots = db.Table("supplier_snapshots")
var Links = db.Table("supplier_links")
var Profiles = db.Table("supplier_profiles")
var Sources = db.Table("suppliers")

func Enabled(ctx context.Context) bool {
	svc := services.From(ctx)
	return !svc.Managed && svc.Suppliers != nil
}
func Authorize(ctx context.Context, actor int64) error {
	if !Enabled(ctx) {
		return errors.New("modulo disattivato")
	}
	user, err := adminaccess.Users.Find[models.User](ctx, actor)
	if err != nil || !user.CanAccessAdmin() {
		return errors.New("amministratore disabilitato")
	}
	role, err := adminaccess.Load(ctx, &user)
	if err != nil || !role.Has(adminaccess.IntegrationsWrite) || !role.Has(adminaccess.ProductsImport) || !role.Has(adminaccess.ProductsWrite) || !role.Has(adminaccess.MediaWrite) {
		return errors.New("permessi insufficienti per Fornitori")
	}
	return nil
}

func Start(ctx context.Context, actor int64, op string, o Options, file []byte, auto bool) (int64, error) {
	id, err := StartFor(ctx, "camac", actor, op, o, len(file) > 0, auto)
	if err == nil && len(file) > 0 {
		err = saveFile(ctx, id, "upload", file)
	}
	return id, err
}
func StartFor(ctx context.Context, supplier string, actor int64, op string, o Options, uploaded, auto bool) (int64, error) {
	if err := Authorize(ctx, actor); err != nil {
		return 0, err
	}
	if err := ValidateFor(supplier, op, o, uploaded, auto); err != nil {
		return 0, err
	}
	active, err := Sources.WhereEq("id", supplier).WhereEq("active", true).Exists(ctx)
	if err != nil {
		return 0, err
	}
	if !active && supplier != "camac" {
		return 0, errors.New("Fornitore non attivo")
	}
	if !active {
		return 0, errors.New("attiva Camac prima di procedere")
	}
	return Runs.InsertGetID(ctx, db.Values{"supplier": supplier, "actor": actor, "state": "queued", "operation": op, "options": db.NewJSON(o), "automatic": auto})
}

func saveFile(ctx context.Context, id int64, part string, data []byte) error {
	_, err := Snapshots.Upsert(ctx, []db.Values{{"run_id": id, "part": part, "content": data}}, []string{"run_id", "part"}, []string{"content"})
	return err
}
func File(ctx context.Context, id int64, part string) ([]byte, error) {
	return Snapshots.WhereEq("run_id", id).WhereEq("part", part).Value[[]byte](ctx, "content")
}
func (r Run) fetch(ctx context.Context, in camac.Request) ([]byte, error) {
	svc := services.From(ctx)
	if !Enabled(ctx) {
		return nil, errors.New("modulo disattivato")
	}
	if r.Supplier != "camac" {
		return nil, camac.ErrCredential
	}
	if in.Operation != "image" {
		key := "catalog_secret"
		if in.Operation == "stock" {
			key = "stock_secret"
		}
		secret, err := Sources.WhereEq("id", r.Supplier).Value[string](ctx, key)
		if err != nil {
			return nil, err
		}
		if secret == "" && key == "stock_secret" {
			secret, err = Sources.WhereEq("id", r.Supplier).Value[string](ctx, "catalog_secret")
		}
		if err != nil || secret == "" || svc.SupplierKey == nil {
			return nil, camac.ErrCredential
		}
		in.Token, err = svc.SupplierKey.DecryptString(secret)
		if err != nil {
			return nil, camac.ErrCredential
		}
	}
	return svc.Suppliers.Fetch(ctx, in)
}

func (r Run) progress(ctx context.Context, state string, cursor, total int, msg string) error {
	if (r.Operation == "prices" || r.Operation == "stock") && state == "completed" {
		return db.Transaction(ctx, func(tx context.Context) error {
			col, ref := "stock", "stock_run"
			if r.Operation == "prices" {
				col, ref = "net", "price_run"
			}
			_, err := db.Exec(tx, fmt.Sprintf(`INSERT INTO supplier_values (supplier,sku,%s,%s)
 SELECT ?,sku,amount,run_id FROM supplier_proposals WHERE run_id=? AND NOT invalid
 ON CONFLICT(supplier,sku) DO UPDATE SET %s=excluded.%s,%s=excluded.%s
 WHERE supplier_values.%s IS NULL OR supplier_values.%s<excluded.%s`, col, ref, col, col, ref, ref, ref, ref, ref), r.Supplier, r.ID)
			if err != nil {
				return err
			}
			if r.Operation == "stock" && (gor.Supported(r.Supplier) || (koala.Supported(r.Supplier) && r.Supplier != "toptex")) {
				// These suppliers provide full snapshots. Missing SKUs must not inherit stale quantities on import.
				_, err = db.Exec(tx, `UPDATE supplier_values SET stock=NULL, stock_run=? WHERE supplier=? AND stock_run<? AND stock IS NOT NULL`, r.ID, r.Supplier, r.ID)
				if err != nil {
					return err
				}
			}
			if r.Operation == "stock" && r.ProfileID != nil {
				// A SKU may already be zero locally after a sale, but still have a positive cached quantity.
				_, err = db.Exec(tx, `INSERT INTO supplier_values(supplier,sku,stock,stock_run)
 SELECT ?,expired.sku,0,c.run_id FROM supplier_changes c
 CROSS JOIN LATERAL jsonb_array_elements_text(c.after_data->'StockCheck'->'Expired') AS expired(sku)
 WHERE c.run_id=? AND c.state='unchanged'
 ON CONFLICT(supplier,sku) DO UPDATE SET stock=0,stock_run=excluded.stock_run
 WHERE supplier_values.stock_run IS NULL OR supplier_values.stock_run<excluded.stock_run`, r.Supplier, r.ID)
				if err != nil {
					return err
				}
			}
			return r.setProgress(tx, state, cursor, total, msg)
		})
	}
	if r.ProfileID != nil && state == "review" {
		return db.Transaction(ctx, func(tx context.Context) error { return r.setProgress(tx, state, cursor, total, msg) })
	}
	return r.setProgress(ctx, state, cursor, total, msg)
}
func (r Run) setProgress(ctx context.Context, state string, cursor, total int, msg string) error {
	if r.ProfileID != nil && (r.Operation == "stock" || r.Operation == "refresh") && (state == "review" || state == "completed") {
		_, err := Runs.WhereEq("profile_id", *r.ProfileID).WhereEq("operation", r.Operation).WhereEq("state", "review").WhereRaw("id<?", r.ID).Update(ctx, db.Values{"state": "cancelled", "message": fmt.Sprintf(lang.Get(ctx, "Preview replaced by batch %d."), r.ID), "updated_at": db.Raw("now()")})
		if err != nil {
			return err
		}
	}
	n, err := Runs.WhereEq("id", r.ID).WhereEq("state", r.State).Update(ctx, db.Values{"state": state, "message": msg, "mass_outlet": r.MassOutlet, "retryable": state == "failed" && r.State == "queued" && r.Retryable, "retry_at": nil, "attempts": 0, "cursor": cursor, "total": total, "updated_at": db.Raw("now()")})
	if err == nil && n != 1 {
		return errors.New("operazione sospesa")
	}
	return err
}

func (r Run) acquire(ctx context.Context) error {
	if r.direct() {
		return r.catalog(ctx)
	}
	switch r.Operation {
	case "brands", "diagnostics":
		b, err := r.fetch(ctx, camac.Request{Operation: "brands"})
		if err != nil {
			return err
		}
		labels, err := camac.Labels(b)
		if err != nil {
			return err
		}
		if r.Operation == "diagnostics" {
			data, err := r.fetch(ctx, camac.Request{Operation: "stock"})
			if err != nil {
				return fmt.Errorf("marchi disponibili, giacenze: %w", err)
			}
			stock, err := camac.Stock(data)
			if err != nil {
				return err
			}
			return r.progress(ctx, "completed", 1, 1, fmt.Sprintf("%d marchi · %d disponibilità valide", len(labels), len(stock)))
		}
		return db.Transaction(ctx, func(tx context.Context) error {
			if err := saveFile(tx, r.ID, "brands", b); err != nil {
				return err
			}
			rows := []db.Values{}
			for code, name := range labels {
				rows = append(rows, db.Values{"supplier": r.Supplier, "code": code, "name": name})
			}
			if _, err := Brands.Upsert(tx, rows, []string{"supplier", "code"}, []string{"name"}); err != nil {
				return err
			}
			return r.progress(tx, "completed", len(rows), len(rows), "Elenco marchi aggiornato")
		})
	case "catalog":
		if src, ok := koala.Sources[r.Supplier]; ok {
			data, err := r.input(ctx)
			if err != nil {
				return err
			}
			c, err := koala.List(r.Supplier, data, r.Options.V.Discount)
			if err != nil {
				return err
			}
			return r.storeCatalog(ctx, src.Name, c.Brands, c.Products, "")
		}
		if gor.Supported(r.Supplier) {
			return r.gorCatalog(ctx)
		}
		if r.Supplier == "innova" {
			return r.innovaCatalog(ctx)
		}
		return r.catalog(ctx)
	case "stock", "prices":
		data, err := r.input(ctx)
		if err != nil {
			return err
		}
		var values map[string]int64
		var invalid []string
		if koala.Supported(r.Supplier) {
			if r.Operation == "stock" {
				values, err = koala.Stock(r.Supplier, data)
			} else {
				var c koala.Catalog
				c, err = koala.List(r.Supplier, data, r.Options.V.Discount)
				values = c.Prices
			}
		} else if gor.Supported(r.Supplier) {
			if r.Operation == "stock" {
				values, err = gor.Stock(r.Supplier, data)
			} else {
				var c gor.Catalog
				c, err = gor.List(r.Supplier, data)
				values = c.Prices
			}
		} else if r.Supplier == "innova" {
			if r.Operation == "stock" {
				values, err = innova.Stock(data, &invalid)
			} else {
				var c innova.Catalog
				c, err = innova.List(data)
				values = c.Prices
			}
		} else if r.Operation == "prices" {
			values, err = camac.ReadPriceList(data)
		} else {
			values, err = camac.ReadStock(data, data.Size(), &invalid)
		}
		if err != nil {
			return err
		}
		if koala.Supported(r.Supplier) && r.Operation == "stock" {
			for sku, q := range values {
				if q > catalog.MaxQuantity {
					invalid = append(invalid, sku)
					delete(values, sku)
				}
			}
		}
		msg := fmt.Sprintf("%d SKU validi", len(values))
		if len(invalid) > 0 {
			msg += fmt.Sprintf(" · %d quantità non valide (es. %.80s)", len(invalid), invalid[0])
			if len(invalid)*5 > len(values)+len(invalid) {
				return errors.New(msg + " · superata soglia del 20%")
			}
		}
		return db.Transaction(ctx, func(tx context.Context) error {
			if r.Operation == "stock" && r.Supplier == "camac" {
				n, err := recoverFruitStock(tx, values, invalid)
				if err != nil {
					return err
				}
				if n > 0 {
					msg += fmt.Sprintf(" · %d corrispondenze Fruit of the Loom recuperate (+)", n)
				}
			}
			for batch := range slices.Chunk(invalid, 2000) {
				rows := make([]db.Values, 0, len(batch))
				for _, sku := range batch {
					rows = append(rows, db.Values{"run_id": r.ID, "sku": sku, "amount": 0, "invalid": true})
				}
				if err := db.Table("supplier_proposals").Insert(tx, rows...); err != nil {
					return err
				}
			}
			keys := slices.Sorted(maps.Keys(values))
			for batch := range slices.Chunk(keys, 2000) {
				rows := make([]db.Values, 0, len(batch))
				for _, sku := range batch {
					rows = append(rows, db.Values{"run_id": r.ID, "sku": sku, "amount": values[sku]})
				}
				if err := db.Table("supplier_proposals").Insert(tx, rows...); err != nil {
					return err
				}
			}
			return r.progress(tx, "previewing", 0, 0, msg)
		})
	default:
		return r.progress(ctx, "previewing", 0, 0, "")
	}
}

// Camac omette talvolta il + del colore nel file giacenze delle taglie maggiorate.
func recoverFruitStock(ctx context.Context, values map[string]int64, invalid []string) (int, error) {

	linked, err := db.Table("catalog_variants as v").
		Join("supplier_links as l", "l.product_id", "=", "v.product_id").
		Join("supplier_products as p", "p.id", "=", "l.item_id").
		WhereEq("l.primary_source", true).WhereEq("p.supplier", "camac").WhereRaw("EXISTS (SELECT FROM supplier_brands b WHERE b.supplier=p.supplier AND b.code=p.brand AND lower(trim(b.name))='fruit of the loom')").
		WhereRaw(`v.sku ~ '^CMC-FR[0-9]+-[A-Z0-9]+[+]-[345]XL$' AND starts_with(v.sku,p.model || '-')
 AND NOT EXISTS (SELECT FROM catalog_variants c WHERE c.sku=replace(v.sku,'+',''))
 AND NOT (coalesce(p.data->'ExcludedSKUs','[]'::jsonb) @> jsonb_build_array(replace(v.sku,'+','')))
 AND NOT (coalesce(p.data->'Variants','[]'::jsonb) @> jsonb_build_array(jsonb_build_object('SKU',replace(v.sku,'+',''))))`).
		Select("v.sku").Get[string](ctx)
	if err != nil {
		return 0, err
	}
	rejected := map[string]bool{}
	for _, sku := range invalid {
		rejected[sku] = true
	}
	count := 0
	for _, sku := range linked {
		if _, exact := values[sku]; exact || rejected[sku] {
			continue
		}
		if qty, found := values[strings.Replace(sku, "+", "", 1)]; found {
			values[sku] = qty
			count++
		}
	}
	return count, nil
}

func (r Run) catalog(ctx context.Context) error {
	brand := r.Options.V.Brand
	var page camac.Page
	if r.Total == 0 || r.Cursor < r.Total {
		n := r.Cursor/camac.PageSize + 1
		b, err := r.fetch(ctx, camac.Request{Operation: "catalog", Brand: brand, Page: n})
		if err != nil {
			return err
		}
		if json.Unmarshal(b, &page) != nil || page.Total < 1 || r.Total != 0 && page.Total != r.Total || len(page.Items) != min(camac.PageSize, page.Total-r.Cursor) {
			return errors.New("pagina Camac incompleta o catalogo cambiato")
		}
		if err := saveFile(ctx, r.ID, fmt.Sprint(n), b); err != nil {
			return err
		}
		return r.progress(ctx, r.State, r.Cursor+len(page.Items), page.Total, "Acquisizione catalogo")
	}
	pending, err := Snapshots.WhereEq("run_id", r.ID).WhereRaw("part LIKE 'parent:%'").OrderBy("part").Limit(1).Select("part").Get[string](ctx)
	if err != nil {
		return err
	}
	if len(pending) > 0 {
		return r.fetchParent(ctx, strings.TrimPrefix(pending[0], "parent:"))
	}
	bases := map[string]camac.Item{}
	children := map[string][]camac.Item{}
	seen := map[string]bool{}
	for n := 1; (n-1)*camac.PageSize < r.Total; n++ {
		b, err := File(ctx, r.ID, fmt.Sprint(n))
		if err != nil {
			return err
		}
		page = camac.Page{}
		if err = json.Unmarshal(b, &page); err != nil {
			return err
		}
		for _, item := range page.Items {
			if item.SKU == "" || seen[item.SKU] {
				return errors.New("SKU Magento assente o ripetuto tra pagine")
			}
			seen[item.SKU] = true
			parts := strings.SplitN(item.SKU, "-", 3)
			if len(parts) == 3 {
				children[parts[0]] = append(children[parts[0]], item)
			} else if len(parts) == 1 {
				bases[parts[0]] = item
			}
		}
	}
	orphans := map[string]bool{}
	cached, err := Snapshots.WhereEq("run_id", r.ID).WhereRaw("part LIKE 'base:%'").Select("part", "content").Get[struct {
		Part    string
		Content []byte
	}](ctx)
	if err != nil {
		return err
	}
	for _, row := range cached {
		code := strings.TrimPrefix(row.Part, "base:")
		if len(row.Content) == 0 {
			orphans[code] = true
			bases[code] = camac.Item{SKU: code, Name: code}
			continue
		}
		var parent camac.Item
		if json.Unmarshal(row.Content, &parent) != nil || parent.SKU != code {
			return errors.New("scheda padre salvata incoerente")
		}
		bases[code] = parent
	}
	var missing []db.Values
	for code := range children {
		if _, ok := bases[code]; !ok {
			missing = append(missing, db.Values{"run_id": r.ID, "part": "parent:" + code, "content": []byte{}})
		}
	}
	if len(missing) > 0 {
		return db.Transaction(ctx, func(tx context.Context) error {
			for batch := range slices.Chunk(missing, 1000) {
				if err := Snapshots.Insert(tx, batch...); err != nil {
					return err
				}
			}
			return r.progress(tx, r.State, r.Cursor, r.Total, fmt.Sprintf("Schede padre da recuperare: %d", len(missing)))
		})
	}
	opts := camac.Options{}
	for _, attr := range camac.OptionNames {
		data, err := r.fetch(ctx, camac.Request{Operation: "options", Path: attr})
		if err != nil {
			return err
		}
		opts[attr], err = camac.Labels(data)
		if err != nil {
			return err
		}
	}
	if len(bases) == len(orphans) {
		return errors.New("catalogo vuoto")
	}
	return db.Transaction(ctx, func(tx context.Context) error {
		newer, e := Items.WhereEq("supplier", r.Supplier).WhereEq("brand", brand).WhereRaw("run_id>?", r.ID).Exists(tx)
		if e != nil {
			return e
		}
		if newer {
			return errors.New("catalogo superato da un lotto più recente")
		}
		if _, err := Items.WhereEq("supplier", r.Supplier).WhereEq("brand", brand).Update(tx, db.Values{"missing": true}); err != nil {
			return err
		}
		var conflicts []string
		for batch := range slices.Chunk(slices.Sorted(maps.Keys(bases)), 100) {
			models := make([]string, 0, len(batch))
			for _, code := range batch {
				models = append(models, camac.Prefix+code)
			}
			conflict, e := Items.WhereEq("supplier", r.Supplier).WhereIn("model", models).WhereRaw("brand<>?", brand).Select("model").Get[string](tx)
			if e != nil {
				return e
			}
			conflicts = append(conflicts, conflict...)
			rows := []db.Values{}
			for _, code := range batch {
				if slices.Contains(conflict, camac.Prefix+code) {
					continue
				}
				p := camac.Normalize(bases[code], children[code], opts)
				if orphans[code] {
					p.Name = code
					p.Problem = "Scheda padre non disponibile"
					p.Excluded = p.Problem
				}
				rows = append(rows, db.Values{"supplier": r.Supplier, "brand": brand, "model": p.Model, "name": p.Name, "data": db.NewJSON(p), "problem": p.Problem, "run_id": r.ID, "missing": false, "updated_at": db.Raw("now()")})
			}
			if len(rows) == 0 {
				continue
			}
			if _, err := Items.Upsert(tx, rows, []string{"supplier", "model"}, []string{"name", "data", "problem", "run_id", "missing", "updated_at"}); err != nil {
				return err
			}
		}
		summary := fmt.Sprintf("%d modelli acquisiti · %d senza scheda padre", len(bases)-len(conflicts), len(orphans))
		state := "completed"
		if len(conflicts) > 0 {
			summary += fmt.Sprintf(" · %d modelli di altro marchio ignorati: %s", len(conflicts), strings.Join(conflicts[:min(5, len(conflicts))], ", "))
			state = "partial"
			if r.Operation == "outlet" || len(conflicts) == len(bases) {
				return r.progress(tx, state, 0, 0, summary)
			}
		}
		if r.direct() {
			if r.Operation == "outlet" {
				if e := r.outletCandidates(tx); e != nil {
					return e
				}
			}
			return r.progress(tx, "previewing", 0, 0, summary)
		}
		return r.progress(tx, state, r.Total, r.Total, summary)
	})
}

func ValidateFor(supplier, op string, o Options, uploaded, auto bool) error {
	if supplier == "siggi" {
		return errors.New("Siggi permette solo il download del file")
	}
	if supplier == "basic" && op == "catalog" && !uploaded && koala.BasicBrands[o.Brand] == "" {
		return errors.New("Seleziona un marchio Basic")
	}
	if koala.Supported(supplier) {
		if op == "stock" && (!uploaded && (koala.Remotes[supplier].Endpoint == "" || supplier == "toptex") || uploaded && auto || koala.Sources[supplier].File == "") || (op == "prices" || op == "catalog") && koala.CatalogFiles()[supplier] == "" {
			return errors.New("Operazione non disponibile per questo file")
		}
	}
	if supplier == "innova" || gor.Supported(supplier) || koala.Supported(supplier) {
		if op == "catalog" && (uploaded || koala.OnlineCatalogs[supplier]) && !auto {
			return validateOptions(o)
		}
		if op == "brands" || op == "diagnostics" || op == "catalog" {
			return errors.New("Operazione non disponibile per questo fornitore")
		}
	} else if supplier != "camac" {
		return errors.New("Fornitore non disponibile")
	}
	return Validate(op, o, uploaded, auto)
}
func Validate(op string, o Options, uploaded, auto bool) error {
	if !slices.Contains([]string{"brands", "catalog", "stock", "prices", "import", "reconcile", "restore", "diagnostics", "images", "descriptions", "refresh"}, op) {
		return errors.New("operazione non valida")
	}
	if uploaded && op != "stock" && op != "prices" {
		return errors.New("selezione non valida")
	}
	if err := validateOptions(o); err != nil {
		return err
	}
	if op == "prices" && !uploaded {
		return errors.New("seleziona il CSV del listino")
	}
	if op == "catalog" && o.Brand == "" {
		return errors.New("seleziona un marchio")
	}
	if op == "restore" && o.Restore < 1 {
		return errors.New("seleziona un lotto da ripristinare")
	}
	if auto && (o.Force || op == "restore" || op == "reconcile") {
		return errors.New("operazione manuale richiesta")
	}
	if op == "import" && len(o.Fields) == 0 {
		return errors.New("seleziona i dati da importare")
	}
	return nil
}

func ValidateFields(fields []string) error {
	for _, f := range fields {
		if !slices.Contains([]string{"name", "description", "packs", "prices", "stock", "images", "variants"}, f) {
			return errors.New("campo non valido")
		}
	}
	return nil
}

func (r Run) fetchParent(ctx context.Context, code string) error {
	b, e := r.fetch(ctx, camac.Request{Operation: "base", Path: code})
	if e != nil {
		if strings.TrimSpace(e.Error()) != "Camac HTTP 404" {
			return fmt.Errorf("scheda padre %s: %w", code, e)
		}
		b = []byte{}
	}
	return db.Transaction(ctx, func(tx context.Context) error {
		if err := saveFile(tx, r.ID, "base:"+code, b); err != nil {
			return err
		}
		if _, err := Snapshots.WhereEq("run_id", r.ID).WhereEq("part", "parent:"+code).Delete(tx); err != nil {
			return err
		}
		return r.progress(tx, r.State, r.Cursor, r.Total, "Scheda padre verificata: "+code)
	})
}

func validateOptions(o Options) error {
	if o.DirectBrand != 0 || o.Limit < 0 || o.Limit > 100000 || len(o.IDs) > 10000 || len(o.Query) > 150 {
		return errors.New("operazione non valida")
	}
	if !slices.Contains([]string{"", "linked", "new", "issues", "excluded", "modified", "missing"}, o.Filter) {
		return errors.New("selezione non valida")
	}
	if err := ValidateFields(o.Fields); err != nil {
		return err
	}
	return nil
}
