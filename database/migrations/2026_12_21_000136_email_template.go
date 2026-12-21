package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func emailTemplate(ctx context.Context) error {
	if err := schema.Create(ctx, "store_email_template", func(t *schema.Blueprint) {
		t.ID()
		t.Check("store_email_template_singleton", "id = 1")
		t.BigInteger("revision").Default(0)
		t.ForeignID("logo_media_id").Nullable().References("media_files", "id").RestrictOnDelete()
		t.JSONB("design")
	}); err != nil {
		return err
	}
	if err := db.Table("store_email_template").Insert(ctx, db.Values{"id": 1, "design": db.NewJSON(struct{}{})}); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `CREATE TRIGGER operation_event AFTER INSERT OR UPDATE OR DELETE ON store_email_template
 FOR EACH ROW EXECUTE FUNCTION record_operation_event('settings','id')`)
	return err
}
