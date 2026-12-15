package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"app/internal/releasefeed"
	"app/internal/shopmodules"
)

var version = "1.1.0"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 1 || !releasefeed.ValidVersion(version) {
		return errors.New("argomenti o versione del modulo Catalogo centrale non validi")
	}
	descriptor := shopmodules.Descriptor{
		ID: shopmodules.CentralCatalog, Version: version, Protocol: shopmodules.Protocol, Capability: shopmodules.CatalogImport,
	}
	switch args[0] {
	case "--describe-module":
		return json.NewEncoder(os.Stdout).Encode(descriptor)
	case "serve":
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		return shopmodules.ServeCentral(ctx, os.Getenv(shopmodules.SocketEnv), os.Getenv(shopmodules.TokenEnv), descriptor, prices)
	default:
		return errors.New("comando del modulo Catalogo centrale sconosciuto")
	}
}

func prices(input shopmodules.Pricing) ([]int64, error) {
	if input.Markup < -100 || input.Markup > 1000 || len(input.Cents) < 1 || len(input.Cents) > 2001 {
		return nil, shopmodules.ErrCentral
	}
	out := make([]int64, len(input.Cents))
	for i, value := range input.Cents {
		if value < 0 || value > 999999999999 {
			return nil, shopmodules.ErrCentral
		}
		out[i] = (value*int64(100+input.Markup) + 50) / 100
		if out[i] > 999999999999 {
			return nil, shopmodules.ErrCentral
		}
	}
	return out, nil
}
