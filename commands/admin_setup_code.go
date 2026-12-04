package commands

import (
	"context"

	"go.laravel.com/console"

	"app/support/adminsetup"
)

type AdminSetupCode struct{}

func (*AdminSetupCode) Name() string { return "admin:setup-code" }
func (*AdminSetupCode) Description() string {
	return "Genera il codice per la prima configurazione dal browser"
}

func (*AdminSetupCode) Run(ctx context.Context, c *console.Console) error {
	code, err := adminsetup.IssueCode(ctx)
	if err != nil {
		return err
	}
	c.Info("Apri /setup e usa il codice monouso entro un’ora.")
	c.Line(code)
	return nil
}
