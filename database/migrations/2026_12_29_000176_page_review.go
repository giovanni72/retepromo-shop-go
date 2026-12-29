package migrations

import (
	"context"

	"go.laravel.com/db"

	"app/support/storecontent"
)

func pageReview(ctx context.Context) error {
	if _, err := db.Exec(ctx, "ALTER TABLE store_pages ADD COLUMN review_data jsonb NOT NULL DEFAULT '{}'"); err != nil {
		return err
	}
	pages, err := db.Table("store_pages").Select("id", "template_kind", "template_version").
		WhereRaw("template_kind <> '' OR id IN (SELECT page_id FROM store_page_roles)").Get[storecontent.Page](ctx)
	if err != nil || len(pages) == 0 {
		return err
	}
	store, err := storecontent.LoadIdentity(ctx)
	if err != nil {
		return err
	}
	data, err := storecontent.CurrentData(ctx, store)
	if err != nil {
		return err
	}
	for _, p := range pages {
		if _, err := db.Table("store_pages").WhereEq("id", p.ID).Update(ctx, db.Values{"review_data": db.NewJSON(p.InitialData(data))}); err != nil {
			return err
		}
	}
	return nil
}
