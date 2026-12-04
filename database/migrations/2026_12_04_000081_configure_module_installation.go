package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func configureModuleInstallation(ctx context.Context) error {
	return schema.Alter(ctx, "store_identity", func(table *schema.Blueprint) {
		table.String("module_install_mode").Length(5).Default("panel")
		table.BigInteger("module_install_revision").Default(0)
		table.Check("store_module_install_mode", "module_install_mode IN ('panel', 'cli')")
		table.Check("store_module_install_revision", "module_install_revision >= 0")
	})
}
