package storecontent

import (
	"context"

	"go.laravel.com/db"

	"app/support/shoplocale"
)

var Pages = db.Table("store_pages")
var Slugs = db.Table("store_page_slugs")

type PageText struct {
	Name           string `json:"name"`
	Body           string `json:"description"`
	Rich           bool   `json:"rich"`
	SEOTitle       string `json:"seoTitle"`
	SEODescription string `json:"seoDescription"`
}
type Page struct {
	ReviewData       db.JSON[PageData]            `json:"-"`
	TemplateKind     string                       `json:"template_kind"`
	TemplateVersion  int64                        `json:"template_version"`
	Localized        db.JSON[map[string]PageText] `json:"-" db:"localized_text"`
	ID               int64                        `json:"id"`
	Slug             string                       `json:"slug" transform:"lowercase"`
	Name             string                       `json:"name"`
	Body             string                       `json:"body"`
	Rich             bool                         `json:"rich"`
	SEOTitle         string                       `json:"seo_title"`
	SEODescription   string                       `json:"seo_description"`
	NameEN           string                       `json:"name_en"`
	BodyEN           string                       `json:"body_en"`
	RichEN           bool                         `json:"rich_en"`
	SEOTitleEN       string                       `json:"seo_title_en"`
	SEODescriptionEN string                       `json:"seo_description_en"`
	Published        bool                         `json:"published"`
	HeaderMenu       bool                         `json:"header_menu"`
	FooterMenu       bool                         `json:"footer_menu"`
	SortOrder        int                          `json:"sort_order"`
	Revision         *int64                       `json:"revision"`
}

type NavigationPage struct {
	Roles      string `json:"roles"`
	Slug       string `json:"slug"`
	Name       string `json:"name"`
	NameEN     string `json:"name_en"`
	HeaderMenu bool   `json:"header_menu"`
	FooterMenu bool   `json:"footer_menu"`
}

type PublicPage struct {
	Page
	Linked bool
}

func PublishedPages() *db.Query {
	return Pages.WhereEq("published", true).SelectRaw("EXISTS (SELECT 1 FROM store_page_roles WHERE page_id=store_pages.id) AS linked")
}

func (page PublicPage) Essential() bool {
	return page.Linked || page.TemplateKind != ""
}

func (page PublicPage) Available(code, primary string) bool {
	if page.Essential() {
		return page.CompleteFor(code)
	}
	return code == primary || code == "it" || code == "en" && page.HasEnglish() || page.Localized.V[code].Body != ""
}

func (page PublicPage) HasEnglish() bool {
	if page.Essential() {
		return page.CompleteFor("en")
	}
	return page.NameEN != "" || page.BodyEN != "" || page.SEOTitleEN != "" || page.SEODescriptionEN != ""
}

func Navigation(ctx context.Context) ([]NavigationPage, error) {
	return Pages.WhereEq("published", true).WhereRaw("(header_menu OR footer_menu OR EXISTS (SELECT 1 FROM store_page_roles WHERE page_id=store_pages.id))").
		Select("slug", "name_en", "header_menu").SelectRaw(`footer_menu OR EXISTS (SELECT 1 FROM store_page_roles WHERE page_id=store_pages.id) AS footer_menu,
 COALESCE((SELECT string_agg(kind, ',' ORDER BY kind) FROM store_page_roles WHERE page_id=store_pages.id),'') AS roles`).SelectRaw(shoplocale.Column("store_pages", "name", "name", shoplocale.Current(ctx)) + " AS name").OrderBy("sort_order").OrderBy("id").Get[NavigationPage](ctx)
}

func (page Page) Render(ctx context.Context, language, primary string) (PageText, string, error) {
	name, body, rich, seoTitle, seoDescription := page.Name, page.Body, page.Rich, page.SEOTitle, page.SEODescription
	bodyLocale := "it"
	english := language == "en"
	if english || primary == "en" {
		if page.NameEN != "" && (english || name == "") {
			name = page.NameEN
		}
		if page.BodyEN != "" && (english || body == "") {
			body, rich = page.BodyEN, page.RichEN
			bodyLocale = "en"
		}
		if page.SEOTitleEN != "" && (english || seoTitle == "") {
			seoTitle = page.SEOTitleEN
		}
		if page.SEODescriptionEN != "" && (english || seoDescription == "") {
			seoDescription = page.SEODescriptionEN
		}
	}
	localized := page.Localized.V[language]
	if localized.Name != "" {
		name = localized.Name
	}
	if localized.Body != "" {
		body, rich, bodyLocale = localized.Body, localized.Rich, language
	}
	if localized.SEOTitle != "" {
		seoTitle = localized.SEOTitle
	}
	if localized.SEODescription != "" {
		seoDescription = localized.SEODescription
	}
	if fallback := page.Localized.V[primary]; body == "" && fallback.Body != "" {
		name, body, rich, bodyLocale = fallback.Name, fallback.Body, fallback.Rich, primary
	}
	if rich {
		var err error
		body, err = RenderPageHTML(ctx, page.ID, bodyLocale, body)
		if err != nil {
			return PageText{}, "", err
		}
	}
	return PageText{Name: name, Body: body, Rich: rich, SEOTitle: seoTitle, SEODescription: seoDescription}, bodyLocale, nil
}
