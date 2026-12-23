package homebanners

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/media"
	"app/support/operationlog"
	"app/support/storecontent"
)

const path = "/admin/content/banners"

type BannerInput struct {
	storecontent.Banner
	HrefEN validation.Sometimes[*string] `json:"href_en"`
}

type deleteInput struct {
	Revision *int64 `json:"revision"`
	Confirm  bool   `json:"confirm"`
}

func Index(r *web.Request) *web.Response {
	page, err := storecontent.Banners.OrderBy("sort_order").OrderBy("id").Paginate[storecontent.Banner](r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}
	role := adminaccess.Current(r)
	return inertia.Render("Admin/Content/Banners", inertia.Props{
		"banners": page.WithQueryString(), "canWrite": role.Has(adminaccess.PagesWrite),
		"canReadMedia": role.Has(adminaccess.MediaRead), "notice": r.Session().Get("banner_notice"),
	})
}

func Store(r *web.Request) *web.Response { return saveLegacy(r, 0) }

func Update(r *web.Request) *web.Response {
	id, ok := bannerID(r)
	if !ok {
		return web.Abort(404)
	}
	return saveLegacy(r, id)
}

func Destroy(r *web.Request) *web.Response {
	id, ok := bannerID(r)
	if !ok {
		return web.Abort(404)
	}
	input, err := r.Bind[deleteInput]()
	if err != nil {
		return web.Fail(err)
	}
	if err := removeBanner(r, id, input); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Banner cleared."))
	return web.RedirectRoute("content.banners")
}

func saveLegacy(r *web.Request, id int64) *web.Response {
	input, err := r.Bind[BannerInput]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := save(r, id, input); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Banner saved."))
	return web.RedirectRoute("content.banners")
}

func save(r *web.Request, id int64, input BannerInput) (int64, error) {
	var invalid validation.Errors
	catalog.CheckText(r, &invalid, "label", input.Label, 120, true, false)
	catalog.CheckText(r, &invalid, "alt", input.Alt, 250, true, false)
	catalog.CheckText(r, &invalid, "alt_en", input.AltEN, 250, false, false)
	hrefEN := optionalLink(input.HrefEN.Value)
	for _, link := range []struct{ field, value string }{{"href", input.Href}, {"href_en", hrefEN}} {
		if len(link.value) > 2048 || !storecontent.ValidBannerLink(link.value) {
			invalid.Add(link.field, lang.Get(r, "Enter a store path or an HTTP(S) address."))
		}
	}
	if input.SortOrder < 0 || input.SortOrder > 9999 {
		invalid.Add("sort_order", lang.Get(r, "Enter a position from 0 to 9999."))
	}
	if input.MediaID < 1 {
		invalid.Add("media_id", lang.Get(r, "Choose an image from the library."))
	}
	if len(invalid) > 0 {
		return 0, &web.InputError{Fields: invalid}
	}
	return operationlog.TransactionValue(r, func(ctx context.Context) (int64, error) {
		role, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.PagesWrite)
		if err != nil {
			return 0, err
		}
		if _, err := db.Exec(ctx, "LOCK TABLE store_home_banners IN SHARE ROW EXCLUSIVE MODE"); err != nil {
			return 0, err
		}
		var current storecontent.Banner
		if id != 0 {
			current, err = storecontent.Banners.Find[storecontent.Banner](ctx, id)
			if err != nil {
				return 0, err
			}
			if !sameRevision(input.Revision, current.Revision) {
				return 0, staleBanner(r)
			}
		}
		if current.MediaID != input.MediaID {
			if err := auth.Allow(role.Has(adminaccess.MediaRead)); err != nil {
				return 0, err
			}
		}

		promotion := current.Promotion != nil && *current.Promotion
		if input.Promotion != nil {
			promotion = *input.Promotion
		}
		if promotion && input.Href == "" {
			return 0, catalog.Invalid("href", lang.Get(r, "Add the link to the promotion."))
		}
		if input.Active {
			count, err := storecontent.Banners.WhereEq("active", true).Where("id", "<>", id).Count(ctx)
			if err != nil {
				return 0, err
			}
			if count >= 20 {
				return 0, catalog.Invalid("active", lang.Get(r, "You can activate up to 20 banners."))
			}
		}
		if err := media.CheckReferences(ctx, map[string]media.Reference{"media_id": {MediaID: &input.MediaID}}); err != nil {
			return 0, err
		}
		values := db.Values{"label": input.Label, "alt": input.Alt, "alt_en": input.AltEN, "href": input.Href, "media_id": input.MediaID,
			"active": input.Active, "promotion": promotion, "sort_order": input.SortOrder}
		if input.HrefEN.Present {
			values["href_en"] = hrefEN
		}
		if id == 0 {
			return storecontent.Banners.InsertGetID(ctx, values)
		}
		values["revision"] = *input.Revision + 1
		_, err = storecontent.Banners.WhereEq("id", id).Update(ctx, values)
		return id, err
	})
}

func removeBanner(r *web.Request, id int64, input deleteInput) error {
	if input.Revision == nil || !input.Confirm {
		return catalog.Invalid("confirm", lang.Get(r, "Confirm deletion of the banner."))
	}
	return operationlog.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.PagesWrite); err != nil {
			return err
		}
		count, err := storecontent.Banners.WhereEq("id", id).WhereEq("revision", *input.Revision).Delete(ctx)
		if err == nil && count == 0 {
			return staleBanner(r)
		}
		return err
	})
}

func bannerID(r *web.Request) (int64, bool) {
	id, err := r.PathInt("banner")
	return id, err == nil && id > 0
}

func optionalLink(link *string) string {
	if link == nil {
		return ""
	}
	return *link
}

func sameRevision(input, current *int64) bool {
	return input != nil && current != nil && *input == *current
}

func staleBanner(ctx context.Context) error {
	return catalog.Invalid("revision", lang.Get(ctx, "The banner changed. Reopen the form before continuing."))
}
