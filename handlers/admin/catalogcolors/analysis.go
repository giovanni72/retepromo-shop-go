package catalogcolors

import (
	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/internal/shopmodules"
	"app/support/adminaccess"
)

type ColorAnalysis struct{}

func (batch review) candidates() []suggestion {
	var candidates []suggestion
	for _, row := range batch.Rows {
		if row.Source != "palette" && row.Source != "pattern" {
			candidates = append(candidates, row)
		}
	}
	return candidates
}

func (ColorAnalysis) Store(r *web.Request) *web.Response {
	in, err := r.Bind[struct {
		Token  string `json:"token"`
		Offset int    `json:"offset"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if in.Token == "" || len(in.Token) > 64 || in.Offset < 0 || in.Offset >= perPage || in.Offset%shopmodules.ColorBatchSize != 0 {
		return web.Abort(422)
	}
	settings, err := db.SelectOne[struct {
		Enabled bool
		Model   string
	}](r, "SELECT enabled, model FROM admin_remo_settings WHERE singleton")
	if err != nil {
		return web.Fail(err)
	}
	if !settings.Enabled {
		return web.Abort(403)
	}
	batch, found, err := cache.Get[review](r, reviewKey(r, in.Token))
	if err != nil {
		return web.Fail(err)
	}
	if !found {
		return web.Abort(409)
	}
	rows := batch.candidates()
	if in.Offset >= len(rows) {
		return web.Abort(422)
	}
	prompt := shopmodules.ColorPrompt{Model: settings.Model, Key: batch.Key}
	if batch.Brand != 0 {
		prompt.Input.Brand, err = db.Table("catalog_brands").WhereEq("id", batch.Brand).Value[string](r, "name")
		if err != nil {
			return web.Fail(err)
		}
	}
	media := adminaccess.Current(r).Has(adminaccess.MediaRead)
	for i, row := range rows[in.Offset:min(in.Offset+shopmodules.ColorBatchSize, len(rows))] {
		name := shopmodules.ColorName{Number: i + 1, Name: row.Name, NameEN: row.NameEN}
		if media && row.Source == "photo" && len(row.HexCodes) == 1 {
			name.PhotoHex = row.HexCodes[0]
		}
		prompt.IDs = append(prompt.IDs, row.ID)
		prompt.References = append(prompt.References, row.HexCodes)
		prompt.Input.Rows = append(prompt.Input.Rows, name)
	}
	return web.JSON(prompt)
}
