package commands

import (
	"context"
	"errors"
	"strings"

	"go.laravel.com/console"
	"go.laravel.com/hash"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"

	"app/support/adminsetup"
)

type CreateAdmin struct{}

func (*CreateAdmin) Name() string        { return "admin:create" }
func (*CreateAdmin) Description() string { return "Crea un utente amministratore" }

func (*CreateAdmin) Run(ctx context.Context, c *console.Console) error {
	name, err := c.Ask(ctx, "Nome", console.Required())
	if err != nil {
		return err
	}
	email, err := c.Ask(ctx, "Email", console.Required())
	if err != nil {
		return err
	}
	password, err := c.Secret(ctx, "Password (almeno 12 caratteri)", console.Required())
	if err != nil {
		return err
	}
	confirmation, err := c.Secret(ctx, "Conferma password", console.Required())
	if err != nil {
		return err
	}
	if password != confirmation {
		return errors.New("le password non coincidono")
	}

	input := struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}{strings.TrimSpace(name), strings.ToLower(strings.TrimSpace(email)), password}
	invalid, err := validation.Validate(ctx, &input,
		rule.Field(&input.Name, rule.Required, rule.Max(255)),
		rule.Field(&input.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&input.Password, rule.Required, rule.Min(12), hash.Password),
	)
	if err != nil {
		return err
	}
	for _, messages := range invalid.All() {
		return errors.New(messages[0])
	}

	if err := adminsetup.CreateOwnerFromConsole(ctx, adminsetup.Owner{
		Name: input.Name, Email: input.Email, Password: input.Password,
	}); err != nil {
		return err
	}

	c.Success("Amministratore creato.")
	return nil
}
