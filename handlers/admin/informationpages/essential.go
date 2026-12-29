package informationpages

import (
	"context"
	"slices"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/operationlog"
	"app/support/storecontent"
)

type Templates struct{}
type Assignments struct{}
type Drafts struct{}

func (Templates) Index(r *web.Request) *web.Response {
	list, err := storecontent.LatestTemplates(db.Writer(r))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Content/Templates", inertia.Props{"templates": list, "variables": storecontent.VariableNames})
}

type templateInput struct {
	Kind    string `json:"kind"`
	Version int64  `json:"version"`
	Body    string `json:"body"`
	BodyEN  string `json:"body_en"`
}

func (f *templateInput) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Kind, rule.Required), rule.Field(&f.Version, rule.Min(1)), rule.Field(&f.Body, rule.Required, rule.Max(40000)), rule.Field(&f.BodyEN, rule.Required, rule.Max(40000)))
}

func (Templates) Store(r *web.Request) *web.Response {
	input, err := r.Validate[templateInput]()
	if err != nil {
		return web.Fail(err)
	}
	if _, ok := storecontent.DefinitionFor(input.Kind); !ok || !storecontent.ValidTemplate(input.Body) || !storecontent.ValidTemplate(input.BodyEN) {
		return web.Invalid("kind", lang.Get(r, "Check the information template."))
	}
	if input.Kind == "terms" && (storecontent.Page{Body: input.Body, BodyEN: input.BodyEN, Rich: true, RichEN: true}).HasImages() {
		return web.Fail(storecontent.InvalidTermsImages(r, "kind"))
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		role, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.PagesWrite)
		if err != nil {
			return err
		}
		if !role.Owner() {
			return &web.Error{Status: 403}
		}
		templates, err := storecontent.LatestTemplates(ctx)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(templates, func(t storecontent.Template) bool { return t.Kind == input.Kind })
		if i < 0 || templates[i].Version != input.Version {
			return stalePage(ctx)
		}
		return storecontent.Templates.Insert(ctx, db.Values{"actor": models.CurrentUser(r).ID, "kind": input.Kind, "version": input.Version + 1, "body": input.Body, "body_en": input.BodyEN})
	})
	if db.IsUniqueViolation(err) {
		err = stalePage(r)
	}
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Page saved."))
	return web.Redirect("/admin/content/templates")
}

type roleInput struct {
	Kind         string `json:"kind"`
	Revision     *int64 `json:"revision"`
	PageID       int64  `json:"page_id"`
	PageRevision *int64 `json:"page_revision"`
	Version      int64  `json:"version"`
}

func editRole(r *web.Request, input roleInput, save func(context.Context, storecontent.Binding) error) error {
	if _, ok := storecontent.DefinitionFor(input.Kind); !ok || input.Revision == nil {
		return catalog.Invalid("kind", lang.Get(r, "Check the information template."))
	}
	return operationlog.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.PagesWrite); err != nil {
			return err
		}
		if err := storecontent.LockPages(ctx); err != nil {
			return err
		}
		link, err := storecontent.Roles.WhereEq("kind", input.Kind).First[storecontent.Binding](ctx)
		if err != nil && !db.IsNotFound(err) {
			return err
		}
		if link.Revision != *input.Revision {
			return stalePage(ctx)
		}
		return save(ctx, link)
	})
}

func (Assignments) Store(r *web.Request) *web.Response {
	input, err := r.Bind[roleInput]()
	if err != nil {
		return web.Fail(err)
	}
	err = editRole(r, input, func(ctx context.Context, link storecontent.Binding) error {
		page, err := storecontent.Pages.Find[storecontent.Page](ctx, input.PageID)
		if err != nil {
			return err
		}
		if input.PageRevision == nil || *input.PageRevision != *page.Revision {
			return stalePage(ctx)
		}
		if input.Kind == "terms" && page.HasImages() {
			return storecontent.InvalidTermsImages(ctx, "page_id")
		}
		var current storecontent.Page
		if link.PageID != 0 {
			current, err = storecontent.Pages.Find[storecontent.Page](ctx, link.PageID)
			if err != nil {
				return err
			}
			if current.Published && !page.Published {
				return protectPage(ctx)
			}
		}
		if page.Published {
			if err := storecontent.CheckPublication(ctx, page, current); err != nil {
				return err
			}
		}
		if err := page.StartReview(ctx); err != nil {
			return err
		}
		if link.PageID == 0 {
			return storecontent.Roles.Insert(ctx, db.Values{"kind": input.Kind, "page_id": page.ID})
		}
		_, err = storecontent.Roles.WhereEq("kind", input.Kind).Update(ctx, db.Values{"page_id": page.ID, "revision": link.Revision + 1})
		return err
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Page saved."))
	return web.Redirect(path)
}

func (Drafts) Store(r *web.Request) *web.Response {
	input, err := r.Bind[roleInput]()
	if err != nil {
		return web.Fail(err)
	}
	list, _ := services.From(r).InformationTemplates(r)
	i := slices.IndexFunc(list, func(t storecontent.Template) bool { return t.Kind == input.Kind })
	if i < 0 || list[i].Version != input.Version {
		return web.Fail(stalePage(r))
	}
	var id int64
	err = editRole(r, input, func(ctx context.Context, link storecontent.Binding) error {
		store, err := storecontent.LoadIdentity(ctx)
		if err != nil {
			return err
		}
		filled, err := storecontent.Populate(ctx, store, list[i:i+1])
		if err != nil {
			return err
		}
		id, err = storecontent.AddDraft(ctx, filled[0], store, link.PageID == 0)
		return err
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(path + "/" + strconv.FormatInt(id, 10))
}

func protectPage(ctx context.Context) error {
	return catalog.Invalid("published", lang.Get(ctx, "Assign another published page before removing this information."))
}
