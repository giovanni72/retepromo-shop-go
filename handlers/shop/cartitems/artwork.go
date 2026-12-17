package cartitems

import (
	"app/support/cart"
	"app/support/catalog"
	"app/support/checkout"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"go.laravel.com/db"
	"go.laravel.com/web"
	"io"
	"net/http"
	"path/filepath"

	"strings"
	"unicode"
	"unicode/utf8"
)

type artworkFile struct {
	name string
	data []byte
}

const artworkLimit = 10 << 20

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
			return input, artworkUploads{}, catalog.Invalid("configuration", "Configurazione non valida.")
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
		return input, artworkUploads{}, catalog.Invalid("artwork", "Configurazione degli allegati non valida.")
	}
	return input, artworkUploads{positions: ids, files: form.Files}, nil
}

func (uploads artworkUploads) read() (map[int64]artworkFile, error) {
	if len(uploads.files) == 0 {
		return nil, nil
	}
	const limit = 25 << 20
	invalid := func(msg string) (map[int64]artworkFile, error) { return nil, catalog.Invalid("artwork", msg) }
	files := map[int64]artworkFile{}
	var total int64
	for i, h := range uploads.files {
		id := uploads.positions[i]
		if _, exists := files[id]; exists || id <= 0 || h == nil {
			return invalid("Posizione del file non valida.")
		}
		total += h.Size
		if total > limit || h.Size > artworkLimit || h.Size < 1 || utf8.RuneCountInString(h.Name) > 200 || strings.ContainsFunc(h.Name, unicode.IsControl) {
			return invalid("File non valido. Massimo 10 MB per file e 25 MB complessivi.")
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
			return invalid("Scegli un file PDF, PNG o JPEG valido.")
		}
		files[id] = artworkFile{h.Name, data}
	}
	return files, nil
}

func saveArtwork(ctx context.Context, cartID int64, group string, prints []cart.PrintChoice, files map[int64]artworkFile) error {
	settings, err := checkout.SettingsTable.SharedLock().Find[checkout.Settings](ctx, 1)
	if err != nil {
		return err
	}
	for _, print := range prints {
		row, err := artworkPositionFor(ctx, print.CombinationID)
		if err != nil {
			return err
		}
		file, ok := files[print.CombinationID]
		if row.AllowsUpload && !ok && settings.ArtworkRequired {
			return catalog.Invalid("artwork", "Allega il file per "+row.Label+".")
		}
		if !ok {
			continue
		}
		if !row.AllowsUpload {
			return catalog.Invalid("artwork", "Questa posizione non accetta file.")
		}
		if err := db.Table("print_artworks").Insert(ctx, db.Values{"cart_id": cartID, "configuration_id": group, "combination_id": print.CombinationID, "label": row.Label + " " + print.Format, "filename": file.name, "content": file.data}); err != nil {
			return err
		}
		delete(files, print.CombinationID)
	}
	if len(files) > 0 {
		return catalog.Invalid("artwork", "Allega i file solo alle lavorazioni selezionate.")
	}
	return nil
}

func checkArtworkRetry(ctx context.Context, cartID int64, group string, files map[int64]artworkFile) error {
	rows, err := db.Table("print_artworks").WhereEq("cart_id", cartID).WhereEq("configuration_id", group).Select("combination_id", "filename").SelectRaw("encode(sha256(content), 'hex') AS digest").Get[struct {
		CombinationID    int64
		Filename, Digest string
	}](ctx)
	if err != nil {
		return err
	}
	changed := catalog.Invalid("artwork", "I file di questa configurazione sono cambiati. Riapri il carrello.")
	if len(rows) != len(files) {
		return changed
	}
	for _, row := range rows {
		f, ok := files[row.CombinationID]
		d := sha256.Sum256(f.data)
		if !ok || row.Filename != f.name || hex.EncodeToString(d[:]) != row.Digest {
			return changed
		}
	}
	return nil
}

type artworkPosition struct {
	AllowsUpload bool
	Label        string
}

func artworkPositionFor(ctx context.Context, combinationID int64) (artworkPosition, error) {
	row, err := db.Table("print_combinations AS c").
		Join("print_positions AS p", "p.id", "=", "c.position_id").
		Join("print_types AS t", "t.id", "=", "c.type_id").
		WhereEq("c.id", combinationID).Select("p.allows_upload").
		SelectRaw("p.name || ' · ' || t.name AS label").First[artworkPosition](ctx)
	if db.IsNotFound(err) {
		return row, catalog.Invalid("configuration", "Lavorazione non disponibile.")
	}
	return row, err
}
