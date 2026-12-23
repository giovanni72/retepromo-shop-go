package productattributes

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/operationlog"
)

type assignmentForm struct {
	catalog.AttributeValue
	Revision *int64 `json:"revision"`
	Confirm  bool   `json:"confirm"`
}

type assignmentPath struct {
	product   int64
	attribute int64
}

func readPath(r *web.Request) (assignmentPath, bool) {
	var path assignmentPath
	var err error
	path.product, err = r.PathInt("product")
	if err != nil || path.product < 1 {
		return path, false
	}
	if r.PathValue("attribute") != "" {
		path.attribute, err = r.PathInt("attribute")
		if err != nil || path.attribute < 1 {
			return path, false
		}
	}
	return path, true
}

func (path assignmentPath) productURL() string {
	return fmt.Sprintf("/admin/catalog/products/%d", path.product)
}

func (path assignmentPath) editorURL() string {
	if path.attribute == 0 {
		return path.productURL() + "/attributes/new"
	}
	return fmt.Sprintf("%s/attributes/%d", path.productURL(), path.attribute)
}

func Create(r *web.Request) *web.Response { return editor(r) }
func Edit(r *web.Request) *web.Response   { return editor(r) }

func editor(r *web.Request) *web.Response {
	path, valid := readPath(r)
	if !valid {
		return web.Abort(404)
	}
	return renderEditor(r, path, nil, nil)
}

func Store(r *web.Request) *web.Response   { return save(r, false) }
func Update(r *web.Request) *web.Response  { return save(r, false) }
func Destroy(r *web.Request) *web.Response { return save(r, true) }

func save(r *web.Request, remove bool) *web.Response {
	path, valid := readPath(r)
	if !valid {
		return web.Abort(404)
	}
	input, err := r.Bind[assignmentForm]()
	if err != nil {
		return web.Fail(err)
	}
	var invalid validation.Errors
	if remove {
		if !input.Confirm {
			invalid.Add("confirm", lang.Get(r, "Confirm removal of the attribute from the product."))
		}
	} else {
		if path.attribute == 0 && input.AttributeID < 1 {
			invalid.Add("attribute_id", lang.Get(r, "Choose an attribute to be assigned."))
		}
		catalog.CheckAttributeValue(r, &invalid, "", input.AttributeValue)
	}
	if len(invalid) != 0 {
		if remove {
			return renderEditor(r, path, nil, invalid)
		}
		return renderEditor(r, path, &input, invalid)
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.CheckActor(ctx, adminaccess.ProductsWrite); err != nil {
			return err
		}
		product, err := catalog.ProductForUpdate(ctx, path.product)
		if err != nil {
			return err
		}
		if input.Revision == nil || *input.Revision != product.Revision {
			return catalog.Invalid("revision", lang.Get(r, "The product has changed. Reopen the card before retrying."))
		}
		rows := catalog.ProductAttributeValues(path.product)
		if remove {
			count, err := rows.WhereEq("attribute_id", path.attribute).Delete(ctx)
			if err != nil {
				return err
			}
			if count == 0 {
				return sql.ErrNoRows
			}
		} else if err := writeValue(ctx, path, rows, input.AttributeValue); err != nil {
			return err
		}
		_, err = db.Table("catalog_products").WhereEq("id", path.product).Update(ctx, db.Values{
			"updated_at": date.Now(ctx), "revision": product.Revision + 1,
		})
		return err
	})
	if db.IsUniqueViolation(err) {
		err = catalog.Invalid("attribute_id", lang.Get(r, "This attribute is already assigned to the product."))
	} else if failure, ok := errors.AsType[*pgconn.PgError](err); ok && failure.Code == "23503" {
		err = catalog.Invalid("attribute_id", lang.Get(r, "The selected attribute is not available."))
	}
	if err != nil {
		var inputError *web.InputError
		if errors.As(err, &inputError) {
			if remove {
				return renderEditor(r, path, nil, inputError.Fields)
			}
			return renderEditor(r, path, &input, inputError.Fields)
		}
		return web.Fail(err)
	}
	if remove {
		inertia.Flash(r, "toast", lang.Get(r, "Attributed removed from the product."))
		return web.Redirect(path.productURL() + "?section=attributes")
	}
	if path.attribute == 0 {
		path.attribute = input.AttributeID
	}
	return web.Redirect(path.editorURL()).With("attribute_notice", lang.Get(r, "Changes saved."))
}

