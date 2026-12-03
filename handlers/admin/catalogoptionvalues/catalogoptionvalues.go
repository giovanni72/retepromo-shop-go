package catalogoptionvalues

import (
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/support/catalog"
)

func Store(r *web.Request) *web.Response {
	id, err := r.PathInt("option")
	if err != nil {
		return web.Fail(err)
	}
	var value struct {
		Name      string `json:"value_name"`
		SortOrder int    `json:"value_sort_order"`
	}
	if err := r.BindInto(&value); err != nil {
		return web.Fail(err)
	}
	var invalid validation.Errors
	catalog.CheckText(&invalid, "value_name", value.Name, 80, true, false)
	if value.SortOrder < 0 || value.SortOrder > 9999 {
		invalid.Add("value_sort_order", "Inserisci una posizione da 0 a 9999.")
	}
	if len(invalid) != 0 {
		return web.InvalidErrors(invalid)
	}
	if _, err := db.Table("catalog_options").WhereEq("id", id).Value[int64](r, "id"); err != nil {
		return web.Fail(err)
	}
	if err := db.Table("catalog_option_values").Insert(r, db.Values{
		"option_id": id, "name": value.Name, "sort_order": value.SortOrder,
	}); err != nil {
		if db.IsUniqueViolation(err) {
			return web.Invalid("value_name", "Questa opzione contiene già un valore con lo stesso nome.")
		}
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Valore aggiunto.")
	return web.RedirectRoute("catalog.options")
}
