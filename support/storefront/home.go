package storefront

import (
	"context"
	"fmt"
	"slices"

	"go.laravel.com/date"

	"app/support/cart"
	"app/support/catalog"
	"app/support/homepage"
	"app/support/media"
	"app/support/shoplocale"
	"app/support/storecontent"
)

type HomeTile struct {
	Copy        homepage.Copy       `json:"copy"`
	Image       string              `json:"image"`
	MobilePhoto *media.Presentation `json:"mobile_photo,omitempty"`
	Mobile      string              `json:"mobile"`
	Photo       *media.Presentation `json:"photo,omitempty"`
}

type HomeBlock struct {
	Kind     string               `json:"kind"`
	Copy     homepage.Copy        `json:"copy"`
	Device   string               `json:"device"`
	Tone     string               `json:"tone"`
	Layout   string               `json:"layout"`
	Columns  int                  `json:"columns"`
	Tiles    []HomeTile           `json:"tiles,omitempty"`
	Banners  []storecontent.Slide `json:"banners,omitempty"`
	Cards    []Card               `json:"cards,omitempty"`
	Position int                  `json:"position"`
}

func HomeBlocks(ctx context.Context, layout homepage.Layout, owner cart.Owner, preview bool) ([]HomeBlock, error) {
	now := date.Now(ctx).Unix()
	locale := shoplocale.Current(ctx)
	primary := shoplocale.For(ctx).Primary
	out := []HomeBlock{}
	var slides []storecontent.Slide
	var urls []string
	var ids []int64
	selections := map[int][]int64{}
	for i, s := range layout {
		if s.Hidden || !preview && !s.Visible(now) {
			continue
		}
		b := HomeBlock{Kind: s.Kind, Copy: s.Copy.For(locale, primary, s.Fallback), Device: s.Device, Tone: s.Tone, Layout: s.Layout, Columns: s.Columns, Position: i}
		var err error
		switch s.Kind {
		case "banners":
			if slides == nil {
				slides, err = storecontent.PublicBanners(ctx, locale, catalog.PublicProducts)
			}
			if len(s.Banners) == 0 {
				b.Banners = slides
			} else {
				for _, id := range s.Banners {
					for _, slide := range slides {
						if slide.ID == id {
							b.Banners = append(b.Banners, slide)
						}
					}
				}
			}
		case "products":
			selections[i], err = homeProducts(ctx, s, locale)
			ids = append(ids, selections[i]...)
		case "categories", "brands":
			b.Tiles, err = homeLinks(ctx, s, locale)
		case "columns", "faq":
			for _, tile := range s.Tiles {
				content := tile.Copy.For(locale, primary, s.Fallback)
				if tile.Image == 0 && !content.HasContent() {
					continue
				}
				b.Tiles = append(b.Tiles, HomeTile{Copy: content, Image: homeImage(tile.Image, preview), Mobile: homeImage(tile.Mobile, preview)})
			}
			if len(b.Tiles) != 2 {
				b.Layout = ""
			}
		}
		if err != nil {
			return nil, err
		}
		for _, tile := range b.Tiles {
			if tile.Mobile != "" {
				urls = append(urls, tile.Mobile)
			}
			if tile.Image != "" {
				urls = append(urls, tile.Image)
			}
		}
		out = append(out, b)
	}
	// Products shared between sections need the same colour, stock and price calculation only once.
	cards := map[int64]Card{}
	if len(ids) > 0 {
		group, err := owner.QuantitySchedule(ctx)
		if err != nil {
			return nil, err
		}
		rows, err := Cards(ctx, catalog.PublicProducts.WhereIn("id", ids)).Get[Card](ctx)
		if err != nil {
			return nil, err
		}
		if err = PrepareCards(ctx, rows, "", group.Tiers); err != nil {
			return nil, err
		}
		for _, row := range rows {
			cards[row.ID] = row
		}
	}
	photos, err := media.Presentations(ctx, urls)
	if err != nil {
		return nil, err
	}
	for i := range out {
		b := &out[i]
		for _, id := range selections[b.Position] {
			if card, ok := cards[id]; ok {
				b.Cards = append(b.Cards, card)
			}
		}
		for j, tile := range b.Tiles {
			if p, ok := photos[tile.Mobile]; ok {
				b.Tiles[j].MobilePhoto = &p
			}
			if p, ok := photos[tile.Image]; ok {
				b.Tiles[j].Photo = &p
			}
		}
	}
	if !preview {
		out = slices.DeleteFunc(out, func(b HomeBlock) bool {
			if b.Kind == "columns" && b.Copy.HasContent() {
				return false
			}
			return b.Kind != "divider" && len(b.Tiles)+len(b.Cards)+len(b.Banners) == 0
		})
	}
	return out, nil
}

