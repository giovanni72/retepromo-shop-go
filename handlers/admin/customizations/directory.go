package customizations

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"app/support/catalog"
	"app/support/fiscal"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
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

type entry struct {
	Image          *string `json:"image,omitempty"`
	ID             int64   `json:"id"`
	Revision       int64   `json:"revision"`
	Code           string  `json:"code"`
	Name           string  `json:"name"`
	Minimum        int     `json:"minimum"`
	SortOrder      int     `json:"sort_order"`
	SupportsFormat bool    `json:"supports_format"`
	AllowsUpload   bool    `json:"allows_upload"`
	A3PercentBP    *int    `json:"a3_percent_bp" db:"a3_percent_bp"`
	Active         bool    `json:"active"`
}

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

func Index(r *web.Request) *web.Response {
	filter, err := r.Query[struct {
		Code    int64  `json:"code"`
		Section string `json:"section"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	ctx := db.Writer(r)
	props := inertia.Props{"section": filter.Section}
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
	values := db.Values{"active": f.Active}
	if d != Tiers {
		f.Name = strings.TrimSpace(f.Name)
		if f.Name == "" || utf8.RuneCountInString(f.Name) > 120 || strings.ContainsFunc(f.Name, unicode.IsControl) {
			return web.Invalid("name", "Inserisci un nome valido di massimo 120 caratteri.")
		}
		values["name"] = f.Name
	}
	if d == Codes || d == Positions {
		f.Code = strings.ToUpper(strings.TrimSpace(f.Code))
		if !catalog.ValidCode(f.Code) {
			return web.Invalid("code", "Inserisci un codice alfanumerico valido.")
		}
		values["code"] = f.Code
	}
	if d == Types || d == Positions {
		if f.SortOrder < 0 || f.SortOrder > catalog.MaxQuantity {
			return web.Invalid("sort_order", "Ordine non valido.")
		}
		values["sort_order"] = f.SortOrder
	}
	switch d {
	case Types:
		values["supports_format"] = f.SupportsFormat
	case Positions:
		if f.Image != nil {
			image := strings.TrimSpace(*f.Image)
			if image != "" && !slices.Contains([]string{"001", "002", "003", "004", "005", "006", "007", "008", "010", "011"}, image) {
				u, err := url.Parse(image)
				if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || len(image) > 2048 {
					return web.Invalid("image", "Scegli una figura o inserisci un URL HTTPS valido.")
				}
			}
			values["image"] = image
		}
		if f.A3PercentBP != nil && (*f.A3PercentBP < 0 || *f.A3PercentBP > 10000) {
			return web.Invalid("a3_percent_bp", "La maggiorazione deve essere compresa tra 0 e 100%.")
		}
		values["a3_percent_bp"], values["allows_upload"] = f.A3PercentBP, f.AllowsUpload
	case Tiers:
		if f.Minimum < 1 || f.Minimum > catalog.MaxQuantity {
			return web.Invalid("minimum", "Soglia di quantità non valida.")
		}
		if f.Minimum == 1 && !f.Active {
			return web.Invalid("minimum", "Lo scaglione da un pezzo deve restare attivo.")
		}
		values["minimum"] = f.Minimum
	}
	table := db.Table("print_" + string(d))
	if id == 0 {
		id, err = table.InsertGetID(r, values)
	} else {
		row := table.WhereEq("id", id).WhereEq("revision", f.Revision)
		if d == Tiers && f.Minimum != 1 {
			row = row.Where("minimum", "<>", 1)
		}
		values["revision"] = f.Revision + 1
		var n int64
		n, err = row.Update(r, values)
		if err == nil && n == 0 {
			return web.Invalid("revision", stale)
		}
	}
	if db.IsUniqueViolation(err) {
		return web.Invalid("entry", "Esiste già una voce con questo nome, codice o soglia.")
	}
	if err != nil {
		return web.Fail(err)
	}
	path := base + "?section=" + string(d)
	if d == Codes {
		path += fmt.Sprintf("&code=%d", id)
	}
	return web.Redirect(path)
}
