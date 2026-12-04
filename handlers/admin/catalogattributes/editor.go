package catalogattributes

import (
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/support/adminaccess"
	"app/support/catalog"
)

func (d Directory) Create(r *web.Request) *web.Response {
	page, ok := directoryPage(r)
	if !ok {
		return web.Abort(400)
	}
	return d.renderEditor(r, page, 0, nil, nil)
}

func (d Directory) Edit(r *web.Request) *web.Response {
	id, err := r.PathInt("entry")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	page, ok := directoryPage(r)
	if !ok {
		return web.Abort(400)
	}
	return d.renderEditor(r, page, id, nil, nil)
}

func (d Directory) renderEditor(r *web.Request, page int, id int64, draft *definitionForm, issues validation.Errors) *web.Response {
	ctx := db.Writer(r)
	var existing catalog.Attribute
	if id != 0 {
		var err error
		if d == Groups {
			existing.AttributeGroup, err = catalog.AttributeGroups.Find[catalog.AttributeGroup](ctx, id)
		} else {
			existing, err = catalog.Attributes.Find[catalog.Attribute](ctx, id)
		}
		if err != nil {
			return web.Fail(err)
		}
	}
	input := definitionForm{Name: existing.Name, NameEN: existing.NameEN, GroupID: existing.GroupID,
		SortOrder: existing.SortOrder, Revision: &existing.Revision}
	if draft != nil {
		input = *draft
	}
	props := inertia.Props{
		"kind": d, "entryID": id, "entry": input, "savedName": existing.Name,
		"backURL": d.path() + pageSuffix(page), "editorURL": d.editorURL(id, page),
		"csrfToken": r.Session().Token(), "notice": r.Session().Get("attribute_notice"),
		"canWrite": adminaccess.Current(r).Has(adminaccess.ProductsWrite), "issues": issues,
	}
	if d == Items {
		groups, err := catalog.AttributeGroups.Select("id", "name").
			OrderBy("sort_order").OrderByRaw("lower(name)").OrderBy("id").Get[catalog.Choice](ctx)
		if err != nil {
			return web.Fail(err)
		}
		props["choices"] = groups
	}
	response := inertia.Render("Admin/Catalog/AttributeForm", props)
	if len(issues) != 0 {
		return response.WithStatus(422)
	}
	return response
}
