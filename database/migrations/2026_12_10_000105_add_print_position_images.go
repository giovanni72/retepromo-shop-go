package migrations

import (
	"context"
	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func addPrintPositionImages(ctx context.Context) error {
	if err := schema.Alter(ctx, "print_positions", func(t *schema.Blueprint) { t.String("image").Length(2048).Default("") }); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `UPDATE print_positions SET image=code WHERE code IN ('001','002','003','004','005','006','007','008','010','011')`)
	return err
}
