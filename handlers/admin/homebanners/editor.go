package homebanners

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/pagination"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/media"
	"app/support/storecontent"
)

type editorInput struct {
	BannerInput
	Action      string `json:"editor_action"`
	ImageSearch string `json:"image_search"`
	ImageFolder int64  `json:"image_folder"`
}

func Create(r *web.Request) *web.Response { return render(r, 0, nil, nil, false) }

func Edit(r *web.Request) *web.Response {
	id, ok := bannerID(r)
	if !ok {
		return web.Abort(404)
	}
	return render(r, id, nil, nil, false)
}

func StoreFromEditor(r *web.Request) *web.Response { return submit(r, 0) }

func UpdateFromEditor(r *web.Request) *web.Response {
	id, ok := bannerID(r)
	if !ok {
		return web.Abort(404)
	}
	return submit(r, id)
}

func DestroyFromEditor(r *web.Request) *web.Response {
	id, ok := bannerID(r)
	if !ok {
		return web.Abort(404)
	}
	input, err := r.Bind[deleteInput]()
	if err != nil {
		return web.Fail(err)
	}
	err = removeBanner(r, id, input)
	if invalid, ok := errors.AsType[*web.InputError](err); ok {
		return render(r, id, nil, invalid.Fields, false)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(path).WithStatus(http.StatusSeeOther).With("banner_notice", lang.Get(r, "Banner cleared."))
}

func submit(r *web.Request, id int64) *web.Response {
	var input editorInput
	err := r.BindInto(&input)
	input.HrefEN.Present = true
	if input.Promotion == nil {
		input.Promotion = new(false)
	}
	if err != nil {
		return editorFailure(r, id, input, err)
	}
	if input.Action != "" {
		return render(r, id, &input, nil, input.Action != "image-close")
	}
	saved, err := save(r, id, input.BannerInput)
	if err != nil {
		return editorFailure(r, id, input, err)
	}
	return web.Redirect(editorPath(saved)).WithStatus(http.StatusSeeOther).With("banner_notice", lang.Get(r, "Banner saved."))
}

func editorFailure(r *web.Request, id int64, input editorInput, err error) *web.Response {
	if invalid, ok := errors.AsType[*web.InputError](err); ok {
		return render(r, id, &input, invalid.Fields, false)
	}
	return web.Fail(err)
}

func render(r *web.Request, id int64, draft *editorInput, issues validation.Errors, showPicker bool) *web.Response {
	ctx := db.Writer(r)
	var current storecontent.Banner
	if id != 0 {
		var err error
		current, err = storecontent.Banners.Find[storecontent.Banner](ctx, id)
		if err != nil {
			return web.Fail(err)
		}
	}
	form := current
	props := inertia.Props{"banner": current, "action": editorPath(id), "csrfToken": r.Session().Token(),
		"canWrite": adminaccess.Current(r).Has(adminaccess.PagesWrite), "notice": r.Session().Get("banner_notice")}
	if draft != nil {
		form = draft.Banner
		form.HrefEN = optionalLink(draft.HrefEN.Value)
		if id != 0 && !sameRevision(form.Revision, current.Revision) && len(issues.Messages("revision")) == 0 {
			issues.Add("revision", lang.Get(r, "The banner changed. Reopen the form before continuing."))
		}
		if showPicker && len(issues.Messages("revision")) == 0 {
			if err := draft.pickImage(r, props); err != nil {
				if invalid, ok := errors.AsType[*web.InputError](err); ok {
					issues = append(issues, invalid.Fields...)
				} else {
					return web.Fail(err)
				}
			}
			form.MediaID = draft.MediaID
		}
	}
	canReadMedia := adminaccess.Current(r).Has(adminaccess.MediaRead)
	props["canReadMedia"] = canReadMedia
	if form.MediaID != 0 && canReadMedia {
		image, err := media.Images.Select("id", "name", "width", "height").WhereNull("trashed_at").
			WhereEq("purging", false).Find[struct {
			media.ImageChoice
			Width  int `json:"width"`
			Height int `json:"height"`
		}](ctx, form.MediaID)
		if err == nil {
			props["selectedImage"] = image
		} else if !errors.Is(err, sql.ErrNoRows) {
			return web.Fail(err)
		}
	}
	props["form"], props["issues"] = form, issues
	page := inertia.Render("Admin/Content/BannerEditor", props)
	if len(issues.Messages("revision")) > 0 {
		return page.WithStatus(http.StatusConflict)
	}
	if len(issues) > 0 {
		return page.WithStatus(http.StatusUnprocessableEntity)
	}
	return page
}

func (input *editorInput) pickImage(r *web.Request, props inertia.Props) error {
	if err := adminaccess.Require(r, adminaccess.MediaRead); err != nil {
		return err
	}
	ctx := db.Writer(r)
	folders, err := media.Folders.Select("id", "parent_id", "name").OrderBy("name").OrderBy("id").Get[media.Folder](ctx)
	if err != nil {
		return err
	}
	props["pickerOpen"], props["folders"] = true, folders
	props["imageSearch"], props["imageFolder"] = input.ImageSearch, input.ImageFolder
	query, err := media.SearchImages(r, input.ImageSearch)
	if err != nil {
		return catalog.Invalid("image_search", lang.Get(r, "Enter a valid file name."))
	}
	if input.ImageFolder < 0 {
		return catalog.Invalid("image_folder", lang.Get(r, "Choose a valid folder."))
	}
	if input.ImageFolder > 0 {
		query = query.WhereEq("folder_id", input.ImageFolder)
	}
	action, value, _ := strings.Cut(input.Action, ":")
	page := pagination.Page{Number: 1, Size: 12}
	switch action {
	case "image-search":
	case "image-page":
		page.Number, err = strconv.Atoi(value)
		if err != nil || page.Number < 1 || page.Number > 1000000 {
			return catalog.Invalid("image_search", lang.Get(r, "Choose a valid page."))
		}
	case "image-choose":
		id, err := strconv.ParseInt(value, 10, 64)
		if err != nil || id < 1 {
			return catalog.Invalid("media_id", lang.Get(r, "Choose an image from the library again."))
		}
		valid, err := query.WhereEq("id", id).Exists(ctx)
		if err != nil {
			return err
		}
		if !valid {
			return catalog.Invalid("media_id", lang.Get(r, "The image is no longer available. Choose another from the library."))
		}
		input.MediaID = id
		props["pickerOpen"] = false
		return nil
	default:
		return catalog.Invalid("image_search", lang.Get(r, "Choose a valid action."))
	}
	results, err := query.Select("id", "name").OrderByDesc("id").Paginate[media.ImageChoice](ctx, page)
	if err != nil {
		return err
	}
	props["imageCandidates"] = results
	return nil
}

func editorPath(id int64) string {
	if id == 0 {
		return path + "/new"
	}
	return path + "/" + strconv.FormatInt(id, 10)
}
