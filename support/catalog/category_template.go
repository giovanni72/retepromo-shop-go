package catalog

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/db"
)

type TemplateCategory struct {
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Parent   string `json:"parent"`
	Position int    `json:"position"`
}

func CentralCategories(ctx context.Context) ([]TemplateCategory, error) {
	return db.Select[TemplateCategory](ctx, `WITH RECURSIVE tree AS (
 SELECT id,slug,name,''::text AS parent,sort_order AS position,0 AS depth
 FROM catalog_categories WHERE active AND parent_id IS NULL
 UNION ALL
 SELECT c.id,c.slug,c.name,p.slug::text,c.sort_order,p.depth+1
 FROM catalog_categories c JOIN tree p ON p.id=c.parent_id WHERE c.active
 ) SELECT slug,name,parent,position FROM tree ORDER BY depth,position,slug`)
}

type CopyResult struct {
	Added    int `json:"added"`
	Existing int `json:"existing"`
	Skipped  int `json:"skipped"`
}

// CopyCategories runs in the caller's transaction. Never attach descendants to a moved or renamed local branch.
func CopyCategories(ctx context.Context, nodes []TemplateCategory) (CopyResult, error) {
	var result CopyResult
	if err := LockCategoryTree(ctx); err != nil {
		return result, err
	}
	type localCategory struct {
		Active bool   `json:"active"`
		ID     int64  `json:"id"`
		Parent int64  `json:"parent"`
		Name   string `json:"name"`
		Slug   string `json:"slug"`
	}
	table := db.Table("catalog_categories")
	rows, err := table.SelectRaw("id,coalesce(parent_id,0) as parent,name,slug,active").Get[localCategory](ctx)
	if err != nil {
		return result, err
	}
	type path struct {
		parent int64
		name   string
	}
	bySlug := map[string]localCategory{}
	paths := map[path]bool{}
	for _, row := range rows {
		bySlug[row.Slug] = row
		paths[path{row.Parent, strings.ToLower(strings.TrimSpace(row.Name))}] = true
	}
	ids := map[string]int64{"": 0}
	for _, node := range nodes {
		parent, ok := ids[node.Parent]
		if _, duplicate := ids[node.Slug]; !ok || duplicate {
			return result, fmt.Errorf("invalid category template at %s", node.Slug)
		}
		ids[node.Slug] = -1
		if parent < 0 {
			result.Skipped++
			continue
		}
		if row, exists := bySlug[node.Slug]; exists {
			if row.Active && row.Parent == parent && row.Name == node.Name {
				ids[node.Slug] = row.ID
				result.Existing++
			} else {
				result.Skipped++
			}
			continue
		}
		key := path{parent, strings.ToLower(strings.TrimSpace(node.Name))}
		if paths[key] {
			result.Skipped++
			continue
		}
		values := db.Values{"slug": node.Slug, "name": node.Name, "sort_order": node.Position, "active": true}
		if parent != 0 {
			values["parent_id"] = parent
		}
		id, err := table.InsertGetID(ctx, values)
		if err != nil {
			return result, err
		}
		ids[node.Slug] = id
		paths[key] = true
		result.Added++
	}
	return result, nil
}
