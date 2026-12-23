package informationpages

import (
	"database/sql"
	"errors"
	"fmt"
	"html"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/pagination"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/media"
)

type imagePicker struct {
	Locale   string                                   `json:"locale"`
	Search   string                                   `json:"search"`
	Alt      string                                   `json:"alt"`
	Selected *media.ImageChoice                       `json:"selected,omitempty"`
	Images   *pagination.Paginator[media.ImageChoice] `json:"images,omitempty"`
}

func (input *editorInput) applyPicker(r *web.Request) (*imagePicker, error) {
	if err := adminaccess.Require(r, adminaccess.MediaRead); err != nil {
		return nil, err
	}
	action, value, _ := strings.Cut(input.PickerAction, ":")
	if action == "open" {
		input.PickerLocale = value
	}
	if input.PickerLocale != "it" && input.PickerLocale != "en" {
		return nil, catalog.Invalid("image_search", lang.Get(r, "Select the language of the image."))
	}
	if action == "close" {
		return nil, nil
	}
	body, rich, field := &input.Body, input.Rich, "body"
	if input.PickerLocale == "en" {
		body, rich, field = &input.BodyEN, input.RichEN, "body_en"
	}
	if !rich {
		return nil, catalog.Invalid(field, lang.Get(r, "Enable HTML content to insert an image."))
	}

	picker := &imagePicker{Locale: input.PickerLocale, Search: input.ImageSearch, Alt: input.ImageAlt}
	query, err := media.SearchImages(r, input.ImageSearch)
	if err != nil {
		return picker, catalog.Invalid("image_search", lang.Get(r, "Enter a valid file name."))
	}
	ctx := db.Writer(r)
	if action == "choose" || action == "insert" {
		id := input.ImageID
		if action == "choose" {
			id, _ = strconv.ParseInt(value, 10, 64)
		}
		image, err := query.WhereEq("id", id).Select("id", "name").First[media.ImageChoice](ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return picker, catalog.Invalid("image_search", lang.Get(r, "The image is no longer available. Search another image."))
		}
		if err != nil {
			return nil, err
		}
		picker.Selected = &image
		if action == "choose" {
			return picker, nil
		}
		var invalid validation.Errors
		catalog.CheckText(ctx, &invalid, "image_alt", input.ImageAlt, 300, false, false)
		markup := fmt.Sprintf(`<img data-media-id="%d" alt="%s">`, image.ID, html.EscapeString(input.ImageAlt))
		updated := strings.TrimSpace(*body + "\n" + markup)
		catalog.CheckText(ctx, &invalid, field, updated, pageBodyLimit, false, true)
		if len(invalid) != 0 {
			return picker, &web.InputError{Fields: invalid}
		}
		*body = updated
		return nil, nil
	}

	page := pagination.Page{Number: 1, Size: 12}
	switch action {
	case "open", "search":
	case "page":
		page.Number, err = strconv.Atoi(value)
		if err != nil || page.Number < 1 || page.Number > 1000000 {
			return picker, catalog.Invalid("image_search", lang.Get(r, "Choose a valid page."))
		}
	default:
		return picker, catalog.Invalid("image_search", lang.Get(r, "Choose a valid action."))
	}
	picker.Images, err = query.Select("id", "name").OrderByDesc("id").Paginate[media.ImageChoice](ctx, page)
	return picker, err
}
