package commands

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"

	"app/models"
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

	hashed, err := hash.Make(ctx, password)
	if err != nil {
		return fmt.Errorf("generazione hash della password: %w", err)
	}

	user := models.User{Name: input.Name, Email: input.Email, Password: hashed, IsAdmin: true}
	if err := model.Create(ctx, &user); db.IsUniqueViolation(err) {
		return errors.New("esiste già un utente con questo indirizzo email")
	} else if err != nil {
		return fmt.Errorf("creazione amministratore: %w", err)
	}

	c.Success("Amministratore creato.")
	return nil
}
