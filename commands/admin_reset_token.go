package commands

import (
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"strings"

	"go.laravel.com/console"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"

	"app/support/adminaccess"
)

type AdminResetToken struct{ recoveryFile }

type recoveryFile struct {
	email  string
	output string
}

func (*AdminResetToken) Name() string { return "admin:reset-token" }

func (*AdminResetToken) Description() string {
	return "Scrive in un nuovo file privato un codice monouso di recupero amministrativo"
}

func (cmd *AdminResetToken) Flags(flags *flag.FlagSet) {
	cmd.flags(flags, "Email dell’amministratore")
}

func (cmd *AdminResetToken) Run(ctx context.Context, c *console.Console) error {
	if err := cmd.issue(ctx, adminaccess.IssueRecovery); err != nil {
		return err
	}
	c.Success("Codice scritto nel file richiesto. Usalo su /admin/reset entro 30 minuti.")
	return nil
}

func (options *recoveryFile) flags(flags *flag.FlagSet, emailHelp string) {
	flags.StringVar(&options.email, "email", "", emailHelp)
	flags.StringVar(&options.output, "output", "", "Percorso di un nuovo file privato")
}

func (options *recoveryFile) issue(ctx context.Context, issue func(context.Context, string, func(string) error) error) error {
	input := struct {
		Email string `json:"email"`
	}{strings.ToLower(strings.TrimSpace(options.email))}
	invalid, err := validation.Validate(ctx, &input,
		rule.Field(&input.Email, rule.Required, rule.Email, rule.Max(255)))
	if err != nil {
		return err
	}
	if len(invalid) != 0 {
		return errors.New("indica un indirizzo email valido con --email")
	}
	if strings.TrimSpace(options.output) == "" {
		return errors.New("indica un nuovo file privato con --output")
	}

	var created os.FileInfo
	err = issue(ctx, input.Email, func(code string) error {
		file, err := os.OpenFile(options.output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		created, err = file.Stat()
		if err == nil {
			_, err = io.WriteString(file, code+"\n")
		}
		if err == nil {
			err = file.Sync()
		}
		return errors.Join(err, file.Close())
	})
	if err != nil {
		if current, statErr := os.Lstat(options.output); statErr == nil && created != nil && os.SameFile(created, current) {
			err = errors.Join(err, os.Remove(options.output))
		}
		return err
	}
	return nil
}
