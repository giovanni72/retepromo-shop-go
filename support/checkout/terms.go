package checkout

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	texts "app/resources/translations"
	"app/support/catalog"
	"app/support/shoplocale"
	"app/support/storecontent"
)

type Terms struct {
	PageID     int64      `json:"page_id"`
	Revision   int64      `json:"revision"`
	Locale     string     `json:"locale"`
	Title      string     `json:"title"`
	Body       string     `json:"body"`
	Rich       bool       `json:"rich"`
	Digest     string     `json:"digest"`
	AcceptedAt *time.Time `json:"accepted_at,omitempty"`
}

var acceptedTerms = db.Table("shop_order_terms")

func OrderTerms(ctx context.Context, orderID int64) (*Terms, error) {
	terms, err := acceptedTerms.WhereEq("order_id", orderID).First[Terms](ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &terms, nil
}

// The signed review binds the rendered edition, including the language actually used by fallback.
func ReviewTerms(ctx context.Context, lock bool) (*Terms, bool, error) {
	if lock {
		if _, err := db.Exec(ctx, "LOCK TABLE store_page_roles IN SHARE MODE"); err != nil {
			return nil, false, err
		}
	}
	store, err := storecontent.LoadIdentity(ctx)
	if err != nil {
		return nil, false, err
	}
	links := storecontent.Roles
	if !store.RequireInformation {
		links = links.WhereEq("kind", "terms")
	}
	bindings, err := links.Get[storecontent.Binding](ctx)
	if err != nil {
		return nil, false, err
	}
	if store.RequireInformation && len(bindings) != len(storecontent.Definitions) {
		return nil, false, nil
	}
	if len(bindings) == 0 {
		return nil, true, nil
	}
	var termsID int64
	ids := make([]int64, 0, len(bindings))
	for _, link := range bindings {
		ids = append(ids, link.PageID)
		if link.Kind == "terms" {
			termsID = link.PageID
		}
	}
	query := storecontent.Pages.WhereIn("id", ids)
	if lock {
		query = query.SharedLock()
	}
	pages, err := query.Get[storecontent.Page](ctx)
	if err != nil {
		return nil, false, err
	}
	language := shoplocale.Current(ctx)
	var agreement *Terms
	for _, p := range pages {
		if store.RequireInformation && (!p.Published || !p.CompleteFor(language)) {
			return nil, false, nil
		}
		if p.ID != termsID || !p.Published {
			continue
		}
		if p.HasImages() {
			return nil, false, nil
		}
		display := language
		if !store.RequireInformation && !p.CompleteFor(language) && p.CompleteFor(store.Primary) {
			display = store.Primary
		}
		edition, locale, err := p.Render(ctx, display, store.Primary)
		if err != nil {
			return nil, false, err
		}
		if !storecontent.Usable(edition.Name, edition.Body, edition.Rich) {
			return nil, false, nil
		}
		agreement = &Terms{PageID: p.ID, Revision: *p.Revision, Locale: locale, Title: edition.Name, Body: edition.Body, Rich: edition.Rich}
		raw, err := json.Marshal(agreement)
		if err != nil {
			return nil, false, err
		}
		digest := sha256.Sum256(raw)
		agreement.Digest = hex.EncodeToString(digest[:])
	}
	return agreement, !store.RequireInformation || agreement != nil, nil
}

func verifyTerms(ctx context.Context, review Review) (*Terms, error) {
	terms, ready, err := ReviewTerms(ctx, true)
	if err != nil {
		return nil, err
	}
	if !ready || terms == nil && review.TermsDigest != "" || terms != nil && terms.Digest != review.TermsDigest {
		return nil, staleReview(ctx)
	}
	if terms != nil && !review.AcceptTerms {
		return nil, catalog.Invalid("accept_terms", texts.Get(ctx, "Accept the terms of sale to place your order."))
	}
	return terms, nil
}

func (t Terms) record(ctx context.Context, id int64) error {
	return acceptedTerms.Insert(ctx, db.Values{"order_id": id, "page_id": t.PageID, "revision": t.Revision, "locale": t.Locale,
		"title": t.Title, "body": t.Body, "rich": t.Rich, "digest": t.Digest, "accepted_at": date.Now(ctx).UTC()})
}
