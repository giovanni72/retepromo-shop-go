package catalogreferences

import (
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/media"
)

func (d Directory) Create(r *web.Request) *web.Response {
	if err := adminaccess.Require(r, accessFor(string(d), true)); err != nil {
		return web.Fail(err)
	}
	filters, valid := readDirectoryFilters(r)
	if !valid {
		return web.Abort(400)
	}
	return d.renderEditor(r, filters, 0, nil, nil)
}

func (d Directory) Edit(r *web.Request) *web.Response {
	if err := adminaccess.Require(r, accessFor(string(d), false)); err != nil {
		return web.Fail(err)
	}
	id, err := r.PathInt("reference")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	filters, valid := readDirectoryFilters(r)
	if !valid {
		return web.Abort(400)
	}
	return d.renderEditor(r, filters, id, nil, nil)
}

func (d Directory) Store(r *web.Request) *web.Response {
	filters, valid := readDirectoryFilters(r)
	if !valid {
		return web.Abort(400)
	}
	return save(r, string(d), 0, &filters)
}

func (d Directory) Update(r *web.Request) *web.Response {
	id, err := r.PathInt("reference")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	filters, valid := readDirectoryFilters(r)
	if !valid {
		return web.Abort(400)
	}
	return save(r, string(d), id, &filters)
}

func (d Directory) Destroy(r *web.Request) *web.Response {
	filters, valid := readDirectoryFilters(r)
	if !valid {
		return web.Abort(400)
	}
	return destroy(r, string(d), &filters)
}

func (d Directory) renderEditor(r *web.Request, filters directoryFilters, id int64, draft *referenceInput, issues validation.Errors) *web.Response {
	ctx := db.Writer(r)
	enabled := true
	row := reference{ReferenceFields: ReferenceFields{Active: &enabled}}
	canWrite := adminaccess.Current(r).Has(accessFor(string(d), true))
	canBrowse := d == Brands && canWrite && adminaccess.Current(r).Has(adminaccess.MediaRead)
	table := tables[string(d)]
	if id > 0 {
		query := db.Table(table).Select("id", "name", "slug", "description", "sort_order", "active")
		if d == Categories {
			query = query.SelectRaw("parent_id")
		} else {
			query = query.SelectRaw(referenceLogoSQL)
		}
		var err error
		row, err = query.Find[reference](ctx, id)
		if err != nil {
			return web.Fail(err)
		}
		english, err := db.Table(table+"_translations").Select("name", "description").
			WhereEq("entity_id", id).WhereEq("locale", "en").First[catalog.ReferenceText](ctx)
		if err == nil {
			row.English = &english
		} else if !errors.Is(err, sql.ErrNoRows) {
			return web.Fail(err)
		}
	}
	props := inertia.Props{
		"kind": d, "directoryPath": d.path(), "querySuffix": filters.suffix(), "editorPath": d.editorPath(id) + filters.suffix(),
		"canWrite": canWrite, "canBrowse": canBrowse, "csrfToken": r.Session().Token(),
		"notice": r.Session().Get("taxonomy_notice"), "savedName": row.Name,
	}
	if d == Categories {
		parents, err := categoryParents(ctx, id)
		if err != nil {
			return web.Fail(err)
		}
		props["parents"] = parents
	}
	if draft != nil {
		active := row.Active
		row.ReferenceFields, row.English = draft.ReferenceFields, draft.English
		if row.Active == nil {
			row.Active = active
		}
		if draft.LogoKey.Present {
			row.LogoKey = draft.LogoKey.Value
		}
		if draft.Action != "" {
			if err := d.stageLogo(r, draft, &row, props, canBrowse); err != nil {
				var invalid *web.InputError
				if !errors.As(err, &invalid) {
					return web.Fail(err)
				}
				issues = invalid.Fields
			}
		}
	}
	props["entry"], props["issues"] = row, issues
	response := inertia.Render("Admin/Catalog/TaxonomyForm", props)
	if len(issues) != 0 {
		return response.WithStatus(422)
	}
	return response
}

func (d Directory) stageLogo(r *web.Request, draft *referenceInput, row *reference, props inertia.Props, canBrowse bool) error {
	if d != Brands {
		return catalog.Invalid("logo_key", lang.Get(r, "This item does not include a logo."))
	}
	if draft.Action == "image-clear" {
		row.LogoKey = nil
		return nil
	}
	if !canBrowse {
		return adminaccess.Require(r, adminaccess.MediaRead)
	}
	props["imageSearch"] = draft.ImageSearch
	images, err := media.ImageChoices(db.Writer(r), draft.ImageSearch)
	if err != nil {
		var invalid *web.InputError
		if errors.As(err, &invalid) {
			return catalog.Invalid("logo_key", lang.Get(r, "Enter a valid file name."))
		}
		return err
	}
	props["imageCandidates"] = images
	if draft.Action == "image-search" {
		return nil
	}
	action, value, _ := strings.Cut(draft.Action, ":")
	id, err := strconv.ParseInt(value, 10, 64)
	if action != "image-main" || err != nil || !slices.ContainsFunc(images, func(image media.ImageChoice) bool { return image.ID == id }) {
		return catalog.Invalid("logo_key", lang.Get(r, "Look for the logo again in the library."))
	}
	key := "media:" + strconv.FormatInt(id, 10)
	row.LogoKey = &key
	return nil
}
