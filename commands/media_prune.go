package commands

import (
	"context"
	"flag"

	"go.laravel.com/console"

	"app/support/media"
)

type PruneMedia struct {
	dryRun bool
}

func (*PruneMedia) Name() string { return "media:prune" }
func (*PruneMedia) Isolation([]string) console.Isolation {
	return console.Isolation{Always: true}
}

func (*PruneMedia) Description() string {
	return "Ripulisce i file tecnici non utilizzati da almeno 24 ore"
}

func (cmd *PruneMedia) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&cmd.dryRun, "dry-run", false, "Analizza i residui senza eliminare file")
}

func (cmd *PruneMedia) Run(ctx context.Context, c *console.Console) error {
	report, err := media.Prune(ctx, cmd.dryRun)
	if cmd.dryRun {
		c.Linef("File da eliminare: %d (%d byte)", report.Files, report.Bytes)
	} else {
		c.Linef("File eliminati: %d (%d byte)", report.Files, report.Bytes)
	}
	if report.Busy > 0 {
		c.Linef("Cartelle in uso rimandate: %d", report.Busy)
	}
	return err
}
