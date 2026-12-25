package suppliers

import (
	"app/internal/supplierconnectors/gor"
	"app/internal/supplierconnectors/koala"
	"context"
	"errors"
	"fmt"
	"go.laravel.com/lang"
	"io"
	"log/slog"
	"slices"
	"time"

	"app/jobs"
	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/operationlog"
	s "app/support/suppliers"
	"go.laravel.com/db"
	"go.laravel.com/web"
)

const root = "/admin/suppliers"

type input struct {
	Supplier    string      `json:"supplier"`
	From        string      `json:"from"`
	Action      string      `json:"action"`
	Name        string      `json:"name"`
	ID          int64       `json:"id"`
	Active      bool        `json:"active"`
	Token       string      `json:"token"`
	StockToken  string      `json:"stock_token"`
	Settings    settings    `json:"settings"`
	Brand       string      `json:"brand"`
	Local       *int64      `json:"local"`
	CategoryIDs []int64     `json:"category_ids"`
	Category    *int64      `json:"category"`
	Excluded    bool        `json:"excluded"`
	Fields      []string    `json:"fields"`
	Frequency   int         `json:"frequency"`
	Automatic   bool        `json:"automatic"`
	Operation   string      `json:"operation"`
	Options     s.Options   `json:"options"`
	Workbook    *web.Upload `json:"workbook"`
	File        *web.Upload `json:"file"`
}

type action func(context.Context, input, int64) (int64, error)

func resource(tab string, fn action, allowed ...string) func(*web.Request) *web.Response {
	return func(r *web.Request) *web.Response {
		var i input
		if err := r.BindInto(&i); err != nil {
			return web.Fail(err)
		}
		if i.Supplier == "" {
			i.Supplier = "camac"
		}
		if i.Supplier != "camac" && (i.Supplier != "innova" && !gor.Supported(i.Supplier) && !koala.Supported(i.Supplier) || slices.Contains([]string{"settings", "direct", "transfer", "confirm_mass"}, i.Action)) {
			return web.Abort(404)
		}
		suffix := ""
		if i.Supplier != "camac" {
			suffix = "&supplier=" + i.Supplier
		}
		if !slices.Contains(allowed, i.Action) {
			return web.Invalid("action", lang.Get(r, "Check the supplier data and mappings."))
		}
		if i.Workbook != nil && (i.File == nil || i.Supplier != "innova" || i.Operation != "catalog" || i.Options.Brand != "Gildan" || i.Workbook.Size <= 0 || i.Workbook.Size > 2<<20 || i.Workbook.Size+i.File.Size > 192<<20) {
			return web.Invalid("action", lang.Get(r, "Invalid or oversized supplier file."))
		}
		if i.File != nil {
			if i.Action != "start" || i.Operation != "stock" && i.Operation != "prices" && !(i.Supplier != "camac" && i.Operation == "catalog") || i.File.Size <= 0 || i.File.Size > 192<<20 {
				return web.Invalid("action", lang.Get(r, "Invalid or oversized supplier file."))
			}
		}
		actor := models.CurrentUser(r).ID
		var id int64
		err := operationlog.Transaction(operationlog.WithActor(r, actor), func(ctx context.Context) error {
			role, err := adminaccess.CheckActor(ctx, adminaccess.IntegrationsWrite)
			if err != nil {
				return err
			}
			if !role.Has(adminaccess.ProductsImport) || !role.Has(adminaccess.ProductsWrite) || !role.Has(adminaccess.MediaWrite) {
				return errors.New("permessi insufficienti")
			}
			if e := s.ValidateFields(i.Fields); e != nil {
				return e
			}
			if (i.Action == "confirm_mass" || i.Action == "transfer" || i.Action == "brand" || i.Action == "direct") && !role.Has(adminaccess.BrandsWrite) {
				return errors.New("permesso marchi richiesto")
			}
			id, err = fn(ctx, i, actor)
			return err
		})
		if err != nil {
			return web.Invalid("action", supplierError(r, err))
		}
		if id > 0 {
			if i.Action != "pause" && i.Action != "cancel" {
				if err := jobs.WakeSupplier(r, id); err != nil {
					return web.Invalid("action", lang.Get(r, "The batch was saved. The scheduler will resume the queue."))
				}
			}
			return web.Redirect(fmt.Sprintf("%s?tab=history&run=%d", root, id) + suffix)
		}
		return web.Redirect(root + "?tab=" + tab + suffix)
	}
}

