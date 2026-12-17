package commands

import (
	"context"
	"flag"

	"go.laravel.com/console"

	"app/support/media"
)

type AcquireMedia struct {
	directory string
	dryRun    bool
}

func (*AcquireMedia) Name() string { return "media:acquire" }
func (*AcquireMedia) Isolation([]string) console.Isolation {
	return console.Isolation{Always: true}
}

func (*AcquireMedia) Description() string {
	return "Acquisisce immagini e documenti dalla cartella library dello storage"
}

func (cmd *AcquireMedia) Flags(flags *flag.FlagSet) {
	flags.StringVar(&cmd.directory, "directory", ".", "Cartella da acquisire, relativa a library")
	flags.BoolVar(&cmd.dryRun, "dry-run", false, "Analizza i file senza scrivere")
}

func (cmd *AcquireMedia) Run(ctx context.Context, c *console.Console) error {
	report, err := media.Acquire(ctx, cmd.directory, cmd.dryRun)
	if cmd.dryRun {
		c.Linef("Da acquisire: %d", report.Acquired)
	} else {
		c.Linef("Acquisiti: %d", report.Acquired)
	}
	c.Linef("Già acquisiti: %d", report.Existing)
	c.Linef("Scartati: %d", report.Rejected)
	return err
}
