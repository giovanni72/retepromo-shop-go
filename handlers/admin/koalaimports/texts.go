package koalaimports

import (
	"app/services"
	"app/support/koalaimport"
	"app/support/shoplocale"
	"go.laravel.com/web"
)

type Texts struct{}

func (Texts) Index(r *web.Request) *web.Response {
	source, err := services.From(r).Koala.Source(r)
	if err != nil {
		return sourceFailure(r, err)
	}
	languages, err := source.Languages(r)
	if err != nil {
		return sourceFailure(r, err)
	}
	return web.JSON(map[string]any{"languages": languages, "revision": source.Revision}).WithHeader("Cache-Control", "no-store")
}
func (Texts) Store(r *web.Request) *web.Response {
	input, err := r.Bind[struct {
		Revision int64  `json:"revision"`
		Language int64  `json:"language"`
		Locale   string `json:"locale"`
		Cursor   int64  `json:"cursor"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	source, err := services.From(r).Koala.Source(r)
	if err != nil {
		return sourceFailure(r, err)
	}
	l, err := shoplocale.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	if source.Revision != input.Revision || input.Cursor < 0 || input.Language <= 0 || !l.Available(input.Locale) || input.Locale == "it" {
		return web.Abort(422)
	}
	rows, err := source.Texts(r, input.Language, input.Cursor)
	if err != nil {
		return sourceFailure(r, err)
	}
	report, err := koalaimport.SaveTexts(r, source.Key(), input.Locale, input.Cursor, rows)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(report).WithHeader("Cache-Control", "no-store")
}