var (
	Store     = resource("history", startBatch, "start")
	Settings  = resource("settings", saveSettings, "settings")
	Brands    = resource("brands", saveBrand, "brand", "direct")
	Profiles  = resource("schedule", saveProfile, "profile", "delete")
	Products  = resource("catalog", saveProduct, "exclude", "protect")
	Transfers = resource("catalog", transferBrand, "transfer")
	Controls  = resource("history", controlBatch, "pause", "resume", "cancel", "confirm", "confirm_mass", "retry")
)

func saveSettings(ctx context.Context, i input, actor int64) (int64, error) {
	// The original endpoint can initialize Camac. Updates require a revision.
	i2 := change{ID: "camac", Name: i.Name, Active: i.Active, Settings: i.Settings, Secrets: map[string]string{"catalog": i.Token, "stock": i.StockToken}}
	return 0, i2.save(ctx)
}

func saveBrand(ctx context.Context, i input, actor int64) (int64, error) {
	var id int64
	var err error
	_, err = s.Brands.WhereEq("supplier", i.Supplier).WhereEq("code", i.Brand).Update(ctx, db.Values{"brand_id": i.Local, "excluded": i.Excluded, "rules": db.NewJSON(i.Fields)})
	if err != nil {
		return 0, err
	}
	if i.CategoryIDs != nil || i.Category != nil {
		ids := catalog.CategorySet(i.CategoryIDs, i.Category)
		if err := catalog.ValidateCategories(ctx, ids, false); err != nil {
			return 0, err
		}
		_, err = db.Exec(ctx, `WITH removed AS (
 DELETE FROM supplier_brand_categories WHERE supplier=? AND code=? AND NOT (category_id=ANY(?::bigint[]))
 )
 INSERT INTO supplier_brand_categories(supplier,code,category_id)
 SELECT ?,?,category_id FROM unnest(?::bigint[]) AS selected(category_id)
 ON CONFLICT DO NOTHING`, i.Supplier, i.Brand, ids, i.Supplier, i.Brand, ids)
		if err != nil {
			return 0, err
		}
	}
	if i.Action == "direct" {
		id, err = s.StartBrand(ctx, actor, i.Operation, i.Brand, i.Options.TaxID)
	}

	return id, err
}

func saveProfile(ctx context.Context, i input, actor int64) (int64, error) {
	var err error
	if i.Action == "delete" {
		_, err = s.Profiles.WhereEq("supplier", i.Supplier).WhereEq("id", i.ID).Delete(ctx)
		return 0, err
	}
	if i.Supplier == "basic" && i.Operation == "stock" && i.Frequency > 0 && i.Frequency < 60 {
		return 0, errors.New("Basic richiede almeno 60 minuti")
	}
	if i.Name == "" || len(i.Name) > 100 || i.Frequency < 0 || i.Frequency > 525600 || i.Frequency > 0 && i.Frequency < 15 || i.Options.Force || i.Operation == "restore" || i.Operation == "prices" || i.Operation == "reconcile" {
		return 0, errors.New("profilo o frequenza non validi")
	}
	if e := s.ValidateFor(i.Supplier, i.Operation, i.Options, false, i.Automatic); e != nil {
		return 0, e
	}
	_, err = s.Profiles.Upsert(ctx, []db.Values{{"name": i.Name, "suspension": "", "supplier": i.Supplier, "actor": actor, "operation": i.Operation, "options": db.NewJSON(i.Options), "frequency": i.Frequency, "next_at": time.Now().Add(time.Duration(i.Frequency) * time.Minute), "automatic": i.Automatic}}, []string{"supplier", "name"}, []string{"actor", "operation", "options", "frequency", "automatic", "next_at", "suspension"})

	return 0, err
}

func saveProduct(ctx context.Context, i input, actor int64) (int64, error) {
	var err error
	if i.Action == "protect" {
		_, err = s.Links.WhereRaw("item_id IN (SELECT id FROM supplier_products WHERE supplier=?)", i.Supplier).WhereEq("item_id", i.ID).Update(ctx, db.Values{"protected": db.NewJSON(i.Fields)})
	} else {
		_, err = s.Items.WhereEq("supplier", i.Supplier).WhereEq("id", i.ID).Update(ctx, db.Values{"excluded": i.Excluded})
	}
	return 0, err
}

