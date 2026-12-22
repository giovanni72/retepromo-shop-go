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
	"go.laravel.com/web"

	"app/internal/configprotocol"
)

//go:embed review.html
var markup string
var review = template.Must(template.New("mockup").Parse(markup))

type page struct {
	Proposal
	Rules                              *configprotocol.MockupPolicy
	Token, CSRF, Message, Error, Input string
}

func render(data page, status int) *web.Response {
	var buf bytes.Buffer
	if err := review.Execute(&buf, data); err != nil {
		return web.Fail(err)
	}
	return web.HTML(buf.String()).WithStatus(status).
		WithHeader("X-Frame-Options", "DENY").
		WithHeader("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
}

func unavailable(err error) *web.Response {
	if db.IsNotFound(err) {
		return render(page{Message: "Proposta non disponibile. Il link potrebbe essere sospeso, scaduto, sostituito o già utilizzato. Contatta il negozio per assistenza."}, 410)
	}
	return web.Fail(err)
}

func Show(r *web.Request) *web.Response {
	return present(r, "", "")
}

func present(r *web.Request, issue, input string) *web.Response {
	token := r.URL.Query().Get("version")
	p, err := offered(r, proposals(), token).First[Proposal](db.Writer(r))
	if err != nil {
		return unavailable(err)
	}
	rules, err := policy(r)
	if err != nil {
		return web.Abort(503)
	}
	status := 200
	if issue != "" {
		status = 422
	}
	return render(page{Proposal: p, Rules: rules, Token: token, CSRF: r.Session().Token(), Error: issue, Input: input}, status)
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
			return present(r, fmt.Sprintf("Descrivi le modifiche con un testo da %d a %d caratteri.", rules.MinimumNotes, rules.MaximumNotes), notes)
		}
		state, message = "revision", "Revisione richiesta"
	default:
		return web.Abort(422)
	}
	p, err := answer(r, func(ctx context.Context) *db.Query { return offered(ctx, proposals(), r.URL.Query().Get("version")) }, state, message, notes)
	if err != nil {
		return unavailable(err)
	}
	return render(page{Proposal: p, Message: message + ". Grazie, abbiamo registrato la tua risposta."}, 200)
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
