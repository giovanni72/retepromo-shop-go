package storecontent

import (
	"context"

	"go.laravel.com/db"
)

var Pages = db.Table("store_pages")
var Slugs = db.Table("store_page_slugs")

type Page struct {
	ID               int64  `json:"id"`
	Slug             string `json:"slug" transform:"lowercase"`
	Name             string `json:"name"`
	Body             string `json:"body"`
	Rich             bool   `json:"rich"`
	SEOTitle         string `json:"seo_title"`
	SEODescription   string `json:"seo_description"`
	NameEN           string `json:"name_en"`
	BodyEN           string `json:"body_en"`
	RichEN           bool   `json:"rich_en"`
	SEOTitleEN       string `json:"seo_title_en"`
	SEODescriptionEN string `json:"seo_description_en"`
	Published        bool   `json:"published"`
	HeaderMenu       bool   `json:"header_menu"`
	FooterMenu       bool   `json:"footer_menu"`
	SortOrder        int    `json:"sort_order"`
	Revision         *int64 `json:"revision"`
}

type NavigationPage struct {
	Slug       string `json:"slug"`
	Name       string `json:"name"`
	NameEN     string `json:"name_en"`
	HeaderMenu bool   `json:"header_menu"`
	FooterMenu bool   `json:"footer_menu"`
}

func (page Page) HasEnglish() bool {
	return page.NameEN != "" || page.BodyEN != "" || page.SEOTitleEN != "" || page.SEODescriptionEN != ""
}

func Navigation(ctx context.Context) ([]NavigationPage, error) {
	return Pages.WhereEq("published", true).WhereRaw("(header_menu OR footer_menu)").
		Select("slug", "name", "name_en", "header_menu", "footer_menu").OrderBy("sort_order").OrderBy("id").Get[NavigationPage](ctx)
}
