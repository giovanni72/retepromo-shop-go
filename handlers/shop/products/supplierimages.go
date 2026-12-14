package products

import (
	"io"
	"strconv"

	"app/internal/sharedcatalog"
	"go.laravel.com/db"
	"go.laravel.com/web"
)

func SupplierImage(r *web.Request) *web.Response {
	c := sharedcatalog.Reader(r)
	id, err := strconv.ParseInt(r.PathValue("product"), 10, 64)
	digest := r.PathValue("digest")
	if c == nil || err != nil || id <= 0 || len(digest) != 64 {
		return web.Abort(404)
	}
	ref, err := db.Table("shop_offers").WhereEq("product_id", id).WhereEq("enabled", true).WhereEq("retired", false).WhereIn("product_id", published.Select("id")).First[struct {
		Hidden     db.JSON[[]string] `db:"hidden_images"`
		Revision   int64
		OriginalID int64 `db:"original_id"`
	}](r)
	if err != nil {
		return web.Abort(404)
	}
	if len(ref.Hidden.V) > 0 {
		batch, err := c.Batch(r, ref.Revision, []int64{ref.OriginalID})
		if err != nil {
			return web.Abort(404)
		}
		item := batch[ref.OriginalID]
		item.HidePictures(ref.Hidden.V)
		if !item.ShowsPicture(digest) {
			return web.Abort(404)
		}
	}
	data, mime, err := c.Image(r, ref.Revision, ref.OriginalID, digest)
	if err != nil {
		return web.Abort(404)
	}
	return web.Stream(func(w io.Writer) error { _, err := w.Write(data); return err }).WithHeader("Content-Type", mime).WithHeader("X-Content-Type-Options", "nosniff").WithHeader("Cache-Control", "public, max-age=300")
}
