package catalogreferences

import (
	"database/sql"
	"errors"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/str"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/support/catalog"
)

func Index(r *web.Request) *web.Response {
	choices, err := catalog.Choices(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Catalog/References", inertia.Props{"references": choices})
}

func Store(r *web.Request) *web.Response {
	kind := r.PathValue("kind")
	table := map[string]string{"categories": "catalog_categories", "brands": "catalog_brands"}[kind]
	if table == "" {
		return web.Abort(404)
	}
	var input struct {
		Name        string `json:"name"`
		Slug        string `json:"slug" transform:"lowercase"`
		Description string `json:"description"`
		ParentID    *int64 `json:"parent_id"`
		SortOrder   int    `json:"sort_order"`
		LogoKey     string `json:"logo_key"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if input.Slug == "" {
		input.Slug = str.Slug(input.Name)
	}
	var invalid validation.Errors
	catalog.CheckText(&invalid, "name", input.Name, 120, true, false)
	catalog.CheckText(&invalid, "description", input.Description, 4000, false, true)
	if !catalog.ValidSlug(input.Slug) {
		invalid.Add("slug", "Usa lettere minuscole, numeri e trattini.")
	}
	if input.SortOrder < 0 || input.SortOrder > catalog.MaxQuantity {
		invalid.Add("sort_order", "Inserisci una posizione da 0 a 999999.")
	}
	if !catalog.ValidImage(input.LogoKey) {
		invalid.Add("logo_key", "Inserisci un URL HTTP(S) o un percorso pubblico valido.")
	}
	if len(invalid) != 0 {
		return web.InvalidErrors(invalid)
	}
	values := db.Values{"name": input.Name, "slug": input.Slug, "description": input.Description, "sort_order": input.SortOrder}
	if kind == "categories" && input.ParentID != nil {
		if _, err := db.Table(table).WhereEq("id", *input.ParentID).Value[int64](r, "id"); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return web.Invalid("parent_id", "Scegli una categoria esistente.")
			}
			return web.Fail(err)
		}
		values["parent_id"] = input.ParentID
	}
	if kind == "brands" && input.LogoKey != "" {
		values["logo_key"] = strings.TrimSpace(input.LogoKey)
	}
	if err := db.Table(table).Insert(r, values); err != nil {
		if db.IsUniqueViolation(err) {
			return web.Invalid("slug", "Questo indirizzo è già in uso.")
		}
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Voce di catalogo creata.")
	return web.RedirectRoute("catalog.references")
}
