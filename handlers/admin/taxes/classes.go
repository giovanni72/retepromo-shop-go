package taxes

import (
	"context"
	"database/sql"

	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/support/catalog"
	"app/support/checkout"
	"app/support/fiscal"
)

func StoreClass(r *web.Request) *web.Response { return saveClass(r, 0, nil) }

func UpdateClass(r *web.Request) *web.Response {
	id, err := r.PathInt("class")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	return saveClass(r, id, nil)
}

type classInput struct {
	fiscal.RevisionInput
	Name        string `json:"name"`
	Description string `json:"description"`
	RateID      int64  `json:"rate_id"`
	Active      bool   `json:"active"`
}

func saveClass(r *web.Request, id int64, editor *entryEditor) *web.Response {
	var input classInput
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	var invalid validation.Errors
	catalog.CheckText(r, &invalid, "name", input.Name, 80, true, false)
	catalog.CheckText(r, &invalid, "description", input.Description, 1000, false, true)
	if len(invalid) > 0 {
		return editor.failed(r, input, &web.InputError{Fields: invalid})
	}
	savedID := id
	err := writeFiscal(r, input.FiscalRevision, func(ctx context.Context, settings fiscal.Settings) error {
		rate := fiscal.Rates.WhereEq("id", input.RateID)
		if input.Active {
			rate = rate.WhereEq("active", true)
		}
		exists, err := rate.Exists(ctx)
		if err != nil {
			return err
		}
		if !exists {
			return catalog.Invalid("rate_id", lang.Get(r, "Choose an existing rate, active if the class is active."))
		}
		values := db.Values{"name": input.Name, "description": input.Description, "active": input.Active, "rate_id": input.RateID}
		if id == 0 {
			var err error
			savedID, err = fiscal.Classes.InsertGetID(ctx, values)
			return err
		}
		if !input.Active {
			if settings.DefaultClassID != nil && *settings.DefaultClassID == id {
				return catalog.Invalid("active", lang.Get(r, "Choose another default class before deactivating it."))
			}
			if settings.ChargeClasses.Uses(id) {
				return catalog.Invalid("active", lang.Get(r, "The class is assigned to shipments or payment fees."))
			}
			products, err := db.Table("catalog_products").WhereEq("tax_class_id", id).WhereEq("status", models.CatalogPublished).Exists(ctx)
			if err != nil {
				return err
			}
			rules, err := fiscal.Rules.WhereEq("class_id", id).Exists(ctx)
			if err != nil {
				return err
			}
			zoneRules, err := fiscal.ZoneRules.WhereEq("class_id", id).Exists(ctx)
			if err != nil {
				return err
			}
			methods, err := checkout.Methods.WhereEq("tax_class_id", id).WhereEq("active", true).Exists(ctx)
			if err != nil {
				return err
			}
			if methods {
				return catalog.Invalid("active", lang.Get(r, "The class is assigned to an active checkout method."))
			}
			if products || rules || zoneRules {
				return catalog.Invalid("active", lang.Get(r, "The class is used by a product published or by a geographical tax rule."))
			}
		}
		return update(ctx, fiscal.Classes, id, values)
	})
	return editor.saved(r, savedID, input, err)
}

func DestroyClass(r *web.Request) *web.Response { return destroy(r, "class", fiscal.Classes) }

func update(ctx context.Context, table *db.Query, id int64, values db.Values) error {
	count, err := table.WhereEq("id", id).Update(ctx, values)
	if err == nil && count == 0 {
		return sql.ErrNoRows
	}
	return err
}

func destroy(r *web.Request, param string, table *db.Query) *web.Response {
	id, err := r.PathInt(param)
	if err != nil {
		return web.Fail(err)
	}
	var input fiscal.RevisionInput
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	return write(r, input.FiscalRevision, func(ctx context.Context, _ fiscal.Settings) error {
		_, err := table.WhereEq("id", id).Delete(ctx)
		return err
	})
}
