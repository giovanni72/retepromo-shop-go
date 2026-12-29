package informationpages

import (
	"errors"
	"net/http"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/support/adminaccess"
	"app/support/shoplocale"
	"app/support/storecontent"
)

type editorInput struct {
	storecontent.Page
	ReviewToken    string `json:"review_token"`
	ActiveLanguage string `json:"active_language"`
	PickerAction   string `json:"picker_action"`
	PickerLocale   string `json:"picker_locale"`
	ImageSearch    string `json:"image_search"`
	ImageID        int64  `json:"image_id"`
	ImageAlt       string `json:"image_alt"`
}

func StoreFromEditor(r *web.Request) *web.Response { return submit(r, 0) }

func UpdateFromEditor(r *web.Request) *web.Response {
	id, ok := pageID(r)
	if !ok {
		return web.Abort(404)
	}
	return submit(r, id)
}

func DestroyFromEditor(r *web.Request) *web.Response {
	id, ok := pageID(r)
	if !ok {
		return web.Abort(404)
	}
	input, err := r.Bind[deleteInput]()
	if err != nil {
		return web.Fail(err)
	}
	err = removePage(r, id, input)
	if invalid, ok := errors.AsType[*web.InputError](err); ok {
		return renderEditor(r, id, nil, invalid.Fields)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(path).WithStatus(http.StatusSeeOther).With("page_notice", lang.Get(r, "Deleted page."))
}

func submit(r *web.Request, id int64) *web.Response {
	var input editorInput
	err := r.BindInto(&input)
	if err == nil && input.PickerAction != "" {
		return renderEditor(r, id, &input, nil)
	}
	var savedID int64
	if err == nil {
		savedID, err = save(r, id, input.Page, input.ReviewToken)
	}
	if invalid, ok := errors.AsType[*web.InputError](err); ok {
		return renderEditor(r, id, &input, invalid.Fields)
	}
	if err != nil {
		return web.Fail(err)
	}
	target := editorPath(savedID)
	if input.ActiveLanguage == "en" {
		target += "?language=en"
	}
	return web.Redirect(target).WithStatus(http.StatusSeeOther).With("page_notice", lang.Get(r, "Page saved."))
}

func renderEditor(r *web.Request, id int64, draft *editorInput, issues validation.Errors) *web.Response {
	ctx := db.Writer(r)
	languages, err := shoplocale.Load(ctx)
	if err != nil {
		return web.Fail(err)
	}
	var current storecontent.Page
	var topics []string
	if id != 0 {
		current, err = storecontent.Pages.Find[storecontent.Page](ctx, id)
		if err != nil {
			return web.Fail(err)
		}
		topics, err = current.Topics(ctx)
		if err != nil {
			return web.Fail(err)
		}
	}
	terms := current.IsTerms(topics)
	role := adminaccess.Current(r)
	query, err := r.Query[struct {
		Language string `json:"language"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	props := inertia.Props{"entry": current, "action": editorPath(id), "csrfToken": r.Session().Token(),
		"canWrite": role.Has(adminaccess.PagesWrite), "termsPage": terms, "canReadMedia": !terms && role.Has(adminaccess.MediaRead),
		"notice": r.Session().Get("page_notice")}
	focus := languages.Primary
	if focus != "en" {
		focus = "it"
	}
	if query.Language == "it" || query.Language == "en" {
		focus = query.Language
	}
	form := current
	if draft != nil {
		if draft.ActiveLanguage == "it" || draft.ActiveLanguage == "en" {
			focus = draft.ActiveLanguage
		}
		stale := id != 0 && (draft.Revision == nil || *draft.Revision != *current.Revision)
		if stale && len(issues.Messages("revision")) == 0 {
			issues.Add("revision", lang.Get(r, stalePageMessage))
		}
		if draft.PickerAction != "" && terms {
			issues.Add("published", lang.Get(r, "Images are not allowed in the terms of sale. Remove them from all languages."))
		}
		if draft.PickerAction != "" && len(issues) == 0 {
			picker, err := draft.applyPicker(r)
			if invalid, ok := errors.AsType[*web.InputError](err); ok {
				issues = invalid.Fields
			} else if err != nil {
				return web.Fail(err)
			}
			props["picker"] = picker
			if draft.PickerLocale == "it" || draft.PickerLocale == "en" {
				focus = draft.PickerLocale
			}
		}
		form = draft.Page
	}
	for field := range issues.All() {
		if field == "body_en" || field == "name_en" || field == "seo_title_en" || field == "seo_description_en" {
			focus = "en"
			break
		}
		if field == "body" || field == "name" || field == "seo_title" || field == "seo_description" {
			focus = "it"
		}
	}
	if id > 0 {
		linked := len(topics) != 0
		props["linked"] = linked
		if current.TemplateKind != "" || linked {
			review, err := current.Review(ctx)
			if err != nil {
				return web.Fail(err)
			}
			props["changes"], props["reviewToken"] = review.Changes, review.Token
			if !form.Rich {
				form.Body = review.Italian.Fill(form.Body)
			}
			if !form.RichEN {
				form.BodyEN = review.English.Fill(form.BodyEN)
			}
		}
	}
	if current.Published {
		props["publicPath"] = languages.Path(languages.Primary, "/pages/"+current.Slug)
	}
	props["form"], props["issues"], props["activeLanguage"] = form, issues, focus
	response := inertia.Render("Admin/Content/PageForm", props)
	if len(issues.Messages("revision")) > 0 {
		return response.WithStatus(http.StatusConflict)
	}
	if len(issues) > 0 {
		return response.WithStatus(http.StatusUnprocessableEntity)
	}
	return response
}

func editorPath(id int64) string {
	if id == 0 {
		return path + "/new"
	}
	return path + "/" + strconv.FormatInt(id, 10)
}
