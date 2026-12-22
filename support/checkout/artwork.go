package checkout

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/web"

	texts "app/resources/translations"
	"app/support/cart"
	"app/support/catalog"
)

type ArtworkFile struct {
	Name string
	Data []byte
}

const artworkLimit = 10 << 20

func ReadArtwork(ctx context.Context, positions []int64, uploads []*web.Upload) (map[int64]ArtworkFile, error) {
	if len(positions) != len(uploads) {
		return nil, catalog.Invalid("artwork", texts.Get(ctx, "Invalid attachment configuration."))
	}
	if len(uploads) == 0 {
		return nil, nil
	}
	const limit = 25 << 20
	invalid := func(msg string) (map[int64]ArtworkFile, error) { return nil, catalog.Invalid("artwork", msg) }
	files := map[int64]ArtworkFile{}
	var total int64
	for i, h := range uploads {
		id := positions[i]
		if _, exists := files[id]; exists || id <= 0 || h == nil {
			return invalid(texts.Get(ctx, "Invalid file position."))
		}
		total += h.Size
		if total > limit || h.Size > artworkLimit || h.Size < 1 || utf8.RuneCountInString(h.Name) > 200 || strings.ContainsFunc(h.Name, unicode.IsControl) {
			return invalid(texts.Get(ctx, "Invalid file. Maximum 10 MB per file and 25 MB in total."))
		}
		f, err := h.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(f, artworkLimit+1))
		f.Close()
		if err != nil {
			return nil, err
		}
		mime := http.DetectContentType(data)
		ext := strings.ToLower(filepath.Ext(h.Name))
		if !(mime == "image/png" && ext == ".png" || mime == "image/jpeg" && (ext == ".jpg" || ext == ".jpeg") || bytes.HasPrefix(data, []byte("%PDF-")) && ext == ".pdf") {
			return invalid(texts.Get(ctx, "Choose a valid PDF, PNG or JPEG file."))
		}
		files[id] = ArtworkFile{h.Name, data}
	}
	return files, nil
}

func SaveArtwork(ctx context.Context, cartID, draftID int64, group string, prints []cart.PrintChoice, files map[int64]ArtworkFile) error {
	settings, err := SettingsTable.SharedLock().Find[Settings](ctx, 1)
	if err != nil {
		return err
	}
	for _, print := range prints {
		row, err := ArtworkPositionFor(ctx, print.CombinationID)
		if err != nil {
			return err
		}
		file, ok := files[print.CombinationID]
		if row.AllowsUpload && !ok && settings.ArtworkRequired {
			return catalog.Invalid("artwork", fmt.Sprintf(texts.Get(ctx, "Attach the file for %s."), row.Label))
		}
		if !ok {
			continue
		}
		if !row.AllowsUpload {
			return catalog.Invalid("artwork", texts.Get(ctx, "This position does not accept files."))
		}
		table, owner, id := "print_artworks", "cart_id", cartID
		if draftID != 0 {
			table, owner, id = "draft_artworks", "draft_id", draftID
		}
		if err := db.Table(table).Insert(ctx, db.Values{owner: id, "configuration_id": group, "combination_id": print.CombinationID, "label": row.Label + " " + print.Format, "filename": file.Name, "content": file.Data}); err != nil {
			return err
		}
		delete(files, print.CombinationID)
	}
	if len(files) > 0 {
		return catalog.Invalid("artwork", texts.Get(ctx, "Only attach files to the selected print options."))
	}
	return nil
}

type artworkPosition struct {
	AllowsUpload bool
	Label        string
}

func ArtworkPositionFor(ctx context.Context, combinationID int64) (artworkPosition, error) {
	row, err := db.Table("print_combinations AS c").
		Join("print_positions AS p", "p.id", "=", "c.position_id").
		Join("print_types AS t", "t.id", "=", "c.type_id").
		WhereEq("c.id", combinationID).Select("p.allows_upload").
		SelectRaw("p.name || ' · ' || t.name AS label").First[artworkPosition](ctx)
	if db.IsNotFound(err) {
		return row, catalog.Invalid("configuration", texts.Get(ctx, "Print option unavailable."))
	}
	return row, err
}
