package catalogreferences

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/pagination"
)

const categoryTreeSQL = `
WITH RECURSIVE nodes AS (
	SELECT id, parent_id, name, slug, active, sort_order,
		row_number() OVER (PARTITION BY parent_id ORDER BY sort_order, lower(name), id) AS sibling
	FROM catalog_categories
), tree AS (
	SELECT nodes.*, ARRAY[id] AS ancestors, ARRAY[sibling] AS position, ARRAY[name::text] AS names
	FROM nodes WHERE parent_id IS NULL
	UNION ALL
	SELECT child.*, parent.ancestors || child.id, parent.position || child.sibling, parent.names || child.name::text
	FROM tree AS parent JOIN nodes AS child ON child.parent_id = parent.id
)`

func categoryPage(ctx context.Context, filters directoryFilters, page pagination.Page) (*pagination.Paginator[DirectoryRow], error) {
	type countedRow struct {
		DirectoryRow
		Total int `json:"total"`
	}
	rows, err := db.Select[countedRow](ctx, categoryTreeSQL+`,
	matching AS (
		SELECT id, ancestors, position FROM tree
		WHERE (strpos(lower(name), lower(?)) > 0 OR strpos(slug, lower(?)) > 0)
		  AND (? = '' OR active = (? = 'active'))
	), totals AS (
		SELECT count(*) AS total FROM matching
	), hits AS (
		SELECT id, ancestors FROM matching ORDER BY position LIMIT ? OFFSET ?
	), visible AS (
		SELECT DISTINCT unnest(ancestors) AS id FROM hits
	)
	SELECT coalesce(tree.id, 0) AS id, tree.parent_id, coalesce(tree.name, '') AS name,
		coalesce(tree.slug, '') AS slug, coalesce(tree.active, false) AS active,
		coalesce(tree.sort_order, 0) AS sort_order, hits.id IS NULL AS context, totals.total
	FROM totals LEFT JOIN visible ON true LEFT JOIN tree USING (id) LEFT JOIN hits USING (id)
	ORDER BY tree.position`, filters.Search, filters.Search, filters.Status, filters.Status, page.Size, page.Offset())
	if err != nil {
		return nil, err
	}
	items := make([]DirectoryRow, 0, len(rows))
	for _, row := range rows {
		if row.ID > 0 {
			items = append(items, row.DirectoryRow)
		}
	}
	return pagination.New(items, rows[0].Total, page), nil
}

type parentChoice struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func categoryParents(ctx context.Context, id int64) ([]parentChoice, error) {
	return db.Select[parentChoice](ctx, categoryTreeSQL+`
		SELECT id, array_to_string(names, ' / ') AS name
		FROM tree WHERE NOT (? = ANY(ancestors)) ORDER BY position`, id)
}
