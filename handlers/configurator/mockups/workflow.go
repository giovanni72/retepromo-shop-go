package mockups

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"

	p "app/internal/configprotocol"
	"app/mails"
	"app/services"
	"app/support/catalog"
	"app/support/checkout"
	"app/support/storefront"
)

type File struct {
	ID       int64  `json:"id"`
	Filename string `json:"filename"`
	Caption  string `json:"caption"`
}

type event struct {
	At      time.Time `json:"at"`
	Actor   string    `json:"actor"`
	Message string    `json:"message"`
}

type Proposal struct {
	OrderID   int64            `json:"-"`
	Reference string           `json:"-"`
	Locale    string           `json:"-"`
	Email     string           `json:"email"`
	Revision  int64            `json:"revision"`
	Version   int64            `json:"version"`
	State     string           `json:"state"`
	Notes     string           `json:"notes"`
	History   db.JSON[[]event] `json:"history"`
	Files     db.JSON[[]File]  `json:"files"`
	ExpiresAt *time.Time       `json:"expires_at"`
}

// Keep the shop preference stable until the proposal change commits.
func lockEnabled(ctx context.Context) error {
	_, err := checkout.SettingsTable.Select("id").WhereEq("mockup_enabled", true).SharedLock().Find[struct{ ID int64 }](ctx, 1)
	return err
}

func current() *db.Query {
	return db.Table("order_mockups AS m").Join("shop_orders AS o", "o.id", "=", "m.order_id").
		WhereColumn("o.commercial_revision", "=", "m.revision").
		WhereRaw("EXISTS (SELECT 1 FROM shop_checkout_settings WHERE id=1 AND mockup_enabled)")
}

func proposals() *db.Query {
	return current().Select("m.order_id", "m.revision", "m.version", "m.state", "m.notes", "m.history", "m.expires_at", "o.reference").
		SelectRaw("coalesce(o.snapshot->>'email','') AS email, coalesce(o.snapshot->>'locale','') AS locale").
		SelectRaw(`coalesce((SELECT jsonb_agg(jsonb_build_object('id',id,'filename',filename,'caption',caption) ORDER BY id)
 FROM order_mockup_files f WHERE f.order_id=m.order_id AND f.revision=m.revision),'[]'::jsonb) AS files`)
}

func ForOrder(ctx context.Context, id, revision int64) (Proposal, error) {
	return proposals().WhereEq("m.order_id", id).WhereEq("m.revision", revision).First[Proposal](db.Writer(ctx))
}

func digest(token string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(token))) }

func offered(ctx context.Context, q *db.Query, token string) *db.Query {
	return reviewable(ctx, q).WhereEq("m.digest", digest(token))
}

func reviewable(ctx context.Context, q *db.Query) *db.Query {
	return q.WhereEq("o.status", "placed").WhereRaw("o.display_status_id <> (SELECT id FROM shop_order_statuses WHERE role='completed')").WhereEq("m.state", "awaiting_confirmation").Where("m.expires_at", ">", date.Now(ctx))
}

func (p Proposal) record(ctx context.Context, actor, message, state, token, notes string) error {
	values := db.Values{"state": state, "version": p.Version + 1, "notes": notes, "digest": nil, "expires_at": nil,
		"history": db.NewJSON(append(p.History.V, event{date.Now(ctx), actor, message}))}
	if token != "" {
		values["digest"] = digest(token)
		values["expires_at"] = date.Now(ctx).Add(7 * 24 * time.Hour)
	}
	_, err := db.Table("order_mockups").WhereEq("order_id", p.OrderID).WhereEq("revision", p.Revision).Update(ctx, values)
	return err
}

type Message struct {
	Reference, URL, Body, Locale string
	Layout                       mails.Layout
}

func (m Message) Build(ctx context.Context) mail.Message {
	if m.Locale == "en" {
		return m.Layout.Action(ctx, "en", "Order mockup "+m.Reference, m.Body, "View mockup", m.URL, "")
	}
	subject := "Mockup ordine " + m.Reference
	return m.Layout.Action(ctx, "it", subject, m.Body, "Apri il mockup", m.URL, "")
}

func send(ctx context.Context, to string, message Message) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if mails.ManagedMailer(ctx) {
		rev, err := services.From(ctx).SMTP.TestRevision(ctx)
		if err != nil {
			return err
		}
		ctx = mails.WithSMTPRevision(ctx, rev)
	}
	layout, err := mails.LoadLayout(ctx)
	if err != nil {
		return err
	}
	message.Layout = layout
	return mail.To(mail.Addr(to)).Send(ctx, message)
}

func (p Proposal) invite(ctx context.Context, actor string) error {
	if len(p.Files.V) == 0 || p.Email == "" || storefront.Origin(ctx) == "" {
		return catalog.Invalid("mockup", "Verifica allegati, email cliente e indirizzo del negozio.")
	}
	token := rand.Text()
	link := storefront.Origin(ctx) + "/mockup?version=" + token
	if err := p.record(ctx, actor, "Proposta inviata a "+p.Email, "awaiting_confirmation", token, ""); err != nil {
		return err
	}
	body := "Scarica e controlla i file del mockup. Puoi confermare la proposta o chiedere modifiche entro 7 giorni."
	if p.Locale == "en" {
		body = "Download and review the mockup files. You have 7 days to approve the proposal or request changes."
	}
	if err := send(ctx, p.Email, Message{Reference: p.Reference, URL: link, Body: body, Locale: p.Locale}); err != nil {
		return catalog.Invalid("mockup", "Invio non riuscito. Verifica le impostazioni email e riprova.")
	}
	return nil
}

func (p Proposal) notify(ctx context.Context, state, notes string) {
	settings, err := checkout.LoadNotificationSettings(ctx)
	if err != nil {
		slog.Error("Destinatari mockup non disponibili", "order", p.OrderID)
		return
	}
	body := "Mockup confermato"
	if state == "revision" {
		body = "Revisione richiesta"
	}
	if settings.Locale == "en" {
		body = "Mockup approved"
		if state == "revision" {
			body = "Changes requested"
		}
	}
	if notes != "" {
		body += " " + notes
	}
	for _, to := range settings.Recipients.V {
		if err := send(ctx, to, Message{Reference: p.Reference, URL: fmt.Sprintf("%s/admin/orders/%d", storefront.Origin(ctx), p.OrderID), Body: body, Locale: settings.Locale}); err != nil {
			slog.Error("Notifica risposta mockup non inviata", "order", p.OrderID)
		}
	}
}

// Ask before opening a transaction. The module never receives customer data or tokens.
func policy(ctx context.Context) (*p.MockupPolicy, error) {
	engine := services.From(ctx).Configurator.Active()
	if engine == nil {
		return nil, errors.New("configuratore non disponibile")
	}
	result, err := engine.Evaluate(ctx, p.Request{Operation: "mockup"})
	if err != nil {
		return nil, err
	}
	// Earlier v1 packages explicitly report unknown operations.
	if result.Issue != nil && result.Issue.Field == "operation" {
		return &p.MockupPolicy{Editable: []string{"to_prepare", "revision", "awaiting_confirmation"}, Reopenable: []string{"confirmed", "awaiting_confirmation"}, MinimumNotes: 5, MaximumNotes: 2000}, nil
	}
	rules := result.Mockup
	if result.Issue != nil || rules == nil || rules.MinimumNotes < 1 || rules.MaximumNotes < rules.MinimumNotes || rules.MaximumNotes > 2000 {
		return nil, errors.New("regole mockup non valide")
	}
	return rules, nil
}
