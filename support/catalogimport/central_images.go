package catalogimport

import (
	"context"
	"net/http"
	"strings"

	"app/support/media"
	"go.laravel.com/db"
)

var grants = db.Table("catalog_image_grants")

func grantImages(ctx context.Context, id int64, item Product) error {
	seen := map[string]bool{}
	var rows []db.Values
	grant := func(url *string) {
		if url == nil {
			return
		}
		hash := media.SharedHash(*url)
		if hash != "" && !seen[hash] {
			seen[hash] = true
			rows = append(rows, db.Values{"product_id": id, "digest": hash})
		}
	}
	grant(item.ImageKey)
	if item.Gallery != nil {
		for _, url := range *item.Gallery {
			grant(&url)
		}
	}
	for _, v := range item.Variants {
		grant(v.ImageKey)
	}
	if len(rows) == 0 {
		return nil
	}
	_, err := grants.InsertOrIgnore(ctx, rows...)
	return err
}

// SharedImages runs inside a resolved shop and stays available after module removal.
func SharedImages(next http.Handler, archive media.SharedArchive, shopContext func(context.Context) context.Context) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, media.SharedPrefix) {
			next.ServeHTTP(w, r)
			return
		}
		archive.Serve(w, r, func(hash string) bool {
			ok, err := grants.WhereEq("digest", hash).Exists(shopContext(r.Context()))
			return err == nil && ok
		})
	})
}
