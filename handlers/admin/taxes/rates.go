package taxes

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/support/catalog"
	"app/support/fiscal"
)

func StoreRate(r *web.Request) *web.Response { return saveRate(r, 0, nil) }

func UpdateRate(r *web.Request) *web.Response {
	id, err := r.PathInt("rate")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	return saveRate(r, id, nil)
}

type rateInput struct {
	fiscal.RevisionInput
	Name        string                        `json:"name"`
	Description validation.Sometimes[*string] `json:"description"`
	Percentage  string                        `json:"percentage"`
	Active      bool                          `json:"active"`
}

func saveRate(r *web.Request, id int64, editor *entryEditor) *web.Response {
	var input rateInput
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	var invalid validation.Errors
	catalog.CheckText(r, &invalid, "name", input.Name, 80, true, false)
	description, hasDescription := input.Description.Get()
	if description != nil {
		catalog.CheckText(r, &invalid, "description", *description, 500, false, true)
	}
	rate, ok := catalog.PriceCents(input.Percentage)
	if !ok || rate > 10000 {
		invalid.Add("percentage", lang.Get(r, "Enter a percentage from 0 to 100 with a maximum of two decimals."))
	}
	if len(invalid) > 0 {
		return editor.failed(r, input, &web.InputError{Fields: invalid})
	}
	savedID := id
	err := writeFiscal(r, input.FiscalRevision, func(ctx context.Context, _ fiscal.Settings) error {
		values := db.Values{"name": input.Name, "basis_points": rate, "active": input.Active}
		if hasDescription {
			values["description"] = ""
			if description != nil {
				values["description"] = *description
			}
		}
		if id == 0 {
			var err error
			savedID, err = fiscal.Rates.InsertGetID(ctx, values)
			return err
		}
		if !input.Active {
			classes, err := fiscal.Classes.WhereEq("rate_id", id).WhereEq("active", true).Exists(ctx)
			if err != nil {
				return err
			}
			rules, err := fiscal.Rules.WhereEq("rate_id", id).Exists(ctx)
			if err != nil {
				return err
			}
			zoneRules, err := fiscal.ZoneRules.WhereEq("rate_id", id).Exists(ctx)
			if err != nil {
				return err
			}
			if classes || rules || zoneRules {
				return catalog.Invalid("active", lang.Get(r, "The rate is used by an active class or by a geographical tax rule."))
			}
		}
		return update(ctx, fiscal.Rates, id, values)
	})
	return editor.saved(r, savedID, input, err)
}

func DestroyRate(r *web.Request) *web.Response { return destroy(r, "rate", fiscal.Rates) }
