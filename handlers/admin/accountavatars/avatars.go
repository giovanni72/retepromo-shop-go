package accountavatars

import (
	"crypto/rand"
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/media"
)

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	version := r.URL.Query().Get("v")
	if user.AdminAvatarVersion == nil || *user.AdminAvatarVersion != version {
		return web.Abort(http.StatusNotFound)
	}
	png, err := adminaccess.Avatar(r, user, version)
	if db.IsNotFound(err) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	return &web.Response{
		Status: http.StatusOK,
		Header: http.Header{
			"Content-Type":           {"image/png"},
			"X-Content-Type-Options": {"nosniff"},
		},
		Body: png,
	}
}

func Store(r *web.Request) *web.Response {
	var form struct {
		Avatar *web.Upload `json:"avatar"`
	}
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	png, err := media.AvatarPNG(r, form.Avatar)
	if err != nil {
		return invalidImage(r, "avatar")
	}
	return save(r, png)
}

func StoreMedia(r *web.Request) *web.Response {
	var form struct {
		MediaID  int64 `json:"media_id"`
		Personal bool  `json:"personal"`
	}
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	if form.MediaID <= 0 {
		return invalidImage(r, "media_id")
	}
	images := media.Images
	if form.Personal {
		ctx := media.WithLibraryOwner(r, models.CurrentUser(r).ID)
		images = media.LibraryFiles(ctx).WhereGt("width", 0).WhereGt("height", 0)
	} else if err := adminaccess.Require(r, adminaccess.MediaRead); err != nil {
		return web.Fail(err)
	}
	file, err := images.WhereNull("trashed_at").WhereEq("purging", false).Find[media.File](r, form.MediaID)
	if db.IsNotFound(err) {
		return invalidImage(r, "media_id")
	}
	if err != nil {
		return web.Fail(err)
	}
	png, err := media.AvatarFromFile(r, file)
	if err != nil {
		return invalidImage(r, "media_id")
	}
	return save(r, png)
}

func invalidImage(r *web.Request, field string) *web.Response {
	return web.Invalid(field, adminaccess.Text(r,
		"Seleziona un’immagine disponibile in formato JPEG, PNG o WebP fino a 2 MB e 4096 pixel per lato.",
		"Choose an available JPEG, PNG or WebP image up to 2 MB and 4096 pixels per side."))
}

func save(r *web.Request, png []byte) *web.Response {
	version := rand.Text()
	if err := adminaccess.UpdateAvatar(r, models.CurrentUser(r), png, &version); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", adminaccess.Text(r, "Foto aggiornata.", "Photo updated."))
	return web.RedirectRoute("account")
}

func Destroy(r *web.Request) *web.Response {
	if err := adminaccess.UpdateAvatar(r, models.CurrentUser(r), nil, nil); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", adminaccess.Text(r, "Foto rimossa.", "Photo removed."))
	return web.RedirectRoute("account")
}
