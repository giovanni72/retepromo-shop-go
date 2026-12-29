package storecontent

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"
	"golang.org/x/net/html"
)

var Roles = db.Table("store_page_roles")

type Binding struct {
	Kind     string `json:"kind"`
	PageID   int64  `json:"page_id"`
	Revision int64  `json:"revision"`
}
type Requirement struct {
	Changes   []string `json:"changes,omitempty"`
	Images    bool     `json:"images,omitempty"`
	Kind      string   `json:"kind"`
	PageID    int64    `json:"page_id"`
	Revision  int64    `json:"revision"`
	PageName  string   `json:"page_name"`
	Published bool     `json:"published"`
	Missing   []string `json:"missing"`
	Version   int64    `json:"version"`
}
type Coverage struct {
	Review   bool          `json:"review"`
	Items    []Requirement `json:"items"`
	Ready    int           `json:"ready"`
	Required bool          `json:"required"`
}

func (c Coverage) Complete() bool { return c.Ready == len(Definitions) }

func (c Coverage) ReadyFor(code string) bool {
	for _, item := range c.Items {
		if !item.Published || item.Images || slices.Contains(item.Missing, code) {
			return false
		}
	}
	return len(c.Items) == len(Definitions)
}

func Pending(value string) bool {
	return strings.Contains(value, "{{") || strings.Contains(value, "}}") || strings.Contains(value, "[[") || strings.Contains(value, "]]")
}

func visibleText(body string, rich bool) (string, bool) {
	if !rich {
		return body, true
	}
	doc, err := cleanDocument(body, true)
	if err != nil {
		return "", false
	}
	var text strings.Builder
	for node := range doc.Descendants() {
		if node.Type == html.TextNode {
			text.WriteString(node.Data)
		}
	}
	return text.String(), true
}

func Usable(name, body string, rich bool) bool {
	text, ok := visibleText(body, rich)
	return ok && strings.TrimSpace(name) != "" && strings.TrimSpace(text) != "" && !Pending(name) && !Pending(body) && !Pending(text)
}

func (v PageText) unfinished() bool {
	text, ok := visibleText(v.Body, v.Rich)
	return !ok || Pending(v.Name) || Pending(v.Body) || Pending(text) || Pending(v.SEOTitle) || Pending(v.SEODescription)
}

func (p Page) CompleteFor(code string) bool {
	switch code {
	case "it":
		return Usable(p.Name, p.Body, p.Rich)
	case "en":
		return Usable(p.NameEN, p.BodyEN, p.RichEN)
	}
	v := p.Localized.V[code]
	return Usable(v.Name, v.Body, v.Rich)
}

func Invalid(field, message string) error {
	var fields validation.Errors
	fields.Add(field, message)
	return &web.InputError{Fields: fields}
}

func (p Page) Topics(ctx context.Context) ([]string, error) {
	return Roles.WhereEq("page_id", p.ID).Pluck[string](ctx, "kind")
}

func (p Page) IsTerms(topics []string) bool {
	return p.TemplateKind == "terms" || slices.Contains(topics, "terms")
}

func CheckPublication(ctx context.Context, p, current Page) error {
	store, err := IdentityTable.SharedLock().Find[Identity](ctx, 1)
	if err != nil {
		return err
	}
	if current.Published {
		for _, code := range store.Ordered() {
			if current.CompleteFor(code) && !p.CompleteFor(code) {
				return Invalid("published", fmt.Sprintf(lang.Get(ctx, "Complete the title and text of %s in %s to keep this edition available."), p.Name, strings.ToUpper(code)))
			}
		}
	}
	it := PageText{Name: p.Name, Body: p.Body, Rich: p.Rich, SEOTitle: p.SEOTitle, SEODescription: p.SEODescription}
	en := PageText{Name: p.NameEN, Body: p.BodyEN, Rich: p.RichEN, SEOTitle: p.SEOTitleEN, SEODescription: p.SEODescriptionEN}
	if !p.CompleteFor(store.Primary) || it.unfinished() || en.unfinished() {
		return Invalid("published", lang.Get(ctx, "Complete the primary text and replace all placeholders before publishing."))
	}
	for _, v := range p.Localized.V {
		if v.unfinished() {
			return Invalid("published", lang.Get(ctx, "Complete the primary text and replace all placeholders before publishing."))
		}
	}
	return nil
}

