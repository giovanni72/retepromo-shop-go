package taxes

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/customerfields"
	"app/support/fiscal"
)

type entryEditor struct {
	directory Directory
	filters   taxFilters
	id        int64
}

func (e entryEditor) url(id int64) string {
	if id == 0 {
		return e.directory.path() + "/new" + e.filters.suffix()
	}
	return e.directory.path() + "/" + strconv.FormatInt(id, 10) + e.filters.suffix()
}

func (d Directory) Create(r *web.Request) *web.Response { return d.showEditor(r, false) }
func (d Directory) Edit(r *web.Request) *web.Response   { return d.showEditor(r, true) }
func (d Directory) Store(r *web.Request) *web.Response  { return d.saveEditor(r, false) }
func (d Directory) Update(r *web.Request) *web.Response { return d.saveEditor(r, true) }

func (d Directory) location(r *web.Request, existing bool) (entryEditor, int) {
	e := entryEditor{directory: d}
	if existing {
		id, err := r.PathInt("entry")
		if err != nil || id < 1 {
			return e, 404
		}
		e.id = id
	}
	filters, valid := readTaxFilters(r)
	if !valid {
		return e, 400
	}
	e.filters = filters
	return e, 0
}

func (d Directory) showEditor(r *web.Request, existing bool) *web.Response {
	e, status := d.location(r, existing)
	if status != 0 {
		return web.Abort(status)
	}
	return e.render(r, nil, nil)
}

func (d Directory) saveEditor(r *web.Request, existing bool) *web.Response {
	e, status := d.location(r, existing)
	if status != 0 {
		return web.Abort(status)
	}
	switch d {
	case Rates:
		return saveRate(r, e.id, &e)
	case Classes:
		return saveClass(r, e.id, &e)
	case Zones:
		return saveZone(r, e.id, &e)
	default:
		return web.Abort(404)
	}
}

