package catalogoptions

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/support/catalog"
)

func Index(r *web.Request) *web.Response {
	options, err := catalog.Options(r, nil, true)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Catalog/Options", inertia.Props{"options": options})
}

func Store(r *web.Request) *web.Response {
	var input struct {
		Name      string   `json:"name"`
		SortOrder int      `json:"sort_order"`
		Values    []string `json:"values"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	var invalid validation.Errors
	catalog.CheckText(&invalid, "name", input.Name, 80, true, false)
	if input.SortOrder < 0 || input.SortOrder > 9999 {
		invalid.Add("sort_order", "Inserisci una posizione da 0 a 9999.")
	}
	if len(input.Values) == 0 || len(input.Values) > 100 {
		invalid.Add("values", "Inserisci da 1 a 100 valori iniziali.")
	}
	for _, value := range input.Values {
		catalog.CheckText(&invalid, "values", value, 80, true, false)
	}
	if len(invalid) != 0 {
		return web.InvalidErrors(invalid)
	}
	err := db.Transaction(r, func(ctx context.Context) error {
		id, err := db.Table("catalog_options").InsertGetID(ctx, db.Values{
			"name": input.Name, "sort_order": input.SortOrder,
		})
		if err != nil {
			return err
		}
		rows := make([]db.Values, len(input.Values))
		for i, value := range input.Values {
			rows[i] = db.Values{"option_id": id, "name": value, "sort_order": i}
		}
		return db.Table("catalog_option_values").Insert(ctx, rows...)
	})
	if err != nil {
		switch catalog.Constraint(err) {
		case "catalog_options_unique_name":
			return web.Invalid("name", "Esiste già un’opzione con questo nome.")
		case "catalog_option_values_unique_name":
			return web.Invalid("values", "I valori dell’opzione devono essere diversi.")
		}
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Opzione creata.")
	return web.RedirectRoute("catalog.options")
}
