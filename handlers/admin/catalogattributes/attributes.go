package catalogattributes

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5/pgconn"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/operationlog"
)

type Directory string

const (
	Groups Directory = "groups"
	Items  Directory = "items"
)

var resources = map[Directory]*db.Query{Groups: catalog.AttributeGroups, Items: catalog.Attributes}

const changed = "The entry changed. Reopen the form before trying again."
const inUse = "The entry is used by attributes or products."

type definitionForm struct {
	Name      string `json:"name"`
	NameEN    string `json:"name_en"`
	SortOrder int    `json:"sort_order"`
	GroupID   int64  `json:"group_id"`
	Revision  *int64 `json:"revision"`
	Confirm   bool   `json:"confirm"`
}

func (d Directory) path() string {
	if d == Groups {
		return "/admin/catalog/attribute-groups"
	}
	return "/admin/catalog/attributes"
}

func directoryPage(r *web.Request) (int, bool) {
	input, err := r.Query[struct {
		Page int `json:"page"`
	}]()
	return input.Page, err == nil && input.Page >= 0
}

func pageSuffix(page int) string {
	if page > 1 {
		return "?page=" + strconv.Itoa(page)
	}
	return ""
}

func (d Directory) Index(r *web.Request) *web.Response {
	if _, ok := directoryPage(r); !ok {
		return web.Abort(400)
	}
	type row struct {
		catalog.Attribute
		GroupName string `json:"group_name"`
		InUse     bool   `json:"in_use"`
	}
	query := catalog.AttributeGroups.Select("*").
		SelectRaw("EXISTS (SELECT 1 FROM catalog_attributes WHERE group_id = catalog_attribute_groups.id) AS in_use").
		OrderBy("sort_order").OrderByRaw("lower(name)").OrderBy("id")
	if d == Items {
		query = db.Table("catalog_attributes AS entries").Join("catalog_attribute_groups AS groups", "groups.id", "=", "entries.group_id").
			Select("entries.*", "groups.name AS group_name").
			SelectRaw("EXISTS (SELECT 1 FROM catalog_product_attributes WHERE attribute_id = entries.id) AS in_use").
			OrderBy("entries.sort_order").OrderByRaw("lower(entries.name)").OrderBy("entries.id")
	}
	rows, err := query.Paginate[row](db.Writer(r), r.Page(20))
	if err != nil {
		return web.Fail(err)
	}
	if rows.CurrentPage() > rows.LastPage() {
		return web.Redirect(d.path() + pageSuffix(rows.LastPage()))
	}
	return inertia.Render("Admin/Catalog/Attributes", inertia.Props{
		"kind": d, "rows": rows, "directoryPath": d.path(), "querySuffix": pageSuffix(rows.CurrentPage()),
		"notice": r.Session().Get("attribute_notice"),
	})
}

func Store(r *web.Request) *web.Response {
	return Directory(r.PathValue("kind")).save(r, 0, true)
}

func Update(r *web.Request) *web.Response {
	return Directory(r.PathValue("kind")).update(r, true)
}

func Destroy(r *web.Request) *web.Response {
	return Directory(r.PathValue("kind")).destroy(r, true)
}

func (d Directory) Store(r *web.Request) *web.Response   { return d.save(r, 0, false) }
func (d Directory) Update(r *web.Request) *web.Response  { return d.update(r, false) }
func (d Directory) Destroy(r *web.Request) *web.Response { return d.destroy(r, false) }

func (d Directory) update(r *web.Request, legacy bool) *web.Response {
	id, err := r.PathInt("entry")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	return d.save(r, id, legacy)
}

