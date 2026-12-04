package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createStoreIdentity(ctx context.Context) error {
	if err := schema.Create(ctx, "store_identity", func(t *schema.Blueprint) {
		t.ID()
		t.String("name").Length(80).Default("")
		t.String("legal_name").Length(160).Default("")
		t.String("contact_email").Length(254).Default("")
		t.String("phone").Length(40).Default("")
		t.String("address").Length(160).Default("")
		t.String("postal_code").Length(20).Default("")
		t.String("city").Length(80).Default("")
		t.String("region").Length(80).Default("")
		t.String("country").Length(2).Default("")
		t.ForeignID("logo_media_id").Nullable().References("media_files", "id").RestrictOnDelete()
		t.ForeignID("favicon_media_id").Nullable().References("media_files", "id").RestrictOnDelete()
		t.BigInteger("revision").Default(0)
		t.Check("store_identity_singleton", "id = 1")
	}); err != nil {
		return err
	}
	return db.Table("store_identity").Insert(ctx, db.Values{"id": 1})
}