func Inspect(ctx context.Context) (Coverage, error) {
	identity, err := LoadIdentity(ctx)
	if err != nil {
		return Coverage{}, err
	}
	links, err := Roles.Get[Binding](ctx)
	if err != nil {
		return Coverage{}, err
	}
	pages, err := Pages.WhereIn("id", Roles.Select("page_id")).Get[Page](ctx)
	if err != nil {
		return Coverage{}, err
	}
	var data PageData
	if len(pages) > 0 {
		data, err = CurrentData(ctx, identity)
		if err != nil {
			return Coverage{}, err
		}
	}
	byKind := make(map[string]Binding, len(links))
	for _, link := range links {
		byKind[link.Kind] = link
	}
	byID := make(map[int64]Page, len(pages))
	for _, page := range pages {
		byID[page.ID] = page
	}
	c := Coverage{Required: identity.RequireInformation}
	languages := identity.Ordered()
	for _, d := range Definitions {
		link := byKind[d.Kind]
		item := Requirement{Kind: d.Kind, PageID: link.PageID, Revision: link.Revision, Missing: []string{}}
		if page, ok := byID[link.PageID]; ok {
			item.PageName, item.Published = page.Name, page.Published
			item.Changes = page.Changed(data)
			item.Images = d.Kind == "terms" && page.HasImages()
			c.Review = c.Review || len(item.Changes) > 0
			if page.TemplateKind == d.Kind {
				item.Version = page.TemplateVersion
			}
			for _, code := range languages {
				if !page.CompleteFor(code) {
					item.Missing = append(item.Missing, code)
				}
			}
		}
		if item.Published && !item.Images && len(item.Missing) == 0 {
			c.Ready++
		}
		c.Items = append(c.Items, item)
	}
	return c, nil
}

func LockPages(ctx context.Context) error {
	_, err := db.Exec(ctx, "LOCK TABLE store_pages IN SHARE ROW EXCLUSIVE MODE")
	return err
}

// Called inside the same transaction as setup or the explicit operator action.
func AddDraft(ctx context.Context, t Template, store Identity, assign bool) (int64, error) {
	d, ok := DefinitionFor(t.Kind)
	if !ok || t.Version < 1 || utf8.RuneCountInString(t.Body) > 60000 || utf8.RuneCountInString(t.BodyEN) > 60000 {
		return 0, Invalid("kind", lang.Get(ctx, "Check the information template."))
	}
	slug := d.Slug
	for i := 2; ; i++ {
		taken, err := Slugs.WhereEq("slug", slug).Exists(ctx)
		if err != nil {
			return 0, err
		}
		if !taken {
			break
		}
		slug = fmt.Sprintf("%s-%d", d.Slug, i)
	}
	if !store.English {
		t.BodyEN, d.NameEN = "", ""
	}
	if !store.Italian {
		t.Body = ""
	}
	now := date.Now(ctx)
	id, err := Pages.InsertGetID(ctx, db.Values{"slug": slug, "name": d.Name, "name_en": d.NameEN, "body": t.Body, "body_en": t.BodyEN, "template_kind": d.Kind, "template_version": t.Version, "review_data": db.NewJSON(t.reviewData), "created_at": now, "updated_at": now})
	if err != nil {
		return 0, err
	}
	if err = Slugs.Insert(ctx, db.Values{"slug": slug, "page_id": id}); err != nil {
		return 0, err
	}
	if assign {
		err = Roles.Insert(ctx, db.Values{"kind": d.Kind, "page_id": id})
	}
	return id, err
}

func Initialize(ctx context.Context, templates []Template) error {
	if err := LockPages(ctx); err != nil {
		return err
	}
	present, err := Pages.Exists(ctx)
	if err != nil || present {
		return err
	}
	store, err := LoadIdentity(ctx)
	if err != nil {
		return err
	}
	if len(templates) == 0 {
		templates = BaseTemplates()
	}
	filled, err := Populate(ctx, store, templates)
	if err != nil {
		return err
	}
	for _, t := range filled {
		if _, err = AddDraft(ctx, t, store, true); err != nil {
			return err
		}
	}
	_, err = IdentityTable.WhereEq("id", 1).Update(ctx, db.Values{"require_information": true})
	return err
}
