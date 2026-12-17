package commands

import (
	"context"
	"errors"
	"flag"

	"go.laravel.com/console"

	"app/support/media"
)

type BuildResponsiveMedia struct {
	file int64
}

func (*BuildResponsiveMedia) Name() string { return "media:build-responsive" }
func (*BuildResponsiveMedia) Isolation([]string) console.Isolation {
	return console.Isolation{Always: true}
}

func (*BuildResponsiveMedia) Description() string {
	return "Genera le copie responsive mancanti dalle immagini originali"
}

func (cmd *BuildResponsiveMedia) Flags(flags *flag.FlagSet) {
	flags.Int64Var(&cmd.file, "file", 0, "Rigenera le copie di questa singola immagine")
}

func (cmd *BuildResponsiveMedia) Run(ctx context.Context, c *console.Console) error {
	if cmd.file < 0 {
		return errors.New("l’ID del file deve essere positivo")
	}
	count, err := media.BackfillResponsive(ctx, cmd.file)
	c.Linef("Immagini elaborate: %d", count)
	return err
}
