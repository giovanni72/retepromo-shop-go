package homepage

import (
	"context"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/lang"

	"app/support/catalog"
)

func referenceID(key string) int64 {
	if !strings.HasPrefix(key, "@") {
		return 0
	}
	id, err := strconv.ParseInt(key[1:], 10, 64)
	if err != nil || id < 1 || key != "@"+strconv.FormatInt(id, 10) {
		return 0
	}
	return id
}

func validReference(key string) bool {
	return referenceID(key) > 0 || catalog.ValidSlug(strings.TrimPrefix(key, "!"))
}

// A missing reference must never turn a filtered section into "all products".
func IDs(keys []string) []int64 {
	ids := make([]int64, len(keys))
	for i, key := range keys {
		ids[i] = referenceID(key)
	}
	return ids
}

type catalogItem struct {
	ID         int64
	Slug, Name string
}

// Bind converts slug-based imports into local IDs, or exports the corresponding
// current slugs for a central template. Never rebind a missing local ID by name.
func (l Layout) Bind(ctx context.Context, export bool) error {
	for i := range l {
		l[i].Names = nil
	}
	for _, source := range []struct {
		kind  string
		query *db.Query
		keys  func(*Section) []string
	}{
		{"products", catalog.PublicProducts, func(s *Section) []string { return s.Products }},
		{"catalog", catalog.ActiveCategories, func(s *Section) []string { return s.Categories }},
		{"brands", catalog.ActiveBrands, func(s *Section) []string { return s.Brands }},
	} {
		var slugs []string
		var ids []int64
		for i := range l {
			for _, key := range source.keys(&l[i]) {
				if id := referenceID(key); id > 0 {
					ids = append(ids, id)
				} else if catalog.ValidSlug(key) {
					slugs = append(slugs, key)
				}
			}
		}
		byID := map[int64]catalogItem{}
		bySlug := map[string]catalogItem{}
		if len(ids)+len(slugs) > 0 {
			rows, err := source.query.Select("id", "slug", "name").WhereRaw("(id=ANY(?::bigint[]) OR slug=ANY(?::text[]) OR id IN (SELECT target FROM store_slug_history WHERE kind=? AND slug=ANY(?::text[])))", ids, slugs, source.kind, slugs).Get[catalogItem](ctx)
			if err != nil {
				return err
			}
			for _, row := range rows {
				byID[row.ID] = row
				bySlug[row.Slug] = row
			}
			if len(slugs) > 0 {
				old, err := db.Table("store_slug_history").SelectRaw("target AS id,slug").WhereEq("kind", source.kind).WhereIn("slug", slugs).Get[catalogItem](ctx)
				if err != nil {
					return err
				}
				for _, alias := range old {
					if current, ok := byID[alias.ID]; ok {
						bySlug[alias.Slug] = current
					}
				}
			}
		}
		for i := range l {
			s := &l[i]
			keys := source.keys(s)
			for j, key := range keys {
				row, ok := byID[referenceID(key)]
				if catalog.ValidSlug(key) {
					row, ok = bySlug[key]
				}
				if export {
					if !ok {
						return catalog.Invalid("sections", lang.Get(ctx, "Remove unavailable items before sharing a template."))
					}
					keys[j] = row.Slug
				} else if ok {
					keys[j] = "@" + strconv.FormatInt(row.ID, 10)
					if source.kind == "products" {
						if s.Names == nil {
							s.Names = map[string]string{}
						}
						s.Names[keys[j]] = row.Name
					}
				} else if catalog.ValidSlug(key) {
					keys[j] = "!" + key
				}
			}
		}
	}
	return nil
}
