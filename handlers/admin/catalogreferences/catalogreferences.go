package catalogreferences

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/str"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/media"
	"app/support/operationlog"
)

var tables = map[string]string{"categories": "catalog_categories", "brands": "catalog_brands"}

type ReferenceFields struct {
	Name        string `json:"name"`
	Slug        string `json:"slug" transform:"lowercase"`
	Description string `json:"description"`
	ParentID    *int64 `json:"parent_id"`
	SortOrder   int    `json:"sort_order"`
	Active      *bool  `json:"active"`
}

type reference struct {
	ID int64 `json:"id"`
	ReferenceFields
	LogoKey *string                `json:"logo_key"`
	English *catalog.ReferenceText `json:"english" db:"-"`
}

type referenceInput struct {
	ReferenceFields
	LogoKey       validation.Sometimes[*string] `json:"logo_key"`
	English       *catalog.ReferenceText        `json:"english"`
	NameEN        string                        `json:"name_en"`
	DescriptionEN string                        `json:"description_en"`
	Action        string                        `json:"editor_action"`
	ImageSearch   string                        `json:"image_search"`
}

func Index(r *web.Request) *web.Response {
	choices := make(map[string][]catalog.Choice, 2)
	entries := make(map[string][]reference, 2)
	for kind, table := range tables {
		if !adminaccess.Current(r).Has(accessFor(kind, false)) {
			entries[kind] = []reference{}
			choices[kind] = []catalog.Choice{}
			continue
		}
		columns := []string{"id", "name", "slug", "description", "sort_order", "active"}
		if kind == "categories" {
			columns = append(columns, "parent_id")
		}
		query := db.Table(table).Select(columns...)
		if kind == "brands" {
			query = query.SelectRaw(referenceLogoSQL)
		}
		rows, err := query.OrderBy("sort_order").OrderBy("name").OrderBy("id").Get[reference](r)
		if err != nil {
			return web.Fail(err)
		}
		translations, err := db.Table(table+"_translations").WhereEq("locale", "en").Get[struct {
			EntityID int64 `json:"entity_id"`
			catalog.ReferenceText
		}](r)
		if err != nil {
			return web.Fail(err)
		}
		english := make(map[int64]*catalog.ReferenceText, len(translations))
		for _, row := range translations {
			english[row.EntityID] = &row.ReferenceText
		}
		for i := range rows {
			rows[i].English = english[rows[i].ID]
		}
		entries[kind] = rows
		choices[kind] = make([]catalog.Choice, 0, len(rows))
		for _, row := range rows {
			choices[kind] = append(choices[kind], catalog.Choice{ID: row.ID, Name: row.Name, Active: row.Active != nil && *row.Active})
		}
	}
	if adminaccess.Current(r).Has(adminaccess.TaxesRead) {
		taxClasses, err := db.Table("catalog_tax_classes").Select("id", "name", "active").OrderBy("name").Get[catalog.Choice](r)
		if err != nil {
			return web.Fail(err)
		}
		choices["taxClasses"] = taxClasses
	}
	return inertia.Render("Admin/Catalog/References", inertia.Props{"references": choices, "entries": entries})
}

func Store(r *web.Request) *web.Response { return save(r, r.PathValue("kind"), 0, nil) }
func Update(r *web.Request) *web.Response {
	id, err := r.PathInt("reference")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	return save(r, r.PathValue("kind"), id, nil)
}

func save(r *web.Request, kind string, id int64, filters *directoryFilters) *web.Response {
	table := tables[kind]
	if table == "" {
		return web.Abort(404)
	}
	if err := adminaccess.Require(r, accessFor(kind, true)); err != nil {
		return web.Fail(err)
	}
	input, err := r.Bind[referenceInput]()
	if err != nil {
		return web.Fail(err)
	}
	directory := Directory(kind)
	if filters != nil {
		if input.English == nil {
			input.English = &catalog.ReferenceText{Name: input.NameEN, Description: input.DescriptionEN}
		}
		if input.Action != "" {
			return directory.renderEditor(r, *filters, id, &input, nil)
		}
	}
	submittedID := id
	respond := func(err error) *web.Response {
		if filters == nil {
			return saved(r, err)
		}
		var invalid *web.InputError
		if errors.As(err, &invalid) {
			return directory.renderEditor(r, *filters, submittedID, &input, invalid.Fields)
		}
		if err != nil {
			return web.Fail(err)
		}
		return web.Redirect(directory.editorPath(id)+filters.suffix()).With("taxonomy_notice", lang.Get(r, "Changes saved."))
	}
	if input.Slug == "" {
		input.Slug = str.Slug(input.Name)
	}
	var invalid validation.Errors
	catalog.CheckText(r, &invalid, "name", input.Name, 120, true, false)
	catalog.CheckText(r, &invalid, "description", input.Description, 4000, false, true)
	if !catalog.ValidSlug(input.Slug) {
		invalid.Add("slug", lang.Get(r, "Use tiny letters, numbers and hyphens."))
	}
	if input.SortOrder < 0 || input.SortOrder > catalog.MaxQuantity {
		invalid.Add("sort_order", lang.Get(r, "Enter a position from 0 to 999999."))
	}
	logo, validLogo := media.ParseReference(input.LogoKey.Value, catalog.ValidImage)
	if kind == "brands" && !validLogo {
		invalid.Add("logo_key", lang.Get(r, "Choose an image from the library or enter a valid HTTP(S) URL."))
	}
	if len(invalid) > 0 {
		return respond(&web.InputError{Fields: invalid})
	}

	err = operationlog.Transaction(r, func(ctx context.Context) error {
		role, err := adminaccess.CheckActor(ctx, accessFor(kind, true))
		if err != nil {
			return err
		}
		values := db.Values{"name": input.Name, "slug": input.Slug, "description": input.Description, "sort_order": input.SortOrder}
		if input.Active != nil {
			values["active"] = *input.Active
		}
		switch kind {
		case "categories":
			// Serialize parent changes so two concurrent moves cannot create a cycle.
			if err := catalog.LockCategoryTree(ctx); err != nil {
				return err
			}
			if input.ParentID != nil {
				if err := checkParent(ctx, id, *input.ParentID); err != nil {
					return err
				}
			}
			values["parent_id"] = input.ParentID
		case "brands":
			if input.LogoKey.Present {
				if err := authorizeLogo(ctx, id, logo, role.Has(adminaccess.MediaRead)); err != nil {
					return err
				}
				values["logo_key"], values["logo_media_id"] = logo.ImageKey, logo.MediaID
			}
		}
		if id == 0 {
			var err error
			id, err = db.Table(table).InsertGetID(ctx, values)
			if err != nil {
				return err
			}
		} else {
			updated, err := db.Table(table).WhereEq("id", id).Update(ctx, values)
			if err != nil {
				return err
			}
			if updated == 0 {
				return sql.ErrNoRows
			}
			if kind == "brands" && input.LogoKey.Present {
				grants := db.Table("catalog_image_grants").WhereEq("brand_id", id)
				if logo.ImageKey != nil {
					grants = grants.Where("digest", "<>", media.SharedHash(*logo.ImageKey))
				}
				if _, err := grants.Delete(ctx); err != nil {
					return err
				}
			}
		}
		if input.English != nil {
			return catalog.SaveReferenceEnglish(ctx, table, id, input.English)
		}
		return nil
	})
	if db.IsUniqueViolation(err) {
		err = catalog.Invalid("slug", lang.Get(r, "This address is already in use."))
	}
	return respond(err)
}

