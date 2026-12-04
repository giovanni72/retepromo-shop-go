package commands

import (
	"context"

	"go.laravel.com/console"

	"app/support/checkout"
)

type RegisterPaymentMethods struct{}

func (*RegisterPaymentMethods) Name() string { return "payments:register-methods" }

func (*RegisterPaymentMethods) Description() string {
	return "Registra i metodi dei moduli di pagamento installati"
}

func (*RegisterPaymentMethods) Run(ctx context.Context, c *console.Console) error {
	if err := checkout.RegisterPaymentMethods(ctx); err != nil {
		return err
	}
	c.Line("Metodi dei moduli di pagamento registrati.")
	return nil
}
