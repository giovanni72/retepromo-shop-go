package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createMediaLibrary(ctx context.Context) error {
	if err := schema.Create(ctx, "media_folders", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("parent_id").Nullable().References("media_folders", "id").RestrictOnDelete()
		table.String("name").Length(120)
		table.Index("parent_id")
	}); err != nil {
		return err
	}
	if err := db.Table("media_folders").Insert(ctx, db.Values{"name": "Libreria"}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "media_files", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("folder_id").References("media_folders", "id").RestrictOnDelete()
		table.String("name").Length(180)
		table.String("storage_key").Length(80).Unique()
		table.String("content_type").Length(40)
		table.Integer("width")
		table.Integer("height")
		table.BigInteger("byte_size")
		table.Timestamp("created_at")
		table.Timestamp("trashed_at").Nullable()
		table.Boolean("purging").Default(false)
		table.Index("folder_id", "trashed_at", "id")
		table.Check("media_files_purging_trashed", "NOT purging OR trashed_at IS NOT NULL")
	}); err != nil {
		return err
	}
	_, err := db.Exec(ctx, "CREATE UNIQUE INDEX media_folders_sibling_name ON media_folders (parent_id, lower(name))")
	return err
}
