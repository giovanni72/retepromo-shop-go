package commands

import (
	"context"
	"flag"

	"go.laravel.com/console"

	"app/support/customerrecords"
)

type CustomerResetToken struct{ recoveryFile }

func (*CustomerResetToken) Name() string { return "customer:reset-token" }

func (*CustomerResetToken) Description() string {
	return "Scrive in un nuovo file privato un codice monouso di recupero per un cliente"
}

func (cmd *CustomerResetToken) Flags(flags *flag.FlagSet) {
	cmd.flags(flags, "Email del cliente")
}

func (cmd *CustomerResetToken) Run(ctx context.Context, c *console.Console) error {
	if err := cmd.issue(ctx, customerrecords.IssueRecoveryForEmail); err != nil {
		return err
	}
	c.Success("Codice scritto nel file richiesto. Usalo su /account/reset nella lingua del negozio entro 30 minuti.")
	return nil
}