func writeValue(ctx context.Context, path assignmentPath, rows *db.Query, input catalog.AttributeValue) error {
	values := db.Values{"value": input.Value, "value_en": input.ValueEN}
	if input.SortOrder != nil {
		values["position"] = *input.SortOrder
	}
	if path.attribute > 0 {
		count, err := rows.WhereEq("attribute_id", path.attribute).Update(ctx, values)
		if err == nil && count == 0 {
			return sql.ErrNoRows
		}
		return err
	}
	count, err := rows.Count(ctx)
	if err != nil {
		return err
	}
	if count >= catalog.MaxProductAttributes {
		return catalog.Invalid("attribute_id", lang.Get(ctx, "You can assign up to 100 attributes."))
	}
	values["product_id"], values["attribute_id"] = path.product, input.AttributeID
	if input.SortOrder == nil {
		values["position"] = 0
	}
	return rows.Insert(ctx, values)
}

func renderEditor(r *web.Request, path assignmentPath, draft *assignmentForm, issues validation.Errors) *web.Response {
	ctx := db.Writer(r)
	product, err := db.Table("catalog_products").Find[models.CatalogProduct](ctx, path.product)
	if err != nil {
		return web.Fail(err)
	}
	rows := catalog.ProductAttributeValues(path.product)
	choicesQuery := db.Table("catalog_attributes AS entries").Join("catalog_attribute_groups AS groups", "groups.id", "=", "entries.group_id").
		Select("entries.id").SelectRaw("groups.name || ' · ' || entries.name AS name")
	input := assignmentForm{Revision: &product.Revision, AttributeValue: catalog.AttributeValue{SortOrder: new(0)}}
	var choices []catalog.Choice
	if path.attribute > 0 {
		input.AttributeValue, err = rows.WhereEq("attribute_id", path.attribute).First[catalog.AttributeValue](ctx)
		if err != nil {
			return web.Fail(err)
		}
		choices, err = choicesQuery.WhereEq("entries.id", path.attribute).Get[catalog.Choice](ctx)
	} else {
		count, countErr := rows.Count(ctx)
		if countErr != nil {
			return web.Fail(countErr)
		}
		if count >= catalog.MaxProductAttributes {
			choices = []catalog.Choice{}
		} else {
			choices, err = choicesQuery.WhereNotIn("entries.id", rows.Select("attribute_id")).
				OrderBy("groups.sort_order").OrderByRaw("lower(groups.name)").OrderBy("groups.id").
				OrderBy("entries.sort_order").OrderByRaw("lower(entries.name)").OrderBy("entries.id").Get[catalog.Choice](ctx)
		}
	}
	if err != nil {
		return web.Fail(err)
	}
	if draft != nil {
		input = *draft
		if path.attribute > 0 {
			input.AttributeID = path.attribute
		}
	}
	response := inertia.Render("Admin/Catalog/AttributeForm", inertia.Props{
		"kind": "product", "entryID": path.attribute, "entry": input, "savedName": product.Name, "choices": choices,
		"backURL": path.productURL() + "?section=attributes", "editorURL": path.editorURL(),
		"csrfToken": r.Session().Token(), "notice": r.Session().Get("attribute_notice"),
		"canWrite": adminaccess.Current(r).Has(adminaccess.ProductsWrite), "issues": issues,
	})
	if len(issues) != 0 {
		return response.WithStatus(422)
	}
	return response
}
