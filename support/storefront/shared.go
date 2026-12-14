package storefront

import (
	"context"
	"fmt"
	"strings"

	"app/internal/sharedcatalog"
	"go.laravel.com/db"
)

type link struct {
	Hidden        db.JSON[[]string] `db:"hidden_images"`
	Supplier      string
	ProductID     int64 `db:"product_id"`
	Revision      int64
	OriginalID    int64  `db:"original_id"`
	InheritedName string `db:"inherited_name"`
}

type SharedContent struct {
	SEOTitle, SEODescription, Attributes, Supplier, Related string
	Revision                                                int64
	Published                                               string
	Stock                                                   map[int64]int
	Name, InheritedName, Description, Image, Thumbnail      string
	Gallery                                                 []string
}

func SharedProducts(ctx context.Context, ids []int64, locale string) (map[int64]SharedContent, error) {
	c := sharedcatalog.Reader(ctx)
	if c == nil || len(ids) == 0 {
		return nil, nil
	}
	rows, err := db.Table("shop_offers").WhereEq("enabled", true).WhereEq("retired", false).WhereIn("product_id", ids).Get[link](ctx)
	if err != nil {
		return nil, err
	}
	groups := map[int64][]link{}
	for _, row := range rows {
		groups[row.Revision] = append(groups[row.Revision], row)
	}
	result := map[int64]SharedContent{}
	for rev, links := range groups {
		originals := make([]int64, 0, len(links))
		for _, l := range links {
			originals = append(originals, l.OriginalID)
		}
		batch, err := c.Batch(ctx, rev, originals)
		if err != nil {
			return nil, err
		}
		for _, l := range links {
			item, ok := batch[l.OriginalID]
			if !ok {
				continue
			}
			item.HidePictures(l.Hidden.V)
			p := item.Product
			t := p.Italian
			if locale == "en" || t.Name == "" {
				if p.English.Name != "" {
					t.Name = p.English.Name
				}
				if p.English.Description != "" {
					t.Description = p.English.Description
				}
			}
			image := func(hash string) string {
				if hash == "" {
					return ""
				}
				return fmt.Sprintf("/supplier-media/%d/%s", l.ProductID, hash)
			}
			a := item.Assets[p.Image]
			stock := map[int64]int{0: p.Stock}
			for _, v := range p.Variants {
				if v.Active {
					stock[v.ID] = v.Stock
				}
			}
			content := SharedContent{Published: item.PublishedAt.UTC().Format("2006-01-02 15:04 UTC"), Stock: stock, Name: strings.TrimSpace(t.Name), InheritedName: l.InheritedName, Description: t.Description, Image: image(a.Digest), Thumbnail: image(a.Thumbnail)}
			if e := item.Editorial; e != nil {
				content.SEOTitle, content.SEODescription, content.Attributes = e.SEOTitle, e.SEODescription, e.Attributes
				content.Supplier, content.Related, content.Revision = l.Supplier, e.Related, rev
			}
			for _, name := range p.Gallery {
				if file := image(item.Assets[name].Digest); file != "" {
					content.Gallery = append(content.Gallery, file)
				}
			}
			result[l.ProductID] = content
		}
	}
	return result, nil
}
