package popups

import (
	"context"
	"slices"
	"strings"
	"time"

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
	"app/support/regional"
	"app/support/storecontent"
)

const path = "/admin/content/popups"

func Index(r *web.Request) *web.Response {
	settings, err := regional.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	rows, err := storecontent.Popups.OrderByDesc("priority").OrderByDesc("id").Paginate[storecontent.Popup](r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}
	role := adminaccess.Current(r)
	return inertia.Render("Admin/Content/Popups", inertia.Props{
		"popups": rows.WithQueryString(), "timezone": settings.TimeZone,
		"canWrite": role.Has(adminaccess.PagesWrite), "canReadMedia": role.Has(adminaccess.MediaRead),
	})
}

func Store(r *web.Request) *web.Response { return save(r, 0) }

func Update(r *web.Request) *web.Response {
	id, err := r.PathInt("popup")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	return save(r, id)
}

func validate(ctx context.Context, p *storecontent.Popup) error {
	var errors validation.Errors
	p.Title = strings.TrimSpace(p.Title)
	p.Body = strings.TrimSpace(p.Body)
	p.TitleEN = strings.TrimSpace(p.TitleEN)
	p.BodyEN = strings.TrimSpace(p.BodyEN)
	catalog.CheckText(ctx, &errors, "title", p.Title, 160, false, false)
	catalog.CheckText(ctx, &errors, "title_en", p.TitleEN, 160, false, false)
	catalog.CheckText(ctx, &errors, "body", p.Body, 5000, false, true)
	catalog.CheckText(ctx, &errors, "body_en", p.BodyEN, 5000, false, true)
	if p.Body == "" && p.MediaID == nil {
		errors.Add("body", lang.Get(ctx, "Enter a message or an image."))
	}
	if !slices.Contains([]string{"modal", "slide", "banner", "fixed"}, p.Kind) {
		errors.Add("kind", lang.Get(ctx, "Choose a format."))
	}
	if !slices.Contains([]string{"ocean", "light", "amber", "green", "red"}, p.Tone) {
		errors.Add("tone", lang.Get(ctx, "Choose a color."))
	}
	if p.Delay < 0 || p.Delay > 600 {
		errors.Add("delay", lang.Get(ctx, "Enter 0 to 600 seconds."))
	}
	if p.Kind == "fixed" {
		p.Delay = 0
	}
	if p.Priority < 0 || p.Priority > 9999 {
		errors.Add("priority", lang.Get(ctx, "Enter a priority from 0 to 9999."))
	}
	if len(p.Href) > 2048 || !storecontent.ValidBannerLink(p.Href) {
		errors.Add("href", lang.Get(ctx, "Enter a store path or an HTTP(S) address."))
	}
	for key, v := range map[string]string{"starts": p.Starts, "ends": p.Ends} {
		if _, err := time.Parse("2006-01-02T15:04", v); v != "" && (err != nil || strings.HasPrefix(v, "0000-")) {
			errors.Add(key, lang.Get(ctx, "Invalid date or time."))
		}
	}
	if p.Ends != "" && p.Ends <= p.Starts {
		errors.Add("ends", lang.Get(ctx, "The end must be after the start."))
	}
	targets := []string{}
	for _, line := range strings.Split(p.Targets, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.ContainsRune(line, 0) || !strings.HasPrefix(line, "/") || strings.ContainsAny(strings.TrimSuffix(line, "/*"), "*?# \t\r\\") || strings.HasPrefix(line, "//") || len(line) > 512 || len(targets) >= 50 {
			errors.Add("targets", lang.Get(ctx, "Enter up to 50 paths, one per line. Example /products/*"))
			break
		}
		targets = append(targets, storecontent.PopupPath(line))
	}
	p.Targets = strings.Join(targets, "\n")
	if len(errors) > 0 {
		return &web.InputError{Fields: errors}
	}
	return nil
}

func save(r *web.Request, id int64) *web.Response {
	p, err := r.Bind[storecontent.Popup]()
	if err != nil {
		return web.Fail(err)
	}
	if err = validate(r, &p); err != nil {
		return web.Fail(err)
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		role, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.PagesWrite)
		if err != nil {
			return err
		}
		var old storecontent.Popup
		if id != 0 {
			old, err = storecontent.Popups.LockForUpdate().Find[storecontent.Popup](ctx, id)
			if err != nil {
				return err
			}
			if p.Revision == nil || *old.Revision != *p.Revision {
				return stale(r)
			}
		}
		if p.MediaID != nil && (old.MediaID == nil || *p.MediaID != *old.MediaID) && !role.Has(adminaccess.MediaRead) {
			return auth.Allow(false)
		}
		if err := media.CheckReferences(ctx, map[string]media.Reference{"media_id": {MediaID: p.MediaID}}); err != nil {
			return err
		}
		values := db.Values{
			"title": p.Title, "title_en": p.TitleEN, "body": p.Body, "body_en": p.BodyEN,
			"href": p.Href, "kind": p.Kind, "tone": p.Tone, "media_id": p.MediaID,
			"starts": p.Starts, "ends": p.Ends, "active": p.Active,
			"delay": p.Delay, "priority": p.Priority, "targets": p.Targets,
		}
		if id == 0 {
			_, err = storecontent.Popups.InsertGetID(ctx, values)
			return err
		}
		values["revision"] = *old.Revision + 1
		_, err = storecontent.Popups.WhereEq("id", id).Update(ctx, values)
		return err
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Message saved."))
	return web.Redirect(path)
}

func stale(ctx context.Context) error {
	return catalog.Invalid("revision", lang.Get(ctx, "The message changed. Reload the page."))
}

func Destroy(r *web.Request) *web.Response {
	id, err := r.PathInt("popup")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	input, err := r.Bind[struct {
		Revision *int64 `json:"revision"`
		Confirm  bool   `json:"confirm"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if input.Revision == nil || !input.Confirm {
		return web.Fail(catalog.Invalid("confirm", lang.Get(r, "Confirm deletion.")))
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.PagesWrite); err != nil {
			return err
		}
		n, err := storecontent.Popups.WhereEq("id", id).WhereEq("revision", *input.Revision).Delete(ctx)
		if err == nil && n == 0 {
			return stale(r)
		}
		return err
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Message deleted."))
	return web.Redirect(path)
}
