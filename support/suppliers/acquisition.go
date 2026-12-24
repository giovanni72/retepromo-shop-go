package suppliers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"app/internal/supplierconnectors/camac"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"go.laravel.com/db"
)

type Options struct {
	TaxID   int64    `json:"tax_id"`
	Brand   string   `json:"brand"`
	Query   string   `json:"query"`
	Filter  string   `json:"filter"`
	Fields  []string `json:"fields"`
	IDs     []int64  `json:"ids"`
	Limit   int      `json:"limit"`
	Restore int64    `json:"restore"`
	Force   bool     `json:"force"`
}
type Run struct {
	ID        int64            `json:"id"`
	Supplier  string           `json:"supplier"`
	Actor     int64            `json:"actor"`
	Operation string           `json:"operation"`
	State     string           `json:"state"`
	Options   db.JSON[Options] `json:"options"`
	Cursor    int              `json:"cursor"`
	Total     int              `json:"total"`
	Message   string           `json:"message"`
	Automatic bool             `json:"automatic"`
	Created   time.Time        `json:"created_at" db:"created_at"`
	Updated   time.Time        `json:"updated_at" db:"updated_at"`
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
	if err := Authorize(ctx, actor); err != nil {
		return 0, err
	}
	if err := Validate(op, o, len(file) > 0, auto); err != nil {
		return 0, err
	}
	active, err := Sources.WhereEq("id", "camac").WhereEq("active", true).Exists(ctx)
	if err != nil {
		return 0, err
	}
	if !active {
		return 0, errors.New("attiva Camac prima di procedere")
	}
	id, err := Runs.InsertGetID(ctx, db.Values{"supplier": "camac", "actor": actor, "state": "queued", "operation": op, "options": db.NewJSON(o), "automatic": auto})
	if err == nil && len(file) > 0 {
		err = saveFile(ctx, id, "upload", file)
	}
	return id, err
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
	n, err := Runs.WhereEq("id", r.ID).WhereEq("state", r.State).Update(ctx, db.Values{"state": state, "message": msg, "cursor": cursor, "total": total, "updated_at": db.Raw("now()")})
	if err == nil && n != 1 {
		return errors.New("operazione sospesa")
	}
	return err
}

func (r Run) acquire(ctx context.Context) error {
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
		return r.catalog(ctx)
	case "stock", "prices":
		var data []byte
		uploaded, err := Snapshots.WhereEq("run_id", r.ID).WhereEq("part", "upload").Exists(ctx)
		if err != nil {
			return err
		}
		if uploaded {
			data, err = File(ctx, r.ID, "upload")
		} else {
			data, err = r.fetch(ctx, camac.Request{Operation: "stock"})
			if err == nil {
				err = saveFile(ctx, r.ID, "upload", data)
			}
		}
		if err != nil {
			return err
		}
		parse := camac.Stock
		col, ref := "stock", "stock_run"
		if r.Operation == "prices" {
			parse = camac.PriceList
			col, ref = "net", "price_run"
		}
		values, err := parse(data)
		if err != nil {
			return err
		}
		return db.Transaction(ctx, func(tx context.Context) error {
			newer, e := db.Table("supplier_values").WhereEq("supplier", r.Supplier).WhereRaw(ref+">?", r.ID).Exists(tx)
			if e != nil {
				return e
			}
			if newer {
				return errors.New("acquisizione superata da un lotto più recente")
			}
			keys := slices.Sorted(maps.Keys(values))
			for batch := range slices.Chunk(keys, 2000) {
				rows := make([]db.Values, 0, len(batch))
				for _, sku := range batch {
					rows = append(rows, db.Values{"supplier": r.Supplier, "sku": sku, col: values[sku], ref: r.ID})
				}
				if _, err := db.Table("supplier_values").Upsert(tx, rows, []string{"supplier", "sku"}, []string{col, ref}); err != nil {
					return err
				}
			}
			return r.progress(tx, "previewing", 0, 0, fmt.Sprintf("%d SKU validi", len(values)))
		})
	default:
		return r.progress(ctx, "previewing", 0, 0, "")
	}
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
			} else {
				bases[parts[0]] = item
			}
		}
	}
	orphans := map[string]bool{}
	for code := range children {
		if _, ok := bases[code]; ok {
			continue
		}
		b, err := r.fetch(ctx, camac.Request{Operation: "base", Path: code})
		var parent camac.Item
		if err != nil && strings.TrimSpace(err.Error()) != "Camac HTTP 404" {
			return fmt.Errorf("scheda padre %s: %w", code, err)
		}
		if err == nil && (json.Unmarshal(b, &parent) != nil || parent.SKU != code) {
			return fmt.Errorf("scheda padre %s incoerente", code)
		}
		if err != nil {
			orphans[code] = true
			parent = camac.Item{SKU: code, Name: code}
		}
		bases[code] = parent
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
		for batch := range slices.Chunk(slices.Sorted(maps.Keys(bases)), 100) {
			rows := []db.Values{}
			for _, code := range batch {
				p := camac.Normalize(bases[code], children[code], opts)
				if orphans[code] {
					p.Name = code
					p.Problem = "Scheda padre non disponibile"
					p.Excluded = p.Problem
				}
				rows = append(rows, db.Values{"supplier": r.Supplier, "brand": brand, "model": p.Model, "name": p.Name, "data": db.NewJSON(p), "problem": p.Problem, "run_id": r.ID, "missing": false, "updated_at": db.Raw("now()")})
			}
			if _, err := Items.Upsert(tx, rows, []string{"supplier", "model"}, []string{"name", "data", "problem", "run_id", "missing", "updated_at"}); err != nil {
				return err
			}
		}
		return r.progress(tx, "completed", r.Total, r.Total, fmt.Sprintf("%d prodotti acquisiti · %d senza scheda padre", len(bases)-len(orphans), len(orphans)))
	})
}

func Validate(op string, o Options, uploaded, auto bool) error {
	if !slices.Contains([]string{"brands", "catalog", "stock", "prices", "import", "reconcile", "restore", "diagnostics", "images", "descriptions", "refresh"}, op) || o.Limit < 0 || o.Limit > 100000 || len(o.IDs) > 10000 || len(o.Query) > 150 {
		return errors.New("operazione non valida")
	}
	if !slices.Contains([]string{"", "linked", "new", "issues", "excluded", "modified", "missing"}, o.Filter) || uploaded && op != "stock" && op != "prices" {
		return errors.New("selezione non valida")
	}
	for _, f := range o.Fields {
		if !slices.Contains([]string{"name", "description", "packs", "prices", "stock", "images", "variants"}, f) {
			return errors.New("campo non valido")
		}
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
