package migrations

import (
	"context"
	"go.laravel.com/db"
)

func translationDrafts(ctx context.Context) error {
	_, err := db.Exec(ctx, `CREATE TABLE translation_drafts (
 actor bigint NOT NULL, locale varchar(12) NOT NULL, area text NOT NULL,
 version bigint GENERATED ALWAYS AS IDENTITY, revision bigint NOT NULL,
 phrases jsonb NOT NULL CHECK(jsonb_typeof(phrases)='object'),
 PRIMARY KEY(actor,locale,area))`)
	return err
}
