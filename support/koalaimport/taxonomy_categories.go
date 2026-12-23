package koalaimport

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"

	"app/support/catalog"
	"app/support/catalogimport"
	"app/support/koalasource"
)

const categoryDepth = 16

var categoryReceipts = db.Table("koala_category_receipts")

type categoryRow struct {
	koalasource.Category
	Name        string
	Description string
	English     *catalog.ReferenceText
}

func orderCategories(source []koalasource.Category) ([]categoryRow, error) {
	rows := make([]categoryRow, 0, len(source))
	parents := make(map[int64]*int64, len(source))
	for _, category := range source {
		if _, present := parents[category.ID]; present {
			return nil, fmt.Errorf("La categoria Koala %d compare più volte", category.ID)
		}
		main := catalog.ReferenceText{Name: plainName(category.Italian.Name), Description: plainName(category.Italian.Description)}
		english := catalog.ReferenceText{Name: plainName(category.English.Name), Description: plainName(category.English.Description)}
		if main.Name == "" {
			main = english
		}
		if category.ID <= 0 || category.SortOrder < 0 || category.SortOrder > catalog.MaxQuantity ||
			utf8.RuneCountInString(category.Italian.Description) > 16000 || utf8.RuneCountInString(category.English.Description) > 16000 ||
			plainName(category.SelectedName) == "" || main.Validate("") != nil ||
			((english.Name != "" || english.Description != "") && english.Validate("") != nil) {
			return nil, fmt.Errorf("La categoria Koala %d contiene campi non validi", category.ID)
		}
		parents[category.ID] = category.ParentID
		row := categoryRow{Category: category, Name: main.Name, Description: main.Description}
		if english.Name != "" {
			row.English = &english
		}
		rows = append(rows, row)
	}
	depths := make(map[int64]int, len(source))
	for _, row := range rows {
		seen := map[int64]bool{}
		for id := new(row.ID); id != nil; {
			if seen[*id] {
				return nil, fmt.Errorf("Un ciclo coinvolge la categoria Koala %d", row.ID)
			}
			seen[*id] = true
			parent, present := parents[*id]
			if !present {
				return nil, fmt.Errorf("La categoria Koala %d dipende dalla categoria mancante %d", row.ID, *id)
			}
			if len(seen) > categoryDepth {
				return nil, fmt.Errorf("La categoria Koala %d supera i %d livelli", row.ID, categoryDepth)
			}
			id = parent
		}
		depths[row.ID] = len(seen)
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i].ID, rows[j].ID
		if depths[a] == depths[b] {
			return a < b
		}
		return depths[a] < depths[b]
	})
	return rows, nil
}

func saveCategories(ctx context.Context, job catalogimport.Job, rows []categoryRow) error {
	if err := catalog.LockCategoryTree(ctx); err != nil {
		return err
	}
	prior, err := categoryReceipts.WhereEq("source", job.Source).Get[struct {
		SourceID   int64 `json:"source_id"`
		CategoryID int64 `json:"category_id"`
	}](ctx)
	if err != nil {
		return err
	}
	local := make(map[int64]int64, len(rows))
	for _, receipt := range prior {
		local[receipt.SourceID] = receipt.CategoryID
	}
	now := date.Now(ctx)
	results := make([]db.Values, 0, len(rows))
	depths := map[int64]int{}
	for _, row := range rows {
		id, state := local[row.ID], "skipped"
		if id == 0 {
			var parent *int64
			depth := 1
			if row.ParentID != nil {
				parent = new(local[*row.ParentID])
				if *parent == 0 {
					return catalog.Invalid("source", fmt.Sprintf(lang.Get(ctx, "The local parent category for Koala entry %d is no longer available."), row.ID))
				}
				parentDepth := depths[*parent]
				if parentDepth == 0 {
					parentDepth, err = localCategoryDepth(ctx, *parent)
					if err != nil {
						return err
					}
					depths[*parent] = parentDepth
				}
				depth = parentDepth + 1
			}
			if depth > categoryDepth {
				return catalog.Invalid("source", fmt.Sprintf(lang.Get(ctx, "Koala category %d would exceed the limit of %d levels in the local hierarchy."), row.ID, categoryDepth))
			}
			id, err = db.Table("catalog_categories").InsertGetID(ctx, db.Values{"name": row.Name, "slug": referenceSlug(job.Source, row.Name, row.ID),
				"description": row.Description, "parent_id": parent, "sort_order": row.SortOrder, "active": row.Active})
			if err != nil {
				if db.IsUniqueViolation(err) {
					return catalog.Invalid("source", fmt.Sprintf(lang.Get(ctx, "The URL of Koala category %d is already in use in the catalogue."), row.ID))
				}
				return err
			}
			if row.English != nil {
				if err := catalog.SaveReferenceEnglish(ctx, "catalog_categories", id, row.English); err != nil {
					return err
				}
			}
			if err := categoryReceipts.Insert(ctx, db.Values{"source": job.Source, "source_id": row.ID, "category_id": id}); err != nil {
				return err
			}
			state, local[row.ID], depths[id] = "imported", id, depth
		}
		results = append(results, db.Values{"job_id": job.ID, "source_id": strconv.FormatInt(row.ID, 10), "name": row.Name,
			"model": "", "state": state, "category_id": id, "processed_at": now})
	}
	if len(results) > 0 {
		return catalogimport.Items.Insert(ctx, results...)
	}
	return nil
}

func localCategoryDepth(ctx context.Context, id int64) (int, error) {
	return db.SelectOne[int](ctx, `WITH RECURSIVE ancestors AS (
		SELECT id,parent_id FROM catalog_categories WHERE id=?
		UNION SELECT p.id,p.parent_id FROM catalog_categories p JOIN ancestors c ON c.parent_id=p.id
	) SELECT count(*) FROM ancestors`, id)
}

func referenceSlug(source, name string, id int64) string {
	return fmt.Sprintf("%s-%s-%d", slug(name), strings.TrimPrefix(source, "k:")[:8], id)
}
