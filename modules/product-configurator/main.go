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

//go:embed all:assets ui/print-positions/*
var assets embed.FS
var version = "4.0.0"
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
	extra := map[string][]byte{}
	if pilotOnly != "true" {
		contract.Assets = map[string]string{}
		entries, err := assets.ReadDir("ui/print-positions")
		if err != nil {
			return err
		}
		for _, name := range []string{"admin.js", "admin.css"} {
			data, err := assets.ReadFile("assets/" + name)
			if err != nil {
				return err
			}
			extra[name] = data
		}
		for _, entry := range entries {
			data, err := assets.ReadFile("ui/print-positions/" + entry.Name())
			if err != nil {
				return err
			}
			extra[entry.Name()] = data
		}
		for name, data := range extra {
			contract.Assets[name] = shopmodules.Digest(data)
		}
		contract.Rules = p.Version
		contract.UI = 3
	}
	switch os.Args[1] {
	case "--describe-extension":
		return json.NewEncoder(os.Stdout).Encode(contract)
	case "serve":
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		return shopmodules.ServeConfigurator(ctx, os.Getenv(shopmodules.SocketEnv), os.Getenv(shopmodules.TokenEnv), os.Getenv(shopmodules.DigestEnv), contract, js, css, extra, rules.Evaluate)
	default:
		return errors.New("comando del configuratore non valido")
	}
}
