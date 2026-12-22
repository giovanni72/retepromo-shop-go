package migrations

import (
	"context"
	"go.laravel.com/db"
)

func translationRevisions(ctx context.Context) error {
	_, err := db.Exec(ctx, `CREATE TABLE translation_revisions (
 locale varchar(2) NOT NULL, area text NOT NULL, revision bigint NOT NULL CHECK(revision>0),
 actor bigint NOT NULL, created_at timestamptz NOT NULL DEFAULT current_timestamp,
 phrases jsonb NOT NULL CHECK(jsonb_typeof(phrases)='object'),
 PRIMARY KEY(locale,area,revision))`)
	return err
}
