package storecontent

import (
	"context"
	"net/url"
	"slices"
	"strings"

	"go.laravel.com/db"

	"app/support/media"
	"app/support/shoplocale"
)

var Banners = db.Table("store_home_banners")

type Banner struct {
	ID        int64  `json:"id"`
	Label     string `json:"label"`
	Alt       string `json:"alt"`
	AltEN     string `json:"alt_en"`
	Href      string `json:"href"`
	HrefEN    string `json:"href_en"`
	MediaID   int64  `json:"media_id"`
	Active    bool   `json:"active"`
	Promotion *bool  `json:"promotion"`
	SortOrder int    `json:"sort_order"`
	Revision  *int64 `json:"revision"`
}

type Slide struct {
	ID               int64              `json:"id"`
	Alt              string             `json:"alt"`
	Href             string             `json:"href"`
	Image            string             `json:"image"`
	Width            int                `json:"width"`
	Height           int                `json:"height"`
	ResponsiveFormat string             `json:"-"`
	Photo            media.Presentation `json:"photo" db:"-"`
}

func PublicBanners(ctx context.Context, locale string, products *db.Query) ([]Slide, error) {
	return readSlides(ctx, products, publishedSlides(locale))
}

func PublicPromotions(ctx context.Context, locale string, products *db.Query) ([]Slide, error) {
	return readSlides(ctx, products, publishedSlides(locale).WhereEq("b.promotion", true))
}

func readSlides(ctx context.Context, products, query *db.Query) ([]Slide, error) {
	slides, err := query.Get[Slide](ctx)
	if err != nil {
		return nil, err
	}
	// Keep the editorial link intact so it works again if the product is republished.
	targets := make(map[int]string)
	var slugs []string
	for i := range slides {
		u, err := url.Parse(slides[i].Href)
		if err != nil || u.IsAbs() || u.Host != "" {
			continue
		}
		_, local := shoplocale.Split(u.Path)
		slug, ok := strings.CutPrefix(local, "/products/")
		if ok && slug != "" && !strings.Contains(slug, "/") {
			targets[i] = slug
			slugs = append(slugs, slug)
		}
	}
	if len(slugs) > 0 {
		visible, err := products.WhereIn("slug", slugs).Pluck[string](ctx, "slug")
		if err != nil {
			return nil, err
		}
		for i, slug := range targets {
			if !slices.Contains(visible, slug) {
				slides[i].Href = "/products"
			}
		}
	}
	for i := range slides {
		slide := &slides[i]
		slide.Photo = (media.File{Width: slide.Width, Height: slide.Height, ResponsiveFormat: slide.ResponsiveFormat}).Presentation()
	}
	return slides, nil
}

func publishedSlides(locale string) *db.Query {
	alt := shoplocale.Column("b", "name", "b.alt", locale) + " AS alt"
	href := shoplocale.Column("b", "description", "b.href", locale) + " AS href"
	if locale == "en" {
		alt = "COALESCE(NULLIF(b.alt_en,''), b.alt) AS alt"
		href = "COALESCE(NULLIF(b.href_en,''), b.href) AS href"
	}
	return db.Table("store_home_banners AS b").Join("media_files AS m", "m.id", "=", "b.media_id").
		WhereEq("b.active", true).WhereNull("m.trashed_at").WhereIn("m.id", media.Images.Select("id")).
		Select("b.id", "m.width", "m.height", "m.responsive_format").SelectRaw(alt).SelectRaw(href).
		SelectRaw("'/catalog-media/' || b.media_id || '/original' AS image").
		OrderBy("b.sort_order").OrderBy("b.id").Limit(20)
}

func ValidBannerLink(value string) bool { return value == "" || safeURL(value, false) }
