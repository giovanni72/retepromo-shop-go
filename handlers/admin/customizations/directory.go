package customizations

import (
	"context"
	"fmt"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	p "app/internal/configprotocol"
	"app/services"
	"app/support/catalog"
	"app/support/fiscal"
)

const base = "/admin/catalog/customizations"
const stale = "La scheda è cambiata. Ricarica la pagina per vedere le modifiche."

type Directory string

const (
	Types     Directory = "types"
	Positions Directory = "positions"
	Codes     Directory = "codes"
	Tiers     Directory = "tiers"
)

type entry = p.Entry

func (d Directory) entries(ctx context.Context) ([]entry, error) {
	query := db.Table("print_"+string(d)).Select("id", "active", "revision")
	order := "sort_order"
	switch d {
	case Types:
		query = query.Select("name", "sort_order", "supports_format")
	case Positions:
		query = query.Select("code", "name", "sort_order", "image", "allows_upload", "a3_percent_bp")
	case Codes:
		order = "code"
		query = query.Select("name", "code")
	case Tiers:
		order = "minimum"
		query = query.Select("minimum")
	}
	return query.OrderBy(order).OrderBy("id").Get[entry](ctx)
}

func Redirect(r *web.Request) *web.Response {
	filter, err := r.Query[struct {
		Code    int64  `json:"code"`
		Section string `json:"section"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	section := Directory(filter.Section)
	switch section {
	case Types, Positions, Codes, Tiers:
	default:
		section = "matrix"
	}
	path := base + "/" + string(section)
	if filter.Code > 0 {
		path += fmt.Sprintf("?code=%d", filter.Code)
	}
	return web.Redirect(path)
}

func (d Directory) Index(r *web.Request) *web.Response {
	rows, err := d.entries(db.Writer(r))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Catalog/Customizations", inertia.Props{"section": string(d), string(d): rows})
}

func Index(r *web.Request) *web.Response {
	filter, err := r.Query[struct {
		Code int64 `json:"code"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	ctx := db.Writer(r)
	props := inertia.Props{"section": "matrix"}
	for _, d := range []Directory{Types, Positions, Codes, Tiers} {
		rows, err := d.entries(ctx)
		if err != nil {
			return web.Fail(err)
		}
		props[string(d)] = rows
		if d == Codes && filter.Code == 0 && len(rows) > 0 {
			filter.Code = rows[0].ID
		}
	}
	combos, err := combinations(ctx, filter.Code)
	if err != nil {
		return web.Fail(err)
	}
	prices, err := db.Table("print_prices AS p").Join("print_combinations AS b", "p.combination_id", "=", "b.id").WhereEq("b.code_id", filter.Code).Select("p.*").Get[price](ctx)
	if err != nil {
		return web.Fail(err)
	}
	settings, err := fiscal.Load(ctx)
	if err != nil {
		return web.Fail(err)
	}
	props["currency"], props["priceMode"] = settings.Currency, settings.PriceMode
	props["selectedCode"], props["combinations"], props["prices"] = filter.Code, combos, prices
	return inertia.Render("Admin/Catalog/Customizations", props)
}

func (d Directory) Store(r *web.Request) *web.Response { return d.save(r, 0) }

func (d Directory) Update(r *web.Request) *web.Response {
	id, err := strconv.ParseInt(r.PathValue("entry"), 10, 64)
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	return d.save(r, id)
}

func (d Directory) save(r *web.Request, id int64) *web.Response {
	f, err := r.Bind[entry]()
	if err != nil {
		return web.Fail(err)
	}
	decision, err := services.From(r).Configurator.Active().Evaluate(r, p.Request{Operation: string(d), Entry: &f})
	if err != nil {
		return web.Abort(503)
	}
	if issue := decision.Issue; issue != nil {
		return web.Invalid(issue.Field, issue.Message)
	}
	if decision.Entry == nil {
		return web.Abort(503)
	}
	f = *decision.Entry
	values := db.Values{"active": f.Active}
	if d != Tiers {
		values["name"] = f.Name
	}
	if d == Codes || d == Positions {
		values["code"] = f.Code
	}
	if d == Types || d == Positions {
		values["sort_order"] = f.SortOrder
	}
	switch d {
	case Types:
		values["supports_format"] = f.SupportsFormat
	case Positions:
		if f.Image != nil {
			values["image"] = *f.Image
		}
		values["a3_percent_bp"], values["allows_upload"] = f.A3PercentBP, f.AllowsUpload
	case Tiers:
		values["minimum"] = f.Minimum
	}
	// Checkout holds the shared side of this lock while rechecking the matrix.
	err = db.Transaction(r, func(ctx context.Context) error {
		if _, err := fiscal.Lock(ctx); err != nil {
			return err
		}
		table := db.Table("print_" + string(d))
		if id == 0 {
			created, err := table.InsertGetID(ctx, values)
			id = created
			return err
		}
		row := table.WhereEq("id", id).WhereEq("revision", f.Revision)
		if d == Tiers && f.Minimum != 1 {
			row = row.Where("minimum", "<>", 1)
		}
		values["revision"] = f.Revision + 1
		n, err := row.Update(ctx, values)
		if err == nil && n == 0 {
			return catalog.Invalid("revision", stale)
		}
		return err
	})
	if db.IsUniqueViolation(err) {
		return web.Invalid("entry", "Esiste già una voce con questo nome, codice o soglia.")
	}
	if err != nil {
		return web.Fail(err)
	}
	path := base + "/" + string(d)
	if d == Codes {
		path += fmt.Sprintf("?code=%d", id)
	}
	return web.Redirect(path)
}
