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

var version = "1.0.0"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 1 || !releasefeed.ValidVersion(version) {
		return errors.New("argomenti o versione del modulo Suppliers non validi")
	}
	descriptor := shopmodules.Descriptor{
		ID: shopmodules.Suppliers, Version: version, Protocol: shopmodules.Protocol, Capability: shopmodules.CatalogSource,
	}
	switch args[0] {
	case "--describe-module":
		return json.NewEncoder(os.Stdout).Encode(descriptor)
	case "serve":
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		return shopmodules.ServeSuppliers(ctx, os.Getenv(shopmodules.SocketEnv), os.Getenv(shopmodules.TokenEnv), descriptor)
	default:
		return errors.New("comando del modulo Suppliers sconosciuto")
	}
}
