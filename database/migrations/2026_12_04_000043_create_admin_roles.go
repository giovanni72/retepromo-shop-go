package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createAdminRoles(ctx context.Context) error {
	if err := schema.Create(ctx, "admin_roles", func(t *schema.Blueprint) {
		t.ID()
		t.String("name").Length(100)
		t.JSONB("permissions")
		t.BigInteger("revision").Default(0)
		t.Check("admin_roles_permissions_array", "jsonb_typeof(permissions) = 'array'")
	}); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, "CREATE UNIQUE INDEX admin_roles_name ON admin_roles (lower(name))"); err != nil {
		return err
	}
	roles := db.Table("admin_roles")
	owner, err := roles.InsertGetID(ctx, db.Values{"name": "Proprietario", "permissions": db.NewJSON([]string{})})
	if err != nil {
		return err
	}
	if err := roles.Insert(ctx, db.Values{"name": "Lettore", "permissions": db.NewJSON([]string{"overview.read", "settings.read", "media.read"})}); err != nil {
		return err
	}
	if err := schema.Alter(ctx, "users", func(t *schema.Blueprint) {
		t.ForeignID("admin_role_id").Nullable().References("admin_roles", "id").RestrictOnDelete()
		t.Boolean("admin_active").Default(true)
		t.BigInteger("admin_access_version").Default(0)
		t.Index("admin_role_id")
	}); err != nil {
		return err
	}
	if _, err := db.Table("users").WhereEq("is_admin", true).Update(ctx, db.Values{"admin_role_id": owner}); err != nil {
		return err
	}
	return schema.Alter(ctx, "users", func(t *schema.Blueprint) {
		t.Check("users_admin_role_required", "is_admin = (admin_role_id IS NOT NULL)")
	})
}
