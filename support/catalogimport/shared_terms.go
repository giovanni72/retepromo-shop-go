package catalogimport

import (
	"app/internal/sharedcatalog"
	"app/support/catalog"
	"context"
	"fmt"
	"go.laravel.com/db"
	"strconv"
	"strings"
)

func ImportTerms(ctx context.Context, supplier, kind string, brand int64) error {
	c := sharedcatalog.Reader(ctx)
	invalid := catalog.Invalid("supplier", "Selezione del catalogo centrale non disponibile.")
	if c == nil || supplier == "" {
		return invalid
	}
	if kind == "categories" {
		rows, err := c.Terms(ctx, supplier, kind, 0)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return invalid
		}
		return db.Transaction(ctx, func(ctx context.Context) error { return importTree(ctx, supplier, rows) })
	}
	if (kind != "brands" && kind != "colors") || brand <= 0 {
		return invalid
	}
	brands, err := c.Terms(ctx, supplier, "brands", brand)
	if err != nil {
		return err
	}
	if len(brands) != 1 {
		return invalid
	}
	var colors []catalog.BrandColor
	if kind == "colors" {
		rows, err := c.Terms(ctx, supplier, "colors", brand)
		if err != nil {
			return err
		}
		for _, r := range rows {
			colors = append(colors, catalog.BrandColor{Name: r.Name, Code: r.Code, HexCodes: r.Hex})
		}
		if len(colors) == 0 {
			return invalid
		}
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		owner, err := offerReference(ctx, "catalog_brands", supplier, strconv.FormatInt(brand, 10), brands[0].Name)
		if err != nil || kind == "brands" {
			return err
		}
		if strings.EqualFold(brands[0].Name, "Generico") {
			owner = nil
		}
		_, err = catalog.SaveBrandColors(ctx, owner, colors)
		return err
	})
}

func importTree(ctx context.Context, supplier string, terms []sharedcatalog.Term) error {
	local := map[int64]int64{}
	remaining := len(terms)
	table := db.Table("catalog_categories")
	for depth := 0; depth < 16 && remaining > 0; depth++ {
		for _, t := range terms {
			r := t.Category
			if r == nil || local[t.ID] != 0 {
				continue
			}
			var parent *int64
			if r.ParentID != nil && *r.ParentID != 0 {
				id := local[*r.ParentID]
				if id == 0 {
					continue
				}
				parent = &id
			}
			slug := referenceSlug(supplier, fmt.Sprint("category:", t.ID))
			n, err := table.InsertOrIgnore(ctx, db.Values{"slug": slug, "name": t.Name, "parent_id": parent, "active": r.Active, "sort_order": r.SortOrder, "description": r.Italian.Description})
			if err != nil {
				return err
			}
			id, err := table.WhereEq("slug", slug).Value[int64](ctx, "id")
			if err != nil {
				return err
			}
			if n > 0 && r.English.Name != "" {
				if err = catalog.SaveReferenceEnglish(ctx, "catalog_categories", id, &catalog.ReferenceText{Name: r.English.Name, Description: r.English.Description}); err != nil {
					return err
				}
			}
			local[t.ID] = id
			remaining--
		}
	}
	if remaining > 0 {
		return catalog.Invalid("supplier", "Albero categorie incompleto.")
	}
	return nil
}
