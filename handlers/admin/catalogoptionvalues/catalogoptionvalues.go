package catalogoptionvalues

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

func Store(r *web.Request) *web.Response {
	return save(r, 0)
}

func Update(r *web.Request) *web.Response {
	id, err := r.PathInt("value")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	return save(r, id)
}

func Destroy(r *web.Request) *web.Response {
	option, err := r.PathInt("option")
	if err != nil || option < 1 {
		return web.Abort(404)
	}
	id, err := r.PathInt("value")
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
	input, err := r.Bind[struct {
		Confirm bool `json:"confirm"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if !input.Confirm {
		return web.Invalid("confirm", lang.Get(r, "Confirm deletion of value."))
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.CheckActor(ctx, adminaccess.ProductsWrite); err != nil {
			return err
		}
		count, err := db.Table("catalog_option_values").WhereEq("option_id", option).WhereEq("id", id).Delete(ctx)
		if err == nil && count == 0 {
			return sql.ErrNoRows
		}
		return err
	})
	if failure, ok := errors.AsType[*pgconn.PgError](err); ok && failure.Code == "23503" {
		return web.Invalid("confirm", lang.Get(r, "The value is assigned to one or more variants."))
	}
	if errors.Is(err, sql.ErrNoRows) {
		return web.Abort(404)
	}
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Value cleared."))
	return web.Redirect(catalog.OptionEditURL(option, filter.Search, filter.Page))
}

func save(r *web.Request, valueID int64) *web.Response {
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
	value, err := r.Bind[struct {
		Name      string `json:"value_name"`
		NameEN    string `json:"value_name_en"`
		SortOrder int    `json:"value_sort_order"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	value.Name, value.NameEN = strings.TrimSpace(value.Name), strings.TrimSpace(value.NameEN)
	var invalid validation.Errors
	catalog.CheckText(r, &invalid, "value_name", value.Name, 80, true, false)
	catalog.CheckText(r, &invalid, "value_name_en", value.NameEN, 80, false, false)
	catalog.CheckOptionPosition(r, &invalid, "value_sort_order", value.SortOrder)
	if len(invalid) != 0 {
		return web.InvalidErrors(invalid)
	}
	fields := db.Values{"name": value.Name, "name_en": value.NameEN, "sort_order": value.SortOrder}
	if err := operationlog.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.CheckActor(ctx, adminaccess.ProductsWrite); err != nil {
			return err
		}
		table := db.Table("catalog_option_values")
		if valueID != 0 {
			count, err := table.WhereEq("option_id", id).WhereEq("id", valueID).Update(ctx, fields)
			if err != nil {
				return err
			}
			if count == 0 {
				return sql.ErrNoRows
			}
		} else {
			if _, err := db.Table("catalog_options").WhereEq("id", id).SharedLock().Value[int64](ctx, "id"); err != nil {
				return err
			}
			fields["option_id"] = id
			created, err := table.InsertGetID(ctx, fields)
			if err != nil {
				return err
			}
			valueID = created
		}
		page, err := catalog.OptionValuePage(ctx, id, valueID, filter.Search)
		if err != nil {
			return err
		}
		if page == 0 && filter.Search != "" {
			filter.Search = ""
			page, err = catalog.OptionValuePage(ctx, id, valueID, "")
		}
		filter.Page = page
		return err
	}); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return web.Abort(404)
		}
		if db.IsUniqueViolation(err) {
			return web.Invalid("value_name", lang.Get(r, "This option already contains a value with the same name."))
		}
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Saved value."))
	return web.Redirect(catalog.OptionEditURL(id, filter.Search, filter.Page))
}
