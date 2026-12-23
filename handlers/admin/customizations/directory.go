package customizations

import (
	"context"
	"fmt"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	p "app/internal/configprotocol"
	"app/services"
	"app/support/catalog"
	"app/support/fiscal"
)

const base = "/admin/catalog/customizations"
const stale = "The record changed. Reload the page to see the changes."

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
	props := inertia.Props{"section": string(d), string(d): rows}
	if d == Codes {
		for _, kind := range []Directory{Positions, Types} {
			entries, err := kind.entries(db.Writer(r))
			if err != nil {
				return web.Fail(err)
			}
			props[string(kind)] = entries
		}
		links, err := db.Table("print_combinations").Select("id", "code_id", "position_id", "type_id", "active", "revision").OrderBy("id").Get[codeLink](db.Writer(r))
		if err != nil {
			return web.Fail(err)
		}
		props["codeLinks"] = links
	}
	return inertia.Render("Admin/Catalog/Customizations", props)
}

func Index(r *web.Request) *web.Response {
	return matrixPage(r, "matrix")
}
func Lists(r *web.Request) *web.Response { return matrixPage(r, "lists") }
func matrixPage(r *web.Request, section string) *web.Response {
	filter, err := r.Query[struct {
		Code int64 `json:"code"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	ctx := db.Writer(r)
	props := inertia.Props{"section": section}
	if section == "lists" {
		groups, err := duplicates(ctx)
		if err != nil {
			return web.Fail(err)
		}
		props["duplicates"] = groups
	}
	if err := listProps(ctx, props); err != nil {
		return web.Fail(err)
	}
	for _, d := range []Directory{Types, Positions, Codes, Tiers} {
		rows, err := d.entries(ctx)
		if err != nil {
			return web.Fail(err)
		}
		props[string(d)] = rows
		if d == Tiers {
			props["tierVersion"] = tierVersion(rows)
		}
		if d == Codes && filter.Code == 0 && len(rows) > 0 {
			filter.Code = rows[0].ID
		}
	}
	available, err := availableCombinations(ctx)
	if err != nil {
		return web.Fail(err)
	}
	props["availableIds"] = available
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
	input, err := r.Bind[struct {
		p.Entry
		Changes []codeLinkChange `json:"changes"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	f := input.Entry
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
		var err error
		table := db.Table("print_" + string(d))
		if id == 0 {
			id, err = table.InsertGetID(ctx, values)
		} else {
			row := table.WhereEq("id", id).WhereEq("revision", f.Revision)
			if d == Tiers && f.Minimum != 1 {
				row = row.Where("minimum", "<>", 1)
			}
			values["revision"] = f.Revision + 1
			var n int64
			n, err = row.Update(ctx, values)
			if err == nil && n == 0 {
				return catalog.Invalid("revision", lang.Get(ctx, stale))
			}
		}
		if err != nil || d != Codes {
			return err
		}
		return updateCodeLinks(ctx, id, input.Changes)
	})
	if db.FailureOf(err) == db.ForeignKeyViolation {
		return web.Invalid("changes", lang.Get(r, "Select existing positions and techniques."))
	}
	if db.IsUniqueViolation(err) {
		return web.Invalid("entry", lang.Get(r, "There is already an entry with this name, code or threshold."))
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
