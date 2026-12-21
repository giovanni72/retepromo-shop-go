package orderdraftimages

import (
	"go.laravel.com/db"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"app/support/media"
)

// Order editors may view catalog thumbnails without access to the media library.
func Show(r *web.Request) *web.Response {
	id, err := r.PathInt("file")
	if err != nil {
		return web.Fail(err)
	}
	assigned := db.Table("catalog_products").Select("media_id").WhereEq("media_id", id).
		UnionAll(db.Table("catalog_variants").Select("media_id").WhereEq("media_id", id))
	file, err := media.Images.WhereNull("trashed_at").WhereEq("purging", false).
		WhereIn("id", assigned).Find[media.File](r, id)
	if err != nil {
		return web.Fail(err)
	}
	return web.DiskFile(storage.Use(media.Disk), file.Thumbnail()).
		WithHeader("Content-Type", "image/png").WithHeader("X-Content-Type-Options", "nosniff")
}