func (d Directory) save(r *web.Request, id int64, legacy bool) *web.Response {
	table := resources[d]
	if table == nil {
		return web.Abort(404)
	}
	page, ok := directoryPage(r)
	if !ok && !legacy {
		return web.Abort(400)
	}
	input, err := r.Bind[definitionForm]()
	if err != nil {
		return web.Fail(err)
	}
	var invalid validation.Errors
	catalog.CheckText(r, &invalid, "name", input.Name, 120, true, false)
	catalog.CheckText(r, &invalid, "name_en", input.NameEN, 120, false, false)
	if input.SortOrder < 0 || input.SortOrder > catalog.MaxQuantity {
		invalid.Add("sort_order", lang.Get(r, "Enter a position from 0 to 999999."))
	}
	values := db.Values{"name": input.Name, "name_en": input.NameEN, "sort_order": input.SortOrder}
	if d == Items {
		if input.GroupID < 1 {
			invalid.Add("group_id", lang.Get(r, "Choose an existing attribute group."))
		}
		values["group_id"] = input.GroupID
	}
	if len(invalid) != 0 {
		return d.failure(r, page, id, legacy, &input, &web.InputError{Fields: invalid})
	}
	entry := id
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.CheckActor(ctx, adminaccess.ProductsWrite); err != nil {
			return err
		}
		if id == 0 {
			var err error
			entry, err = table.InsertGetID(ctx, values)
			return err
		}
		query := table.WhereEq("id", id)
		revision, err := definitionRevision(ctx, query, input.Revision, legacy)
		if err != nil {
			return err
		}
		values["revision"] = revision + 1
		_, err = query.Update(ctx, values)
		return err
	})
	if db.IsUniqueViolation(err) {
		err = catalog.Invalid("name", lang.Get(r, "There is already an entry with this name."))
	} else if failure, ok := errors.AsType[*pgconn.PgError](err); ok && failure.Code == "23503" {
		err = catalog.Invalid("group_id", lang.Get(r, "The selected group is not available."))
	}
	if err != nil {
		return d.failure(r, page, id, legacy, &input, err)
	}
	return d.saved(r, d.path()+"/"+strconv.FormatInt(entry, 10)+pageSuffix(page), legacy, lang.Get(r, "Changes saved."))
}

func (d Directory) destroy(r *web.Request, legacy bool) *web.Response {
	table := resources[d]
	if table == nil {
		return web.Abort(404)
	}
	id, err := r.PathInt("entry")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	page, ok := directoryPage(r)
	if !ok && !legacy {
		return web.Abort(400)
	}
	input, err := r.Bind[definitionForm]()
	if err != nil {
		return web.Fail(err)
	}
	if !legacy && !input.Confirm {
		return d.failure(r, page, id, false, nil, catalog.Invalid("confirm", lang.Get(r, "Confirm deletion of the entry.")))
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.CheckActor(ctx, adminaccess.ProductsWrite); err != nil {
			return err
		}
		query := table.WhereEq("id", id)
		if _, err := definitionRevision(ctx, query, input.Revision, legacy); err != nil {
			if legacy && errors.Is(err, sql.ErrNoRows) {
				return nil
			}
			return err
		}
		_, err := query.Delete(ctx)
		return err
	})
	if failure, ok := errors.AsType[*pgconn.PgError](err); ok && failure.Code == "23503" {
		field := "confirm"
		if legacy {
			field = "reference"
		}
		err = catalog.Invalid(field, lang.Get(r, inUse))
	}
	if err != nil {
		return d.failure(r, page, id, legacy, nil, err)
	}
	return d.saved(r, d.path()+pageSuffix(page), legacy, lang.Get(r, "Entry deleted."))
}

func definitionRevision(ctx context.Context, query *db.Query, expected *int64, legacy bool) (int64, error) {
	revision, err := query.LockForUpdate().Value[int64](ctx, "revision")
	if err != nil {
		return 0, err
	}
	if (expected == nil && !legacy) || (expected != nil && *expected != revision) {
		return 0, catalog.Invalid("revision", lang.Get(ctx, changed))
	}
	return revision, nil
}

func (d Directory) failure(r *web.Request, page int, id int64, legacy bool, input *definitionForm, err error) *web.Response {
	var invalid *web.InputError
	if !legacy && errors.As(err, &invalid) {
		return d.renderEditor(r, page, id, input, invalid.Fields)
	}
	return web.Fail(err)
}

func (d Directory) saved(r *web.Request, path string, legacy bool, message string) *web.Response {
	if legacy {
		inertia.Flash(r, "toast", lang.Get(r, "Updated Attributes."))
		return web.RedirectRoute("catalog.attributes")
	}
	return web.Redirect(path).With("attribute_notice", message)
}

func (d Directory) editorURL(id int64, page int) string {
	if id == 0 {
		return d.path() + "/new" + pageSuffix(page)
	}
	return fmt.Sprintf("%s/%d%s", d.path(), id, pageSuffix(page))
}