func (d Directory) Destroy(r *web.Request) *web.Response {
	e, status := d.location(r, true)
	if status != 0 {
		return web.Abort(status)
	}
	input, err := r.Bind[struct {
		fiscal.RevisionInput
		Revision int64 `json:"revision"`
		Confirm  bool  `json:"confirm"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if !input.Confirm {
		return e.failed(r, nil, catalog.Invalid("confirm", lang.Get(r, "Confirm deletion of the entry.")))
	}
	err = writeFiscal(r, input.FiscalRevision, func(ctx context.Context, _ fiscal.Settings) error {
		if d == Zones {
			if err := checkZoneRevision(ctx, e.id, input.Revision); err != nil {
				return err
			}
		}
		count, err := taxEntries[d].WhereEq("id", e.id).Delete(ctx)
		if err == nil && count == 0 {
			return sql.ErrNoRows
		}
		return err
	})
	if err != nil {
		return e.failed(r, nil, err)
	}
	return web.Redirect(d.path()+e.filters.suffix()).With("fiscal_notice", lang.Get(r, "Entry deleted."))
}

func (e *entryEditor) saved(r *web.Request, id int64, draft any, err error) *web.Response {
	if e == nil {
		return savedFiscal(r, err)
	}
	if err != nil {
		return e.failed(r, draft, err)
	}
	return web.Redirect(e.url(id)).With("fiscal_notice", lang.Get(r, "Saved tax configuration."))
}

func (e *entryEditor) failed(r *web.Request, draft any, err error) *web.Response {
	var invalid *web.InputError
	if e != nil && errors.As(err, &invalid) {
		return e.render(r, draft, invalid.Fields)
	}
	return web.Fail(err)
}

func (e entryEditor) render(r *web.Request, draft any, issues validation.Errors) *web.Response {
	props, err := db.TransactionValue(db.Writer(r), func(ctx context.Context) (inertia.Props, error) {
		settings, err := fiscal.SettingsTable.SharedLock().Find[fiscal.Settings](ctx, 1)
		if err != nil {
			return nil, err
		}
		initial, name, err := e.load(ctx, fiscal.RevisionInput{FiscalRevision: &settings.Revision})
		if err != nil {
			return nil, err
		}
		if draft != nil {
			initial = draft
		}
		props := inertia.Props{"entry": initial, "savedName": name}
		if e.directory != Rates {
			query := fiscal.Rates.OrderByRaw("lower(name)").OrderBy("id")
			if e.directory == Zones {
				query = query.WhereEq("active", true)
			}
			rates, err := query.Get[fiscal.Rate](ctx)
			if err != nil {
				return nil, err
			}
			props["rates"] = rates
		}
		if e.directory == Zones {
			if err := e.zoneChoices(ctx, props); err != nil {
				return nil, err
			}
		}
		return props, nil
	})
	if err != nil {
		return web.Fail(err)
	}
	props["directory"], props["entryID"] = e.directory, e.id
	props["editorPath"], props["backPath"] = e.url(e.id), e.directory.path()+e.filters.suffix()
	props["issues"], props["notice"] = issues, r.Session().Get("fiscal_notice")
	props["canWrite"], props["csrfToken"] = adminaccess.Current(r).Has(adminaccess.TaxesWrite), r.Session().Token()
	response := inertia.Render("Admin/Taxes/EntryForm", props)
	if len(issues) != 0 {
		return response.WithStatus(422)
	}
	return response
}

func (e entryEditor) load(ctx context.Context, revision fiscal.RevisionInput) (any, string, error) {
	switch e.directory {
	case Rates:
		entry := fiscal.Rate{Active: true}
		if e.id != 0 {
			var err error
			entry, err = fiscal.Rates.Find[fiscal.Rate](ctx, e.id)
			if err != nil {
				return nil, "", err
			}
		}
		percentage := fmt.Sprintf("%d,%02d", entry.BasisPoints/100, entry.BasisPoints%100)
		return rateInput{RevisionInput: revision, Name: entry.Name, Percentage: percentage, Active: entry.Active,
			Description: validation.Sometimes[*string]{Value: &entry.Description, Present: true}}, entry.Name, nil
	case Classes:
		entry := class{Active: true}
		if e.id != 0 {
			var err error
			entry, err = fiscal.Classes.Find[class](ctx, e.id)
			if err != nil {
				return nil, "", err
			}
		}
		return classInput{RevisionInput: revision, Name: entry.Name, Description: entry.Description,
			RateID: entry.RateID, Active: entry.Active}, entry.Name, nil
	case Zones:
		zone := zoneInput{RevisionInput: revision, Active: true}
		if e.id == 0 {
			return zone, "", nil
		}
		entry, err := fiscal.Zones.Find[fiscal.Zone](ctx, e.id)
		if err != nil {
			return nil, "", err
		}
		zone.Name, zone.Description, zone.Active, zone.Revision = entry.Name, entry.Description, entry.Active, entry.Revision
		zone.Countries, err = fiscal.ZoneCountries.WhereEq("zone_id", e.id).OrderBy("country").Pluck[string](ctx, "country")
		if err != nil {
			return nil, "", err
		}
		zone.Rules, err = fiscal.ZoneRules.WhereEq("zone_id", e.id).Select("class_id", "rate_id").OrderBy("class_id").Get[fiscal.ZoneRule](ctx)
		return zone, entry.Name, err
	default:
		return nil, "", sql.ErrNoRows
	}
}

func (e entryEditor) zoneChoices(ctx context.Context, props inertia.Props) error {
	classes, err := fiscal.Classes.WhereEq("active", true).Select("id", "name", "active").
		OrderByRaw("lower(name)").OrderBy("id").Get[catalog.Choice](ctx)
	if err != nil {
		return err
	}
	members, err := db.Table("catalog_tax_zone_countries AS members").
		Join("catalog_tax_zones AS zones", "zones.id", "=", "members.zone_id").
		Where("members.zone_id", "<>", e.id).Select("members.country", "zones.name").Get[struct {
		Country string `json:"country"`
		Name    string `json:"name"`
	}](ctx)
	if err != nil {
		return err
	}
	occupied := make(map[string]string, len(members))
	for _, member := range members {
		occupied[member.Country] = member.Name
	}
	props["classes"], props["countries"], props["occupied"] = classes, customerfields.Countries(), occupied
	return nil
}
