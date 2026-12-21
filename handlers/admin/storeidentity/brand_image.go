package storeidentity

import (
	"errors"
	"io/fs"

	"go.laravel.com/storage"
	"go.laravel.com/web"

	"app/support/media"
	"app/support/storecontent"
)

type BrandImage struct{}

// The login page must also work when the storefront is under maintenance.
func (BrandImage) Show(r *web.Request) *web.Response {
	identity, err := storecontent.LoadIdentity(r)
	if err != nil {
		return web.Fail(err)
	}
	var id *int64
	var profile string
	switch r.PathValue("asset") {
	case "logo":
		id, profile = identity.LogoMediaID, "card"
	case "favicon":
		id, profile = identity.FaviconMediaID, "thumbnail"
	}
	if id == nil {
		return web.Abort(404)
	}
	file, err := media.Images.WhereNull("trashed_at").WhereEq("purging", false).Find[media.File](r, *id)
	if err != nil {
		return web.Fail(err)
	}
	path, kind, _, err := file.Representation(r, profile)
	if errors.Is(err, fs.ErrNotExist) {
		return web.Abort(404)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.DiskFile(storage.Use(media.Disk), path).WithHeader("Content-Type", kind).WithHeader("X-Content-Type-Options", "nosniff")
}
