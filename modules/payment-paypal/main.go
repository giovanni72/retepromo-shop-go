package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"app/internal/releasefeed"
	"app/internal/shopmodules"
	"app/support/paymentgateways/paypal"
)

var version = "1.0.0"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 1 || !releasefeed.ValidVersion(version) {
		return errors.New("argomenti o versione del modulo PayPal non validi")
	}
	descriptor := shopmodules.Descriptor{ID: shopmodules.PayPal, Version: version, Protocol: shopmodules.Protocol, Capability: shopmodules.PaymentGateway}
	if args[0] == "--describe-module" {
		return json.NewEncoder(os.Stdout).Encode(descriptor)
	}
	gateway := paypal.New(os.Getenv("PAYMENT_MODE"), os.Getenv("PAYMENT_MERCHANT_ID"), os.Getenv("PAYMENT_CLIENT_ID"), os.Getenv("PAYMENT_CLIENT_SECRET"), os.Getenv("PAYMENT_WEBHOOK_ID"))
	if gateway == nil {
		return errors.New("configurazione PayPal incompleta")
	}
	policy := shopmodules.Policy{Scope: gateway.Scope(), AmountLimits: paypal.AmountLimits(),
		AllowHTTP: strings.HasSuffix(gateway.Scope(), ":sandbox")}
	if args[0] == "--describe-config" {
		return json.NewEncoder(os.Stdout).Encode(policy)
	}
	if args[0] != "serve" {
		return errors.New("comando del modulo PayPal sconosciuto")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	return shopmodules.ServePayment(ctx, os.Getenv(shopmodules.SocketEnv), os.Getenv(shopmodules.TokenEnv),
		shopmodules.Health{Descriptor: descriptor, Policy: policy}, gateway)
}
