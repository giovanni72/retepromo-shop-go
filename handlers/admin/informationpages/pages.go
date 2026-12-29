package informationpages

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/str"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/operationlog"
	"app/support/storecontent"
)

const path = "/admin/content/pages"
const pageBodyLimit = 60000
const stalePageMessage = "The page changed. Reopen the form before continuing."

func Index(r *web.Request) *web.Response {
	page, err := storecontent.Pages.Select("id", "slug", "name", "published", "header_menu", "footer_menu", "sort_order", "revision", "template_version", "template_kind").
		OrderBy("sort_order").OrderBy("id").Paginate[storecontent.Page](r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}
	if services.From(r).Network != nil {
		return inertia.Render("Admin/Content/Pages", inertia.Props{"pages": page.WithQueryString(), "notice": r.Session().Get("page_notice")})
	}
	coverage, err := storecontent.Inspect(db.Writer(r))
	if err != nil {
		return web.Fail(err)
	}
	list, offline := services.From(r).InformationTemplates(r)
	store, err := storecontent.LoadIdentity(r)
	if err != nil {
		return web.Fail(err)
	}
	filled, err := storecontent.Populate(r, store, list)
	if err != nil {
		return web.Fail(err)
	}
	var comparison *storecontent.Template
	f, err := r.Query[struct {
		Compare string `json:"compare"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	for _, item := range coverage.Items {
		if f.Compare != item.Kind || item.PageID == 0 {
			continue
		}
		current, err := storecontent.Pages.Select("body", "body_en").WhereEq("id", item.PageID).First[storecontent.Page](db.Writer(r))
		if err != nil {
			return web.Fail(err)
		}
		comparison = &storecontent.Template{Kind: item.Kind, Body: current.Body, BodyEN: current.BodyEN}
	}
	return inertia.Render("Admin/Content/Pages", inertia.Props{
		"comparison": comparison,
		"coverage":   coverage, "templates": filled, "offline": offline,
		"pages": page.WithQueryString(), "notice": r.Session().Get("page_notice"),
	})
}
func Create(r *web.Request) *web.Response {
	return renderEditor(r, 0, nil, nil)
}
func Edit(r *web.Request) *web.Response {
	id, ok := pageID(r)
	if !ok {
		return web.Abort(404)
	}
	return renderEditor(r, id, nil, nil)
}
func Store(r *web.Request) *web.Response { return saveLegacy(r, 0) }
func Update(r *web.Request) *web.Response {
	id, ok := pageID(r)
	if !ok {
		return web.Abort(404)
	}
	return saveLegacy(r, id)
}

func saveLegacy(r *web.Request, id int64) *web.Response {
	input, err := r.Bind[editorInput]()
	if err != nil {
		return web.Fail(err)
	}
	id, err = save(r, id, input.Page, input.ReviewToken)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Page saved."))
	return web.RedirectRoute("content.pages.edit", "page", id)
}

func save(r *web.Request, id int64, input storecontent.Page, reviewToken string) (int64, error) {
	if input.Slug == "" {
		input.Slug = str.Slug(input.Name)
	}
	if err := validate(r, input); err != nil {
		return 0, err
	}
	images, err := input.PrepareBodies(r)
	if err != nil {
		return 0, err
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		role, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.PagesWrite)
		if err != nil {
			return err
		}
		if err := storecontent.LockPages(ctx); err != nil {
			return err
		}
		var reviewed storecontent.PageData
		if id != 0 {
			current, err := storecontent.Pages.Find[storecontent.Page](ctx, id)
			if err != nil {
				return err
			}
			if input.Revision == nil || *input.Revision != *current.Revision {
				return stalePage(ctx)
			}
			topics, err := current.Topics(ctx)
			if err != nil {
				return err
			}
			linked := len(topics) > 0
			input.Localized = current.Localized
			if current.IsTerms(topics) && input.HasImages() {
				return storecontent.InvalidTermsImages(ctx, "published")
			}
			if linked && current.Published && !input.Published {
				return protectPage(ctx)
			}
			if reviewToken != "" {
				review, err := current.Review(ctx)
				if err != nil {
					return err
				}
				if review.Token != reviewToken {
					return stalePage(ctx)
				}
				reviewed = review.Data
			}
			if (linked || current.TemplateKind != "") && input.Published {
				if err = storecontent.CheckPublication(ctx, input, current); err != nil {
					return err
				}
			}
		}
		reserved, err := storecontent.Slugs.WhereEq("slug", input.Slug).Where("page_id", "<>", id).Exists(ctx)
		if err != nil {
			return err
		}
		if reserved {
			return catalog.Invalid("slug", lang.Get(r, "This address is already associated with another page."))
		}
		if input.Published {
			if err := checkPublicBody(ctx, input); err != nil {
				return err
			}
			if err := menuCapacity(ctx, id, "header_menu", input.HeaderMenu); err != nil {
				return err
			}
			if err := menuCapacity(ctx, id, "footer_menu", input.FooterMenu); err != nil {
				return err
			}
		}
		if err := storecontent.CheckPageImages(ctx, id, images, role.Has(adminaccess.MediaRead)); err != nil {
			return err
		}
		now := date.Now(ctx)
		values := db.Values{"slug": input.Slug, "name": input.Name, "body": input.Body, "rich": input.Rich,
			"seo_title": input.SEOTitle, "seo_description": input.SEODescription, "name_en": input.NameEN,
			"body_en": input.BodyEN, "rich_en": input.RichEN, "seo_title_en": input.SEOTitleEN, "seo_description_en": input.SEODescriptionEN,
			"published": input.Published, "header_menu": input.HeaderMenu, "footer_menu": input.FooterMenu, "sort_order": input.SortOrder, "updated_at": now}
		if id == 0 {
			values["created_at"] = now
			id, err = storecontent.Pages.InsertGetID(ctx, values)
		} else {
			if reviewed != nil {
				values["review_data"] = db.NewJSON(reviewed)
			}
			values["revision"] = *input.Revision + 1
			_, err = storecontent.Pages.WhereEq("id", id).Update(ctx, values)
		}
		if err != nil {
			return err
		}
		if _, err = storecontent.Slugs.InsertOrIgnore(ctx, db.Values{"slug": input.Slug, "page_id": id}); err != nil {
			return err
		}
		return storecontent.ReplacePageImages(ctx, id, images)
	})
	if db.IsUniqueViolation(err) {
		return 0, catalog.Invalid("slug", lang.Get(r, "This address is already in use."))
	}
	return id, err
}

func checkPublicBody(ctx context.Context, input storecontent.Page) error {
	primary, err := storecontent.IdentityTable.WhereEq("id", 1).SharedLock().Value[string](ctx, "primary_locale")
	if err != nil {
		return err
	}
	if strings.TrimSpace(input.Body) != "" || (primary == "en" && strings.TrimSpace(input.BodyEN) != "") || input.CompleteFor(primary) {
		return nil
	}
	field := "body"
	if primary == "en" {
		field = "body_en"
	}
	return catalog.Invalid(field, lang.Get(ctx, "Enter the page content before publishing."))
}

func validate(ctx context.Context, input storecontent.Page) error {
	var invalid validation.Errors
	for field, value := range map[string]string{"name": input.Name, "name_en": input.NameEN, "seo_title": input.SEOTitle, "seo_title_en": input.SEOTitleEN} {
		catalog.CheckText(ctx, &invalid, field, value, 120, field == "name", false)
	}
	for field, value := range map[string]string{"seo_description": input.SEODescription, "seo_description_en": input.SEODescriptionEN} {
		catalog.CheckText(ctx, &invalid, field, value, 320, false, false)
	}
	catalog.CheckText(ctx, &invalid, "body", input.Body, pageBodyLimit, false, true)
	catalog.CheckText(ctx, &invalid, "body_en", input.BodyEN, pageBodyLimit, false, true)
	if !catalog.ValidSlug(input.Slug) {
		invalid.Add("slug", lang.Get(ctx, "Use tiny letters, numbers and hyphens."))
	}
	if input.SortOrder < -catalog.MaxQuantity || input.SortOrder > catalog.MaxQuantity {
		invalid.Add("sort_order", fmt.Sprintf(lang.Get(ctx, "Enter a position from -%d to %d."), catalog.MaxQuantity, catalog.MaxQuantity))
	}
	if len(invalid) > 0 {
		return &web.InputError{Fields: invalid}
	}
	return nil
}

func menuCapacity(ctx context.Context, id int64, column string, enabled bool) error {
	if !enabled {
		return nil
	}
	count, err := storecontent.Pages.Where("id", "<>", id).WhereEq("published", true).WhereEq(column, true).Count(ctx)
	if err == nil && count >= 20 {
		return catalog.Invalid(column, lang.Get(ctx, "The menu can contain up to 20 published pages."))
	}
	return err
}

func Destroy(r *web.Request) *web.Response {
	id, ok := pageID(r)
	if !ok {
		return web.Abort(404)
	}
	input, err := r.Bind[deleteInput]()
	if err != nil {
		return web.Fail(err)
	}
	if err := removePage(r, id, input); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Deleted page."))
	return web.RedirectRoute("content.pages")
}

type deleteInput struct {
	Revision *int64 `json:"revision"`
	Confirm  bool   `json:"confirm"`
}

func removePage(r *web.Request, id int64, input deleteInput) error {
	if !input.Confirm || input.Revision == nil {
		return catalog.Invalid("confirm", lang.Get(r, "Confirm the deletion of the page."))
	}
	return operationlog.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.PagesWrite); err != nil {
			return err
		}
		if err := storecontent.LockPages(ctx); err != nil {
			return err
		}
		linked, err := storecontent.Roles.WhereEq("page_id", id).Exists(ctx)
		if err != nil {
			return err
		}
		if linked {
			return catalog.Invalid("confirm", lang.Get(ctx, "Assign another published page before removing this information."))
		}
		count, err := storecontent.Pages.WhereEq("id", id).WhereEq("revision", *input.Revision).Delete(ctx)
		if err == nil && count == 0 {
			return stalePage(ctx)
		}
		return err
	})
}

func pageID(r *web.Request) (int64, bool) {
	id, err := r.PathInt("page")
	return id, err == nil && id > 0
}

func stalePage(ctx context.Context) error {
	return catalog.Invalid("revision", lang.Get(ctx, stalePageMessage))
}
