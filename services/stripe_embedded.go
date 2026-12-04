//go:build stripe_embedded

package services

import (
	"go.laravel.com/config"

	"app/support/paymentgateways"
	"app/support/paymentgateways/stripe"
)

func embeddedStripe(env *config.Env) paymentgateways.Gateway {
	gateway := stripe.NewWithElements(env.String("STRIPE_ACCOUNT_ID", ""), env.String("STRIPE_SECRET_KEY", ""),
		env.String("STRIPE_WEBHOOK_SECRET", ""), env.String("STRIPE_PUBLISHABLE_KEY", ""))
	if gateway == nil {
		return nil
	}
	return gateway
}

func CompiledModules() []string { return []string{"stripe"} }
