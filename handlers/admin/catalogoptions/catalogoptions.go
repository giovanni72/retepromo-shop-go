package catalogoptions

import (
	"context"
	"database/sql"
	"errors"
	"strings"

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

func Index(r *web.Request) *web.Response {
	options, err := db.Table("catalog_options").OrderBy("sort_order").OrderByRaw("lower(name)").OrderBy("id").
		Paginate[catalog.Option](r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Catalog/Options", inertia.Props{"options": options})
}

func Store(r *web.Request) *web.Response {
	return save(r, 0)
}

func Edit(r *web.Request) *web.Response {
	id, err := r.PathInt("option")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	filter, err := r.Query[catalog.OptionValueFilter]()
	if err != nil {
		return web.Fail(err)
	}
	if !filter.Valid() {
		return web.Abort(400)
	}
	option, err := db.Table("catalog_options").Find[catalog.Option](r, id)
	if err != nil {
		return web.Fail(err)
	}
	values, err := catalog.OptionValues(id, filter.Search).Select("*").
		SelectRaw("EXISTS (SELECT 1 FROM catalog_variant_values WHERE value_id = catalog_option_values.id) AS in_use").
		Paginate[struct {
		catalog.OptionValue
		InUse bool `json:"in_use"`
	}](r, r.Page(catalog.OptionValuesPerPage))
	if err != nil {
		return web.Fail(err)
	}
	if values.CurrentPage() > values.LastPage() {
		return web.Redirect(catalog.OptionEditURL(id, filter.Search, values.LastPage()))
	}
	nextOrder, err := db.Table("catalog_option_values").WhereEq("option_id", id).
		SelectRaw("least(coalesce(max(sort_order) + 1, 0), 9999)").First[int](r)
	if err != nil {
		return web.Fail(err)
	}
	inUse, err := db.Table("catalog_product_options").WhereEq("option_id", id).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Catalog/OptionForm", inertia.Props{
		"option": option, "values": values.WithQueryString(), "search": filter.Search,
		"nextOrder": nextOrder, "inUse": inUse,
	})
}

func Update(r *web.Request) *web.Response {
	id, err := r.PathInt("option")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	return save(r, id)
}

func Destroy(r *web.Request) *web.Response {
	id, err := r.PathInt("option")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	input, err := r.Bind[struct {
		Confirm bool `json:"confirm"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if !input.Confirm {
		return web.Invalid("confirm", lang.Get(r, "Confirm removal of the option."))
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.CheckActor(ctx, adminaccess.ProductsWrite); err != nil {
			return err
		}
		count, err := db.Table("catalog_options").WhereEq("id", id).Delete(ctx)
		if err == nil && count == 0 {
			return sql.ErrNoRows
		}
		return err
	})
	if failure, ok := errors.AsType[*pgconn.PgError](err); ok && failure.Code == "23503" {
		return web.Invalid("confirm", lang.Get(r, "The option is assigned to one or more products."))
	}
	if errors.Is(err, sql.ErrNoRows) {
		return web.Abort(404)
	}
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Eliminated option."))
	return web.RedirectRoute("catalog.options")
}

func save(r *web.Request, id int64) *web.Response {
	var filter catalog.OptionValueFilter
	if id != 0 {
		if err := r.QueryInto(&filter); err != nil {
			return web.Fail(err)
		}
		if !filter.Valid() {
			return web.Abort(400)
		}
	}
	input, err := r.Bind[struct {
		Name      string   `json:"name"`
		NameEN    string   `json:"name_en"`
		Kind      string   `json:"kind"`
		SortOrder int      `json:"sort_order"`
		Values    []string `json:"values"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	input.Name, input.NameEN = strings.TrimSpace(input.Name), strings.TrimSpace(input.NameEN)
	var invalid validation.Errors
	catalog.CheckText(r, &invalid, "name", input.Name, 80, true, false)
	catalog.CheckText(r, &invalid, "name_en", input.NameEN, 80, false, false)
	catalog.CheckOptionPosition(r, &invalid, "sort_order", input.SortOrder)
	if input.Kind == "" {
		input.Kind = catalog.OptionKind(input.Name)
	}
	if input.Kind != catalog.OptionList && input.Kind != catalog.OptionColor {
		invalid.Add("kind", lang.Get(r, "Choose list or color."))
	}
	if id == 0 {
		if len(input.Values) > 100 {
			invalid.Add("values", lang.Get(r, "Insert 100 initial values to the maximum."))
		}
		for i, value := range input.Values {
			input.Values[i] = strings.TrimSpace(value)
			catalog.CheckText(r, &invalid, "values", input.Values[i], 80, true, false)
		}
	}
	if len(invalid) != 0 {
		return web.InvalidErrors(invalid)
	}
	fields := db.Values{"name": input.Name, "name_en": input.NameEN, "kind": input.Kind, "sort_order": input.SortOrder}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.CheckActor(ctx, adminaccess.ProductsWrite); err != nil {
			return err
		}
		options := db.Table("catalog_options")
		if id != 0 {
			count, err := options.WhereEq("id", id).Update(ctx, fields)
			if err == nil && count == 0 {
				return sql.ErrNoRows
			}
			return err
		}
		created, err := options.InsertGetID(ctx, fields)
		if err != nil || len(input.Values) == 0 {
			return err
		}
		rows := make([]db.Values, len(input.Values))
		for i, value := range input.Values {
			rows[i] = db.Values{"option_id": created, "name": value, "sort_order": i}
		}
		return db.Table("catalog_option_values").Insert(ctx, rows...)
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return web.Abort(404)
		}
		switch catalog.Constraint(err) {
		case "catalog_options_unique_name":
			return web.Invalid("name", lang.Get(r, "There is already an option with this name."))
		case "catalog_option_values_unique_name":
			return web.Invalid("values", lang.Get(r, "The option values must be different."))
		}
		return web.Fail(err)
	}
	if id != 0 {
		inertia.Flash(r, "toast", lang.Get(r, "Updated option."))
		return web.Redirect(catalog.OptionEditURL(id, filter.Search, filter.Page))
	}
	inertia.Flash(r, "toast", lang.Get(r, "Created option."))
	return web.RedirectRoute("catalog.options")
}
