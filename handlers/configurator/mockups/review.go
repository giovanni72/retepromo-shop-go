package mockups

import (
	"bytes"
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"html/template"
	"mime"
	"strings"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/internal/configprotocol"
	"app/support/shoplocale"
)

//go:embed review.html
var markup string
var review = template.Must(template.New("mockup").Funcs(template.FuncMap{"tr": func(key string) string { return key }}).Parse(markup))

type page struct {
	Proposal
	Rules                                    *configprotocol.MockupPolicy
	Token, CSRF, Message, Error, Input, Lang string
}

func render(ctx context.Context, data page, status int) *web.Response {
	view, err := review.Clone()
	if err != nil {
		return web.Fail(err)
	}
	view.Funcs(template.FuncMap{"tr": func(key string) string { return lang.Get(ctx, key) }})
	data.Lang = shoplocale.Current(ctx)
	var buf bytes.Buffer
	if err := view.Execute(&buf, data); err != nil {
		return web.Fail(err)
	}
	return web.HTML(buf.String()).WithStatus(status).
		WithHeader("X-Frame-Options", "DENY").
		WithHeader("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
}

func unavailable(ctx context.Context, err error) *web.Response {
	if db.IsNotFound(err) {
		return render(ctx, page{Message: lang.Get(ctx, "Proposal unavailable. The link may have been suspended, expired, replaced or already used. Contact the store for help.")}, 410)
	}
	return web.Fail(err)
}

func Show(r *web.Request) *web.Response {
	return present(r, nil, "")
}

func present(r *web.Request, issue func(context.Context) string, input string) *web.Response {
	token := r.URL.Query().Get("version")
	p, err := offered(r, proposals(), token).First[Proposal](db.Writer(r))
	if err != nil {
		return unavailable(r, err)
	}
	rules, err := policy(r)
	if err != nil {
		return web.Abort(503)
	}
	ctx := mockupContext(r, p.Locale)
	status, message := 200, ""
	if issue != nil {
		status, message = 422, issue(ctx)
	}
	return render(ctx, page{Proposal: p, Rules: rules, Token: token, CSRF: r.Session().Token(), Error: message, Input: input}, status)
}

func Respond(r *web.Request) *web.Response {
	var input struct {
		Decision string `json:"decision"`
		Notes    string `json:"notes"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	state, message := "confirmed", "Mockup confermato"
	notes := ""
	switch input.Decision {
	case "confirmed":
	case "revision":
		rules, err := policy(r)
		if err != nil {
			return web.Abort(503)
		}
		notes = strings.TrimSpace(input.Notes)
		if n := utf8.RuneCountInString(notes); n < rules.MinimumNotes || n > rules.MaximumNotes || strings.ContainsRune(notes, 0) {
			return present(r, func(ctx context.Context) string {
				return fmt.Sprintf(lang.Get(ctx, "Describe the changes using between %d and %d characters."), rules.MinimumNotes, rules.MaximumNotes)
			}, notes)
		}
		state, message = "revision", "Revisione richiesta"
	default:
		return web.Abort(422)
	}
	p, err := answer(r, func(ctx context.Context) *db.Query { return offered(ctx, proposals(), r.URL.Query().Get("version")) }, state, message, notes)
	if err != nil {
		return unavailable(r, err)
	}
	ctx := mockupContext(r, p.Locale)
	thanks := lang.Get(ctx, "Mockup approved. Thank you, we have recorded your response.")
	if state == "revision" {
		thanks = lang.Get(ctx, "Revision requested. Thank you, we have recorded your response.")
	}
	return render(ctx, page{Proposal: p, Message: thanks}, 200)
}

func answer(r *web.Request, scope func(context.Context) *db.Query, state, message, notes string) (Proposal, error) {
	var p Proposal
	err := db.Transaction(r, func(ctx context.Context) error {
		if err := lockEnabled(ctx); err != nil {
			return err
		}
		var err error
		p, err = scope(ctx).LockForUpdate().First[Proposal](ctx)
		if err != nil {
			return err
		}
		if p.ExpiresAt == nil || !p.ExpiresAt.After(date.Now(ctx)) {
			return sql.ErrNoRows
		}
		return p.record(ctx, "Cliente", strings.TrimSpace(message+" "+notes), state, "", notes)
	})
	if err == nil {
		p.notify(r, state, notes)
	}
	return p, err
}

func Download(r *web.Request) *web.Response {
	id, err := r.PathInt("file")
	if err != nil {
		return web.Fail(err)
	}
	q := current().Join("order_mockup_files AS f", "f.order_id", "=", "m.order_id").
		WhereColumn("f.revision", "=", "m.revision").WhereEq("f.id", id).Select("f.filename", "f.content")
	if r.PathValue("order") != "" {
		order, err := r.PathInt("order")
		if err != nil {
			return web.Fail(err)
		}
		q = q.WhereEq("m.order_id", order)
	} else {
		q = offered(r, q, r.URL.Query().Get("version"))
	}
	f, err := q.First[struct {
		Filename string
		Content  []byte
	}](db.Writer(r))
	if err != nil {
		return web.Fail(err)
	}
	res := web.Text("")
	res.Body = f.Content
	return res.WithHeader("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.Filename})).
		WithHeader("Content-Type", "application/octet-stream").WithHeader("X-Content-Type-Options", "nosniff").WithHeader("Cache-Control", "private, no-store")
}
