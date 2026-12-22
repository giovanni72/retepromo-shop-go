package shops

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"image/jpeg"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"
)

type LandingSection struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Visible bool   `json:"visible"`
}
type LandingFAQ struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}
type LandingContent struct {
	Text     map[string]string `json:"text"`
	Sections []LandingSection  `json:"sections"`
	FAQ      []LandingFAQ      `json:"faq"`
	Prices   []int             `json:"prices"`
	Photo    string            `json:"photo"`
}
type LandingState struct {
	Revision    int64          `json:"revision"`
	Draft       LandingContent `json:"draft"`
	Published   LandingContent `json:"published"`
	ChangedAt   *time.Time     `json:"changedAt"`
	PublishedAt *time.Time     `json:"publishedAt"`
}
type LandingInputError struct{ error }

type landingSnapshot struct{ html, photo, withoutPlans []byte }

var ErrLandingConflict = errors.New("La pagina è stata aggiornata in un’altra scheda. Ricarica prima di salvare.")

func LandingDefaults() LandingContent {
	var c LandingContent
	data, err := landingFiles.ReadFile("landing/defaults.json")
	if err != nil {
		panic(err)
	}
	if err = json.Unmarshal(data, &c); err != nil {
		panic(err)
	}
	return c
}

func validCopy(s string, max int) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= max && !strings.ContainsRune(s, 0)
}

func (c LandingContent) validate() error {
	defaults := LandingDefaults()
	if len(c.Text) != len(defaults.Text) || len(c.Sections) != len(defaults.Sections) || len(c.Prices) != 5 {
		return errors.New("Contenuto incompleto. Ricarica la pagina.")
	}
	for k := range defaults.Text {
		if !validCopy(c.Text[k], 1000) {
			return errors.New("Compila tutti i testi con un massimo di 1000 caratteri per campo.")
		}
	}
	email := c.Text["email"]
	if a, err := mail.ParseAddress(email); err != nil || a.Address != email || strings.ContainsAny(email, "?#%&") || len(email) > 254 {
		return errors.New("Inserisci un indirizzo email valido.")
	}
	allowed := map[string]bool{}
	for _, s := range defaults.Sections {
		allowed[s.ID] = true
	}
	for _, s := range c.Sections {
		if !allowed[s.ID] || !validCopy(s.Label, 30) {
			return errors.New("Verifica le sezioni e i titoli del menu.")
		}
		delete(allowed, s.ID)
		if s.ID == "faq" && s.Visible && len(c.FAQ) == 0 {
			return errors.New("Aggiungi una domanda o nascondi le FAQ.")
		}
	}
	if len(c.FAQ) > 30 {
		return errors.New("Sono consentite al massimo 30 domande.")
	}
	for _, q := range c.FAQ {
		if !validCopy(q.Question, 200) || !validCopy(q.Answer, 1500) {
			return errors.New("Completa le domande e le risposte delle FAQ.")
		}
	}
	for _, p := range c.Prices {
		if p < 0 || p > 1000000 {
			return errors.New("Inserisci importi da 0 a 10.000 euro.")
		}
	}
	return nil
}

func (n *Network) renderLanding(ctx context.Context, c LandingContent, preview bool) (*landingSnapshot, error) {
	var offers []publicPlan
	if n.registry != nil {
		rows, err := n.registry.Query(ctx, `SELECT p.code,r.terms FROM public.managed_plans p JOIN public.managed_plan_revisions r ON r.plan_id=p.id AND r.revision=p.published WHERE NOT p.archived AND r.visible ORDER BY r.position,p.code`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var code string
			var t PlanTerms
			if err = rows.Scan(&code, &t); err != nil {
				return nil, err
			}
			offers = append(offers, landingOffer(code, t, c.Text["email"]))
		}
		if err = rows.Err(); err != nil {
			return nil, err
		}
	}
	return c.render(n.PublicSiteURL(), preview, offers...)
}

