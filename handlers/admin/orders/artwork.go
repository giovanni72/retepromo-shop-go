package orders

import (
	"context"
	"mime"

	"go.laravel.com/db"
	"go.laravel.com/web"
)

type artworkInfo struct {
	ID       int64                  `json:"id"`
	Label    string                 `json:"label"`
	Filename string                 `json:"filename"`
	Lines    db.JSON[[]artworkLine] `json:"lines"`
}

type artworkLine struct {
	Quantity int    `json:"quantity"`
	Variant  string `json:"variant"`
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Code     string `json:"code"`
}

func orderArtworks(ctx context.Context, orderID int64) ([]artworkInfo, error) {
	// A configuration can also be introduced by a later commercial revision.
	return db.Select[artworkInfo](ctx, `
        SELECT a.id, a.label, a.filename, COALESCE((
            SELECT jsonb_agg(jsonb_build_object('id', l.id, 'name', l.details->>'name', 'code', l.details->>'code',
                'quantity', l.details->'quantity', 'variant', (SELECT string_agg((v->>'axis') || ' ' || (v->>'name'), ' · ' ORDER BY n)
                FROM jsonb_array_elements(l.details->'variant_values') WITH ORDINALITY AS vals(v,n))) ORDER BY l.position)
            FROM shop_order_lines l
            WHERE l.order_id = a.order_id AND l.details->>'configuration_id' = a.configuration_id
              AND l.revision = (SELECT min(first_line.revision) FROM shop_order_lines first_line
                  WHERE first_line.order_id = a.order_id AND first_line.details->>'configuration_id' = a.configuration_id)
        ), '[]'::jsonb) AS lines
        FROM print_artworks a WHERE a.order_id = ? ORDER BY a.id`, orderID)
}

func DownloadArtwork(r *web.Request) *web.Response {
	order, err := r.PathInt("order")
	if err != nil {
		return web.Fail(err)
	}
	id, err := r.PathInt("file")
	if err != nil {
		return web.Fail(err)
	}
	f, err := db.Table("print_artworks").WhereEq("order_id", order).WhereEq("id", id).Select("filename", "content").First[struct {
		Filename string
		Content  []byte
	}](r)
	if err != nil {
		return web.Fail(err)
	}
	res := web.Text("")
	res.Body = f.Content
	return res.WithHeader("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.Filename})).WithHeader("Content-Type", "application/octet-stream").WithHeader("X-Content-Type-Options", "nosniff").WithHeader("Cache-Control", "private, no-store")
}
