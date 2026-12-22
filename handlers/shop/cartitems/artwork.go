package cartitems

import (
	texts "app/resources/translations"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"

	"go.laravel.com/db"

	"go.laravel.com/web"

	"app/support/catalog"
	"app/support/checkout"
)

type artworkUploads struct {
	positions []int64
	files     []*web.Upload
}

func configurationWithArtwork(r *web.Request) (configurationInput, artworkUploads, error) {
	var input configurationInput
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		input, err := r.Bind[configurationInput]()
		return input, artworkUploads{}, err
	}
	if r.PathValue("digest") != "" {
		form, err := r.Bind[struct {
			Configuration string `json:"configuration"`
			Artwork       []struct {
				ID   int64       `json:"id"`
				File *web.Upload `json:"file"`
			} `json:"artwork"`
		}]()
		if err != nil {
			return input, artworkUploads{}, err
		}
		if json.Unmarshal([]byte(form.Configuration), &input) != nil {
			return input, artworkUploads{}, catalog.Invalid("configuration", texts.Get(r, "Configuration not valid."))
		}
		var uploads artworkUploads
		for _, row := range form.Artwork {
			if row.File != nil {
				uploads.positions = append(uploads.positions, row.ID)
				uploads.files = append(uploads.files, row.File)
			}
		}
		return input, uploads, nil
	}
	form, err := r.Bind[struct {
		Configuration string        `json:"configuration"`
		IDs           string        `json:"positions"`
		Files         []*web.Upload `json:"files"`
	}]()
	if err != nil {
		return input, artworkUploads{}, err
	}
	var ids []int64
	if json.Unmarshal([]byte(form.Configuration), &input) != nil || json.Unmarshal([]byte(form.IDs), &ids) != nil || len(ids) != len(form.Files) {
		return input, artworkUploads{}, catalog.Invalid("artwork", texts.Get(r, "Configuration of invalid attachments."))
	}
	return input, artworkUploads{positions: ids, files: form.Files}, nil
}

func checkArtworkRetry(ctx context.Context, cartID int64, group string, files map[int64]checkout.ArtworkFile) error {
	rows, err := db.Table("print_artworks").WhereEq("cart_id", cartID).WhereEq("configuration_id", group).Select("combination_id", "filename").SelectRaw("encode(sha256(content), 'hex') AS digest").Get[struct {
		CombinationID    int64
		Filename, Digest string
	}](ctx)
	if err != nil {
		return err
	}
	changed := catalog.Invalid("artwork", texts.Get(ctx, "The files of this configuration have changed. Open the cart."))
	if len(rows) != len(files) {
		return changed
	}
	for _, row := range rows {
		f, ok := files[row.CombinationID]
		d := sha256.Sum256(f.Data)
		if !ok || row.Filename != f.Name || hex.EncodeToString(d[:]) != row.Digest {
			return changed
		}
	}
	return nil
}
