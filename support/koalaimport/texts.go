package koalaimport

import (
	"app/internal/koalaprotocol"
	"app/support/adminaccess"
	"app/support/catalog"
	"context"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"reflect"
	"strconv"
	"strings"
)

type TextReport struct {
	Updated int   `json:"updated"`
	Skipped int   `json:"skipped"`
	Cursor  int64 `json:"cursor"`
	More    bool  `json:"more"`
}

func SaveTexts(ctx context.Context, source, locale string, cursor int64, rows []koalaprotocol.ProductText) (TextReport, error) {
	report := TextReport{Cursor: cursor, More: len(rows) == koalaprotocol.PageSize}
	err := db.Transaction(ctx, func(tx context.Context) error {
		if _, err := adminaccess.CheckActor(tx, adminaccess.ProductsImport); err != nil {
			return err
		}
		for _, row := range rows {
			if row.ID <= report.Cursor {
				return koalaprotocol.ErrUnavailable
			}
			report.Cursor = row.ID
			key := strconv.FormatInt(row.ID, 10)
			ids, err := db.Table("catalog_import_receipts").WhereEq("source", source).WhereEq("source_id", key).WhereNotNull("product_id").Pluck[int64](tx, "product_id")
			if err != nil {
				return err
			}
			if len(ids) != 1 || strings.TrimSpace(row.Name) == "" {
				report.Skipped++
				continue
			}
			id := ids[0]
			product, err := catalog.ProductForUpdate(tx, id)
			if err != nil {
				return err
			}
			current, err := db.Table("catalog_products_translations").WhereEq("entity_id", id).WhereEq("locale", locale).Get[catalog.Translation](tx)
			if err != nil {
				return err
			}
			q := db.Table("koala_translation_baselines").WhereEq("product_id", id).WhereEq("locale", locale)
			old, err := q.Get[struct {
				Content  db.JSON[catalog.Translation]
				Source   string
				SourceID string `db:"source_id"`
			}](tx)
			if err != nil {
				return err
			}
			if len(old) != len(current) || len(old) > 0 && (old[0].Source != source || old[0].SourceID != key || !reflect.DeepEqual(old[0].Content.V, current[0])) {
				report.Skipped++
				continue
			}
			value := translation(row.Translation)
			if len(current) > 0 && reflect.DeepEqual(value, current[0]) {
				report.Skipped++
				continue
			}
			if err = catalog.SaveTranslation(tx, id, locale, &value); err != nil {
				return err
			}
			if _, err = db.Exec(tx, `INSERT INTO koala_translation_baselines(product_id,locale,source,source_id,content) SELECT entity_id,locale,?,?,to_jsonb(t)-'entity_id'-'locale' FROM catalog_products_translations t WHERE entity_id=? AND locale=? ON CONFLICT(product_id,locale) DO UPDATE SET content=EXCLUDED.content`, source, key, id, locale); err != nil {
				return err
			}
			if _, err = db.Table("catalog_products").WhereEq("id", id).Update(tx, db.Values{"revision": product.Revision + 1, "updated_at": date.Now(tx)}); err != nil {
				return err
			}
			report.Updated++
		}
		return nil
	})
	return report, err
}