func controlBatch(ctx context.Context, i input, actor int64) (int64, error) {
	return i.ID, s.ControlFor(ctx, i.Supplier, i.ID, i.Action)
}

func startBatch(ctx context.Context, i input, actor int64) (int64, error) {
	if _, e := s.Sources.WhereEq("id", i.Supplier).LockForUpdate().Value[string](ctx, "id"); e != nil {
		return 0, errors.New("configura Camac prima di procedere")
	}
	busy, e := s.Runs.WhereEq("supplier", i.Supplier).WhereEq("operation", i.Operation).WhereIn("state", s.Pending).WhereRaw("options=?::jsonb", db.NewJSON(i.Options)).Exists(ctx)
	if e != nil {
		return 0, e
	}
	if busy {
		return 0, errors.New("operazione già in corso con la stessa selezione")
	}
	if i.File != nil {
		f, e := i.File.Open()
		if e != nil {
			return 0, e
		}
		defer f.Close()
		id, err := s.StartUpload(ctx, i.Supplier, actor, i.Operation, i.Options, f, i.File.Size)
		if err != nil || i.Workbook == nil {
			return id, err
		}
		x, err := i.Workbook.Open()
		if err != nil {
			return 0, err
		}
		defer x.Close()
		data, err := io.ReadAll(io.LimitReader(x, i.Workbook.Size+1))
		if err != nil || int64(len(data)) != i.Workbook.Size {
			return 0, errors.New("Excel Innova incompleto")
		}
		return id, s.SaveWorkbook(ctx, id, data)
	}
	return s.StartFor(ctx, i.Supplier, actor, i.Operation, i.Options, false, false)
}
func transferBrand(ctx context.Context, i input, _ int64) (int64, error) {
	return 0, s.TransferBrand(ctx, i.ID, i.From, i.Brand)
}

func supplierError(ctx context.Context, err error) string {
	switch err.Error() {
	case "operazione già in corso con la stessa selezione":
		return lang.Get(ctx, "A batch is already running for this selection.")
	case "operazione già in corso per questo marchio":
		return lang.Get(ctx, "A batch is already running for this brand.")
	case "permessi insufficienti":
		return lang.Get(ctx, "Check your supplier permissions.")
	case "permessi insufficienti per Fornitori":
		return lang.Get(ctx, "Check your supplier permissions.")
	case "permesso marchi richiesto":
		return lang.Get(ctx, "Brand management permission is required.")
	case "seleziona l’IVA per i nuovi prodotti":
		return lang.Get(ctx, "Select a tax class for new products.")
	case "seleziona un marchio centrale abilitato":
		return lang.Get(ctx, "Select an enabled central brand.")
	case "configura Camac prima di procedere":
		return lang.Get(ctx, "Configure Camac first.")
	case "attiva Camac prima di procedere":
		return lang.Get(ctx, "Activate Camac first.")
	case "campo non valido":
		return lang.Get(ctx, "Check the selected fields.")
	case "seleziona i dati da importare":
		return lang.Get(ctx, "Select the fields to import.")
	case "profilo o frequenza non validi":
		return lang.Get(ctx, "Check the profile name and schedule.")
	case "verifica nome e credenziali":
		return lang.Get(ctx, "Check the name and credentials.")
	case "trasferimento marchio non consentito":
		return lang.Get(ctx, "Check the source brand, destination and product link.")
	case "operazione non consentita nello stato corrente":
		return lang.Get(ctx, "This action is no longer available. Reload the batch.")
	case "conferma straordinaria outlet richiesta":
		return lang.Get(ctx, "Confirm the bulk change to draft status.")
	case "seleziona il CSV del listino":
		return lang.Get(ctx, "Select a price list CSV.")
	case "seleziona un marchio":
		return lang.Get(ctx, "Select a brand.")

	}
	var sqlErr interface{ SQLState() string }
	code := ""
	if errors.As(err, &sqlErr) {
		code = sqlErr.SQLState()
	}
	slog.ErrorContext(ctx, "Operazione Fornitori non riuscita", "tipo", fmt.Sprintf("%T", err), "sql_state", code)
	return lang.Get(ctx, "Check the supplier data and mappings.")
}