func homeImage(id int64, preview bool) string {
	if id == 0 {
		return ""
	}
	if preview {
		return fmt.Sprintf("/admin/media/files/%d/preview?original=1", id)
	}
	return fmt.Sprintf("/catalog-media/%d/original", id)
}

func homeProducts(ctx context.Context, s homepage.Section, locale string) ([]int64, error) {
	q := catalog.PublicProducts
	if len(s.Categories) > 0 {
		q = q.WhereRaw(`catalog_products.id IN (
 WITH RECURSIVE tree AS (
 SELECT id FROM catalog_categories WHERE active AND id=ANY(?::bigint[])
 UNION SELECT c.id FROM catalog_categories c JOIN tree t ON t.id=c.parent_id
 )
 SELECT pc.product_id FROM catalog_product_categories pc JOIN tree t ON t.id=pc.category_id
 JOIN catalog_categories c ON c.id=t.id AND c.active)`, homepage.IDs(s.Categories))
	}
	if len(s.Brands) > 0 {
		q = q.WhereIn("brand_id", catalog.ActiveBrands.WhereIn("id", homepage.IDs(s.Brands)).Select("id"))
	}
	if s.Available {
		q = q.WhereRaw(catalog.AvailabilityExpression)
	}
	if s.MaxPrice > 0 {
		q = q.WhereRaw(cardBasePrice+" <= ?", s.MaxPrice)
	}
	switch s.Source {
	case "manual":
		if len(s.Products) == 0 {
			return nil, nil
		}
		ids := homepage.IDs(s.Products)
		q = q.WhereIn("id", ids).OrderByRaw("array_position(?::bigint[],id)", ids)
	case "new":
		q = q.OrderByDesc("created_at").OrderByDesc("id")
	case "promotions":
		q = catalog.CurrentPromotions(ctx, q)
	case "best":
		q = q.WhereEq("best_seller", true)
	}
	if s.Source != "new" {
		q = q.OrderBy("sort_order").OrderByRaw("lower(" + ProductName(locale) + ")").OrderBy("id")
	}
	return q.Limit(s.Limit).Pluck[int64](ctx, "id")
}

func homeLinks(ctx context.Context, s homepage.Section, locale string) ([]HomeTile, error) {
	type link struct {
		Name, Slug string
		Image      *string
	}
	var rows []link
	var err error
	prefix := "/catalog/"
	if s.Kind == "categories" {
		q := catalog.ActiveCategories
		if len(s.Categories) > 0 {
			ids := homepage.IDs(s.Categories)
			q = q.WhereIn("id", ids).OrderByRaw("array_position(?::bigint[],id)", ids)
		} else {
			q = q.WhereNull("parent_id")
		}
		image := catalog.PublicProducts.SelectRaw(catalog.ProductImageColumn).WhereRaw("(media_id IS NOT NULL OR COALESCE(image_key,'')<>'')").
			WhereRaw(`catalog_products.id IN (
   WITH RECURSIVE tree AS (
    SELECT catalog_categories.id
    UNION SELECT c.id FROM catalog_categories c JOIN tree t ON t.id=c.parent_id WHERE c.active
   )
   SELECT pc.product_id FROM catalog_product_categories pc JOIN tree t ON t.id=pc.category_id
  )`).OrderByRaw(`EXISTS(SELECT 1 FROM catalog_product_categories pc WHERE pc.product_id=catalog_products.id AND pc.category_id=catalog_categories.id) DESC`).OrderBy("id").Limit(1)
		rows, err = q.Select("slug").SelectRaw(catalog.CategoryName(locale)+" AS name").SelectSub(image, "image").OrderBy("sort_order").OrderBy("id").Limit(s.Limit).Get[link](ctx)
	} else {
		prefix = "/brands/"
		q := catalog.ActiveBrands
		if len(s.Brands) > 0 {
			ids := homepage.IDs(s.Brands)
			q = q.WhereIn("id", ids).OrderByRaw("array_position(?::bigint[],id)", ids)
		}
		rows, err = q.Select("slug").SelectRaw(catalog.BrandName(locale) + " AS name, COALESCE('/catalog-media/' || logo_media_id || '/thumbnail',logo_key,'') AS image").
			OrderByRaw("lower(" + catalog.BrandName(locale) + ")").OrderBy("id").Limit(s.Limit).Get[link](ctx)
	}
	result := []HomeTile{}
	for _, row := range rows {
		tile := HomeTile{Copy: homepage.Copy{Title: row.Name, Href: prefix + row.Slug, Alt: row.Name}}
		if row.Image != nil {
			tile.Image = *row.Image
		}
		result = append(result, tile)
	}
	return result, err
}
