package migrations

import (
	"context"
	"go.laravel.com/db"
)

func adminRemo(ctx context.Context) error {
	for _, stmt := range []string{
		`CREATE TABLE admin_remo_settings (singleton boolean PRIMARY KEY CHECK(singleton), enabled boolean NOT NULL DEFAULT true, model text NOT NULL DEFAULT '')`,
		`INSERT INTO admin_remo_settings(singleton) VALUES(true)`,
		`CREATE TABLE admin_remo_messages (id bigserial PRIMARY KEY, user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE, thread text NOT NULL, question text NOT NULL, answer text NOT NULL, filters text NOT NULL, created_at timestamptz NOT NULL DEFAULT now())`,
		`CREATE INDEX admin_remo_history ON admin_remo_messages(user_id,id DESC)`,
	} {
		if _, err := db.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