func authorizeLogo(ctx context.Context, id int64, logo media.Reference, canReadMedia bool) error {
	if logo.MediaID == nil {
		return nil
	}
	if !canReadMedia {
		if id == 0 {
			return auth.Allow(false)
		}
		current, err := db.Table("catalog_brands").WhereEq("id", id).LockForUpdate().Value[*int64](ctx, "logo_media_id")
		if err != nil {
			return err
		}
		if current == nil || *current != *logo.MediaID {
			return auth.Allow(false)
		}
	}
	return media.CheckReferences(ctx, map[string]media.Reference{"logo_key": logo})
}

func checkParent(ctx context.Context, id, parentID int64) error {
	ancestors, err := db.Select[int64](ctx, `
 WITH RECURSIVE ancestors AS (
   SELECT id,parent_id FROM catalog_categories WHERE id=?
   UNION
   SELECT parent.id,parent.parent_id FROM catalog_categories parent JOIN ancestors child ON child.parent_id=parent.id
 )
 SELECT id FROM ancestors`, parentID)
	if err != nil {
		return err
	}
	if len(ancestors) == 0 {
		return catalog.Invalid("parent_id", lang.Get(ctx, "Choose an existing category."))
	}
	for _, ancestor := range ancestors {
		if ancestor == id {
			return catalog.Invalid("parent_id", lang.Get(ctx, "The upper category cannot be the same category or its descendant."))
		}
	}
	return nil
}

func Destroy(r *web.Request) *web.Response {
	return destroy(r, r.PathValue("kind"), nil)
}

func destroy(r *web.Request, kind string, filters *directoryFilters) *web.Response {
	table := tables[kind]
	if table == "" {
		return web.Abort(404)
	}
	if err := adminaccess.Require(r, accessFor(kind, true)); err != nil {
		return web.Fail(err)
	}
	id, err := r.PathInt("reference")
	if err != nil {
		return web.Fail(err)
	}
	directory := Directory(kind)
	if filters != nil {
		form, err := r.Bind[struct {
			Confirm bool `json:"confirm"`
		}]()
		if err != nil {
			return web.Fail(err)
		}
		if !form.Confirm {
			return directory.renderEditor(r, *filters, id, nil,
				validation.Errors{{Field: "confirm", Messages: []string{lang.Get(r, "Confirm deletion of the entry.")}}})
		}
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.CheckActor(ctx, accessFor(kind, true)); err != nil {
			return err
		}
		count, err := db.Table(table).WhereEq("id", id).Delete(ctx)
		if filters != nil && err == nil && count == 0 {
			return sql.ErrNoRows
		}
		return err
	})
	if failure, ok := errors.AsType[*pgconn.PgError](err); ok && failure.Code == "23503" {
		const message = "The entry is used by products or subcategories."
		if filters != nil {
			return directory.renderEditor(r, *filters, id, nil,
				validation.Errors{{Field: "confirm", Messages: []string{lang.Get(r, message)}}})
		}
		return web.Invalid("reference", lang.Get(r, message))
	}
	if filters != nil {
		if err != nil {
			return web.Fail(err)
		}
		return web.Redirect(directory.path()+filters.suffix()).With("taxonomy_notice", lang.Get(r, "Entry deleted."))
	}
	return saved(r, err)
}

func accessFor(kind string, write bool) adminaccess.Permission {
	if kind == "brands" {
		if write {
			return adminaccess.BrandsWrite
		}
		return adminaccess.BrandsRead
	}
	if write {
		return adminaccess.CategoriesWrite
	}
	return adminaccess.CategoriesRead
}

func saved(r *web.Request, err error) *web.Response {
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Up-to-date catalogue entries."))
	return web.RedirectRoute("catalog.references")
}
