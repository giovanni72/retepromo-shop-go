package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	p "app/internal/configprotocol"
	"app/internal/releasefeed"
	"app/internal/shopmodules"
	"app/modules/product-configurator/rules"
)

//go:embed all:assets
var assets embed.FS
var version = "3.0.0"
var pilotOnly = "false"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) != 2 || !releasefeed.ValidVersion(version) {
		return errors.New("comando o versione del configuratore non validi")
	}
	descriptor := shopmodules.Descriptor{ID: shopmodules.Configurator, Capability: shopmodules.ProductExtension, Version: version, Protocol: shopmodules.Protocol}
	if os.Args[1] == "--describe-module" {
		return json.NewEncoder(os.Stdout).Encode(descriptor)
	}
	js, err := assets.ReadFile("assets/pilot.js")
	if err != nil {
		return err
	}
	css, err := assets.ReadFile("assets/pilot.css")
	if err != nil {
		return err
	}
	contract := shopmodules.ExtensionContract{Descriptor: descriptor, API: 1, UI: 1, Schema: 1, JS: shopmodules.Digest(js), CSS: shopmodules.Digest(css)}
	if pilotOnly != "true" {
		contract.Rules = p.Version
		contract.UI = 2
	}
	switch os.Args[1] {
	case "--describe-extension":
		return json.NewEncoder(os.Stdout).Encode(contract)
	case "serve":
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		return shopmodules.ServeConfigurator(ctx, os.Getenv(shopmodules.SocketEnv), os.Getenv(shopmodules.TokenEnv), os.Getenv(shopmodules.DigestEnv), contract, js, css, rules.Evaluate)
	default:
		return errors.New("comando del configuratore non valido")
	}
}
