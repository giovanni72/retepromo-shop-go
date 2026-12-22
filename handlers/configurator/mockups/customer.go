package mockups

import (
	"context"
	"fmt"
	"mime"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"app/models"
	"app/support/checkout"
	"app/support/shoplocale"
	"go.laravel.com/db"
	"go.laravel.com/web"
)

type publishedFile struct {
	File
	Version int64 `json:"version"`
}
type CustomerProof struct {
	Events     []checkout.CustomerEvent `json:"events,omitempty"`
	Version    int64                    `json:"version"`
	Files      []publishedFile          `json:"files"`
	Notes      string                   `json:"notes,omitempty"`
	AnsweredAt *time.Time               `json:"answered_at,omitempty"`
	ExpiresAt  *time.Time               `json:"expires_at,omitempty"`
}

func Published(ctx context.Context, order checkout.OrderView) (*CustomerProof, error) {
	if order.CustomerProof == "" {
		return nil, nil
	}
	p, err := ForOrder(ctx, order.ID, order.CommercialRevision)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if p.State != order.CustomerProof && !(order.CustomerProof == "expired" && p.State == "awaiting_confirmation") {
		return nil, nil
	}
	proof := &CustomerProof{Version: p.Version, ExpiresAt: p.ExpiresAt}
	for _, e := range p.History.V {
		item := checkout.CustomerEvent{At: e.At}
		switch {
		case strings.HasPrefix(e.Message, "Proposta inviata a "):
			item.Italian, item.English = "Bozza grafica disponibile", "Proof available"
		case e.Message == "Mockup confermato" || strings.HasPrefix(e.Message, "Conferma manuale tramite "):
			item.Italian, item.English = "Bozza approvata", "Proof approved"
		case strings.HasPrefix(e.Message, "Revisione richiesta "):
			item.Italian, item.English = "Modifiche richieste", "Changes requested"
		case e.Message == "Proposta riaperta":
			item.Italian, item.English = "Bozza in aggiornamento", "Proof being updated"
		default:
			continue
		}
		proof.Events = append(proof.Events, item)
	}
	if p.State == "revision" {
		proof.Notes = p.Notes
	}
	if p.State == "confirmed" && len(p.History.V) > 0 {
		proof.AnsweredAt = &p.History.V[len(p.History.V)-1].At
	}
	proof.Files, err = db.Table("order_proof_files").WhereEq("order_id", p.OrderID).WhereEq("revision", p.Revision).
		Select("id", "filename", "caption").SelectRaw("unnest(versions) AS version").OrderByDesc("version").OrderBy("id").Get[publishedFile](ctx)
	return proof, err
}

type audience bool

const (
	Account audience = false
	Guest   audience = true
)

func (a audience) owned(r *web.Request, q *db.Query) *db.Query {
	scope := checkout.Orders.Select("id")
	if a == Guest {
		token, _ := r.Session().Value[string]("shop_guest_receipt")
		if token == "" {
			return q.WhereRaw("FALSE")
		}
		scope = scope.WhereEq("guest_token", token)
	} else {
		scope = scope.WhereEq("customer_id", models.CurrentCustomer(r).ID)
	}
	return q.WhereIn("o.id", checkout.OrderByReference(scope, r.PathValue("order")))
}

func (a audience) Show(r *web.Request) *web.Response {
	id, err := r.PathInt("file")
	if err != nil {
		return web.Fail(err)
	}
	f, err := a.owned(r, current()).WhereEq("o.status", "placed").
		Join("order_proof_files AS f", "f.order_id", "=", "m.order_id").WhereColumn("f.revision", "=", "m.revision").
		WhereEq("f.id", id).Select("f.filename", "f.content").First[struct {
		Filename string
		Content  []byte
	}](db.Writer(r))
	if err != nil {
		return web.Fail(err)
	}
	kind := http.DetectContentType(f.Content)
	disposition := "attachment"
	if r.URL.Query().Get("preview") == "1" && (kind == "application/pdf" || kind == "image/jpeg" || kind == "image/png" || kind == "image/webp") {
		disposition = "inline"
	}
	res := web.Text("")
	res.Body = f.Content
	return res.WithHeader("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": f.Filename})).WithHeader("Content-Type", kind).WithHeader("X-Content-Type-Options", "nosniff").WithHeader("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'")
}

func (a audience) Store(r *web.Request) *web.Response {
	var input struct {
		Version  *int64 `json:"version"`
		Revision *int64 `json:"revision"`
		Confirm  bool   `json:"confirm"`
		Decision string `json:"decision"`
		Notes    string `json:"notes"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if input.Version == nil || input.Revision == nil {
		return web.Abort(422)
	}
	rules, err := policy(r)
	if err != nil {
		return web.Abort(503)
	}
	notes, message := "", "Mockup confermato"
	switch input.Decision {
	case "confirmed":
		if !input.Confirm {
			return web.Invalid("confirm", shoplocale.Text(r, "Conferma di aver verificato la bozza.", "Confirm that you checked the proof."))
		}
	case "revision":
		notes = strings.TrimSpace(input.Notes)
		if n := utf8.RuneCountInString(notes); n < rules.MinimumNotes || n > rules.MaximumNotes || strings.ContainsRune(notes, 0) {
			return web.Invalid("notes", fmt.Sprintf(shoplocale.Text(r, "Descrivi le modifiche in %d–%d caratteri.", "Describe changes in %d–%d characters."), rules.MinimumNotes, rules.MaximumNotes))
		}
		message = "Revisione richiesta"
	default:
		return web.Abort(422)
	}
	_, err = answer(r, func(ctx context.Context) *db.Query {
		return a.owned(r, reviewable(ctx, proposals())).WhereEq("m.revision", *input.Revision).WhereEq("m.version", *input.Version)
	}, input.Decision, message, notes)
	if db.IsNotFound(err) {
		return web.Invalid("decision", shoplocale.Text(r, "Bozza scaduta o modificata. Ricarica l’ordine.", "Proof expired or changed. Reload the order."))
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(strings.TrimSuffix(r.URL.Path, "/proof")).WithStatus(http.StatusSeeOther)
}
