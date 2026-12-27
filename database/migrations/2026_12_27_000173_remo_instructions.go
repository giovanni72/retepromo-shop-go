package migrations

import (
	"context"
	"go.laravel.com/db"
)

func remoInstructions(ctx context.Context) error {
	_, err := db.Exec(ctx, `CREATE TABLE admin_remo_instructions (
 id bigserial PRIMARY KEY,
 section text NOT NULL CHECK(section IN ('general','printing','categories')),
 document text NOT NULL,
 author text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
 )`)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `CREATE INDEX admin_remo_section_history ON admin_remo_instructions(section,id DESC)`)
	return err
}
