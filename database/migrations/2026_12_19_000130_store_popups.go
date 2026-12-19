package migrations

import (
	"context"
	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func storePopups(ctx context.Context) error {
	if err := schema.Create(ctx, "store_popups", func(t *schema.Blueprint) {
		t.ID()
		t.String("kind").Length(12)
		t.String("title")
		t.String("title_en")
		t.Text("body")
		t.Text("body_en")
		t.Text("href")
		t.Text("targets")
		t.String("tone").Length(16)
		t.ForeignID("media_id").Nullable().References("media_files", "id").RestrictOnDelete()
		t.Integer("priority")
		t.Integer("delay")
		t.String("starts")
		t.String("ends")
		t.Boolean("active")
		t.BigInteger("revision").Default(0)
		t.Index("media_id")
		t.Index("active", "priority", "id")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "store_popup_views", func(t *schema.Blueprint) {
		t.ForeignID("popup_id").References("store_popups", "id").CascadeOnDelete()
		t.BigInteger("revision")
		t.ForeignID("customer_id").References("customers", "id").CascadeOnDelete()
		t.Unique("popup_id", "revision", "customer_id")
		t.Index("customer_id")
	}); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `CREATE TRIGGER operation_event AFTER INSERT OR UPDATE OR DELETE ON store_popups
 FOR EACH ROW EXECUTE FUNCTION record_operation_event('pages','id')`)
	return err
}
