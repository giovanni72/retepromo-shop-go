//go:build !stripe_embedded

package services

import (
	"go.laravel.com/config"

	"app/support/paymentgateways"
)

func embeddedStripe(*config.Env) paymentgateways.Gateway { return nil }

func CompiledModules() []string { return []string{} }
