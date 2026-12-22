package mails

import (
	texts "app/resources/translations"
	"app/support/shoplocale"
	"context"
	"strconv"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/db"

	"app/support/media"
	"app/support/storecontent"
)

type Design struct {
	OuterBackground string `json:"outer_background"`
	Accent          string `json:"accent"`
	Align           string `json:"align"`
	Width           int    `json:"width"`
	ArtStyle        string `json:"art_style"`
	Art             bool   `json:"art"`
	Name            string `json:"name"`
	Contact         string `json:"contact"`
	Phone           string `json:"phone"`
	Legal           string `json:"legal"`
	Help            bool   `json:"help"`
	Footer          bool   `json:"footer"`
	Social          bool   `json:"social"`
	Instagram       string `json:"instagram"`
	Facebook        string `json:"facebook"`
	LinkedIn        string `json:"linkedin"`
	Privacy         string `json:"privacy"`
}

type TemplateSettings struct {
	Revision    int64           `json:"revision"`
	LogoMediaID *int64          `json:"logo_media_id" db:"logo_media_id"`
	Design      db.JSON[Design] `json:"design"`
}

var Templates = db.Table("store_email_template")

func DefaultDesign() Design {
	return Design{OuterBackground: "#ffffff", Accent: "#0045e8", Align: "center", Width: 156, Art: true, ArtStyle: "classic", Help: true, Footer: true, Social: true}
}

func LoadSettings(ctx context.Context) (TemplateSettings, error) {
	s, err := Templates.Find[TemplateSettings](ctx, 1)
	if s.Revision == 0 {
		s.Design = db.NewJSON(DefaultDesign())
	} else if !ValidArtStyle(s.Design.V.ArtStyle) {
		s.Design.V.ArtStyle = DefaultDesign().ArtStyle
	}
	if s.Design.V.OuterBackground == "" {
		s.Design.V.OuterBackground = DefaultDesign().OuterBackground
	}
	return s, err
}

type Layout struct {
	phrases   texts.Overrides
	languages shoplocale.Languages
	Design
	TestNotice string
	Logo       []byte
	Products   map[string][]byte
}

func LoadLayout(ctx context.Context) (Layout, error) {
	settings, err := LoadSettings(ctx)
	if err != nil {
		return Layout{}, err
	}
	return settings.Layout(ctx)
}

func (s TemplateSettings) Layout(ctx context.Context) (Layout, error) {
	store, err := storecontent.LoadIdentity(ctx)
	if err != nil {
		return Layout{}, err
	}
	languages, err := shoplocale.Load(ctx)
	if err != nil {
		return Layout{}, err
	}
	l := Layout{languages: languages, Design: s.Design.V, phrases: texts.Overrides{}}
	rows, err := db.Select[texts.Edition](ctx, `SELECT DISTINCT ON(locale) area,locale,revision,phrases FROM translation_revisions WHERE area='emails' ORDER BY locale,revision DESC`)
	if err != nil {
		return Layout{}, err
	}
	for _, row := range rows {
		l.phrases[row.Locale] = row.Phrases.V
	}
	if l.Name == "" {
		l.Name = store.Name
	}
	if l.Name == "" {
		l.Name = config.From(ctx).App.Name
	}
	if l.Contact == "" {
		l.Contact = store.ContactEmail
	}
	if l.Phone == "" {
		l.Phone = store.Phone
	}
	if l.Legal == "" {
		l.Legal = join(store.LegalName, store.Address, strings.TrimSpace(store.PostalCode+" "+store.City), store.Region, store.Country)
	}
	logo := s.LogoMediaID
	if logo == nil {
		logo = store.LogoMediaID
	}
	if logo != nil {
		l.Logo = media.ReadEmailLogo(ctx, *logo)
	}
	return l, nil
}

func join(values ...string) string {
	var parts []string
	for _, v := range values {
		if v != "" {
			parts = append(parts, v)
		}
	}
	return strings.Join(parts, " · ")
}

func (l *Layout) LoadProducts(ctx context.Context, summary *OrderMailSummary) {
	if summary == nil {
		return
	}
	l.Products = map[string][]byte{}
	size := 0
	for i, item := range summary.Items {
		if i >= 12 {
			break
		}
		if _, exists := l.Products[item.Image]; exists {
			continue
		}
		path, ok := strings.CutPrefix(item.Image, "/catalog-media/")
		if !ok {
			continue
		}
		raw, ok := strings.CutSuffix(path, "/original")
		if !ok {
			continue
		}
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			continue
		}
		data := media.ReadThumbnail(ctx, id)
		size += len(data)
		if size > 1024*1024 {
			break
		}
		l.Products[item.Image] = data
	}
}