func (c LandingContent) render(origin string, preview bool, offers ...publicPlan) (*landingSnapshot, error) {
	if err := c.validate(); err != nil {
		return nil, err
	}
	var photo []byte
	// Published assets obey the current host's self-only CSP. A srcdoc preview
	// otherwise resolves relative URLs against the admin panel.
	assetBase := "/"
	if preview {
		assetBase = origin
	}
	imagePath := "retepromo/gadget.webp"
	image := template.URL(assetBase + imagePath)
	if c.Photo != "" {
		data, err := base64.StdEncoding.DecodeString(c.Photo)
		cfg, e := jpeg.DecodeConfig(bytes.NewReader(data))
		if err != nil || len(data) > 480000 || e != nil || cfg.Width > 2000 || cfg.Height > 2000 {
			return nil, errors.New("Immagine JPEG non valida o troppo grande.")
		}
		if _, err = jpeg.Decode(bytes.NewReader(data)); err != nil {
			return nil, errors.New("Immagine non leggibile.")
		}
		photo = data
		imagePath = "retepromo/cover.jpg"
		image = template.URL(assetBase + imagePath)
		if preview {
			image = template.URL("data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(data))
		}
	}
	money := func(p int) string { return fmt.Sprintf("%d,%02d €", p/100, p%100) }
	goods, ink, setup := 100*c.Prices[1], 100*c.Prices[3], c.Prices[4]
	prices, _ := json.Marshal(c.Prices)
	// The local landing has a retepromo alias, but the demo is a shop on localhost.
	scheme, host, _ := strings.Cut(origin, "://")
	if strings.HasPrefix(host, "retepromo.localhost:") || host == "retepromo.localhost/" {
		host = strings.TrimPrefix(host, "retepromo.")
	}
	view := struct {
		DemoURL                           string
		Offers                            []publicPlan
		HasMonthly, HasAnnual, HasSupport bool
		LandingContent
		Origin, AssetBase, SocialImage, Mail, Goods, Ink, Setup, Total, Prices string
		Image                                                                  template.URL
		ShowExample                                                            bool
	}{
		Offers: offers, LandingContent: c, Origin: origin, AssetBase: assetBase, SocialImage: origin + imagePath, Image: image,
		DemoURL: scheme + "://demo." + host,
		Mail:    "mailto:" + c.Text["email"] + "?subject=Informazioni%20RetePromo",
		Goods:   money(goods), Ink: money(ink), Setup: money(setup), Total: money(goods + ink + setup), Prices: string(prices),
	}
	for _, p := range offers {
		view.HasMonthly = view.HasMonthly || p.Monthly.Price != ""
		view.HasAnnual = view.HasAnnual || p.Annual.Price != ""
		view.HasSupport = view.HasSupport || p.Support != ""
	}
	for _, s := range c.Sections {
		if s.ID == "configuratore" {
			view.ShowExample = s.Visible
		}
	}
	var buf bytes.Buffer
	if err := landingPage.Execute(&buf, view); err != nil {
		return nil, err
	}
	snapshot := &landingSnapshot{html: buf.Bytes(), photo: photo}
	if len(offers) > 0 && !preview {
		view.Offers = nil
		var fallback bytes.Buffer
		if err := landingPage.Execute(&fallback, view); err != nil {
			return nil, err
		}
		snapshot.withoutPlans = fallback.Bytes()
	}
	return snapshot, nil
}

func (n *Network) Landing(ctx context.Context) (LandingState, error) {
	var state LandingState
	var draft, live []byte
	err := n.registry.QueryRow(ctx, "SELECT revision,draft,published,changed_at,published_at FROM public.managed_landing WHERE id=1").Scan(&state.Revision, &draft, &live, &state.ChangedAt, &state.PublishedAt)
	if err != nil {
		return state, err
	}
	state.Published = LandingDefaults()
	if live != nil {
		if err = json.Unmarshal(live, &state.Published); err != nil {
			return state, err
		}
	}
	if draft == nil {
		draft = live
	}
	if draft == nil {
		state.Draft = LandingDefaults()
	} else {
		err = json.Unmarshal(draft, &state.Draft)
	}
	return state, err
}

func (n *Network) PreviewLanding(c LandingContent) (string, error) {
	snapshot, err := n.renderLanding(n.life, c, true)
	if err != nil {
		return "", err
	}
	return string(snapshot.html), nil
}

func (n *Network) SaveLanding(ctx context.Context, c LandingContent, revision, actor int64, publish bool) error {
	if c.FAQ == nil {
		c.FAQ = []LandingFAQ{}
	}
	if n.surfaces != nil {
		n.surfaces.publish.Lock()
		defer n.surfaces.publish.Unlock()
	}
	snapshot, err := n.renderLanding(ctx, c, false)
	if err != nil {
		return LandingInputError{err}
	}
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}

	tag, err := n.registry.Exec(ctx, `UPDATE public.managed_landing SET draft=$1::jsonb,
 published=CASE WHEN $2 THEN $1::jsonb ELSE published END,
 published_at=CASE WHEN $2 THEN now() ELSE published_at END,
 changed_by=$3,changed_at=now(),revision=revision+1 WHERE id=1 AND revision=$4`, data, publish, actor, revision)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrLandingConflict
	}
	if publish && n.surfaces != nil {
		n.surfaces.landing.Store(snapshot)
		n.surfaces.plansPending.Store(false)
	}
	return nil
}
