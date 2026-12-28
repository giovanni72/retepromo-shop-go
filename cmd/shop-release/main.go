package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"app/internal/buildidentity"
	"app/internal/releasecontrol"
	"app/internal/releasefeed"
	"app/internal/supervisorbundle"
)

const usage = `Uso:
  shop-release pack --version VERSION --app FILE --recovery FILE --key PRIVATE.pem --output FILE [--project DIR]
  shop-release verify --archive FILE --key PUBLIC.pem
  shop-release verify --directory DIR --key PUBLIC.pem
  shop-release stage --archive FILE --key PUBLIC.pem --releases DIR [--feed FILE --channel stable]
  shop-release feed --sequence N --bundle FILE [--bundle FILE] --key PRIVATE.pem --output FILE [--channel stable]
  shop-release verify-feed --feed FILE --key PUBLIC.pem [--channel stable]
  shop-release adopt|activate|confirm-activation --root DIR --candidate DIR --env FILE --key PUBLIC.pem --feed FILE --expect SHA256 [--channel stable] [--timeout 1h]
  shop-release check-backup --env FILE
  shop-release deployment-status|cancel-activation --root DIR
  shop-release first-install --root DIR --supervisor-root DIR --env FILE --archive FILE --feed FILE --expect SHA256 --key PUBLIC.pem --engine FILE --engine-expect SHA256 --engine-key PUBLIC.pem --launcher FILE [--apply]
  shop-release proxy-config --root DIR --env FILE --output DIR
  shop-release proxy-open|proxy-close --root DIR --env FILE
  shop-release supervisor-info
  shop-release supervise --root DIR --env FILE --key PUBLIC.pem --feed-url URL --web UNIT --probe URL [--writer UNIT] [--module UNIT] [--managed-module ID=UNIT] [--ssr UNIT] [--channel stable]`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 1 && args[0] == "supervisor-info" {
		identity, err := buildidentity.Current()
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(supervisorbundle.SelfCheck{Protocol: supervisorbundle.Protocol, Running: identity})
	}
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println(usage)
		return nil
	}
	if len(args) == 0 {
		return errors.New(usage)
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.Usage = func() { fmt.Fprintln(flags.Output(), usage) }
	keyPath := flags.String("key", "", "Chiave Ed25519 PEM")
	switch args[0] {
	case "check-backup":
		env := flags.String("env", "", "Configurazione privata del servizio")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		spec, err := readDeploymentEnv(*env)
		if err != nil {
			return err
		}
		return spec.checkBackup(context.Background(), spec.values[releasecontrol.RootEnv])
	case "first-install":
		return firstInstallCommand(args[1:], flags, keyPath)
	case "install-guard":
		return installGuardCommand(args[1:], flags)
	case "proxy-config", "proxy-open", "proxy-close":
		return proxyCommand(args[0], args[1:], flags)
	case "supervise":
		return superviseCommand(args[1:], flags, keyPath)
	case "adopt", "activate", "confirm-activation", "deployment-status", "cancel-activation":
		return deploymentCommand(args[0], args[1:], flags, keyPath)
	case "feed", "verify-feed":
		return distributionCommand(args[0], args[1:], flags, keyPath)
	case "pack":
		version := flags.String("version", "", "Versione del pacchetto")
		app := flags.String("app", "", "Binario del negozio")
		recovery := flags.String("recovery", "", "Binario del ripristino")
		output := flags.String("output", "", "Nuovo archivio .tar.gz")
		project := flags.String("project", ".", "Radice del progetto con gli asset compilati")
		if err := flags.Parse(args[1:]); err != nil {
			return help(err)
		}
		if flags.NArg() != 0 || !releasefeed.ValidVersion(*version) || !strings.HasSuffix(*output, ".tar.gz") || *keyPath == "" || *app == "" || *recovery == "" {
			return errors.New(usage)
		}
		key, err := releasefeed.ReadPrivateKey(*keyPath)
		if err != nil {
			return err
		}
		info, err := pack(*project, *app, *recovery, *output, *version, key)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(info)
	case "verify", "stage":
		archive := flags.String("archive", "", "Archivio firmato della release")
		var releases, directory, feed, channel string
		if args[0] == "stage" {
			flags.StringVar(&releases, "releases", "", "Directory riservata alle release")
			flags.StringVar(&feed, "feed", "", "Distribuzione firmata a cui vincolare il pacchetto")
			flags.StringVar(&channel, "channel", releasefeed.Stable, "Canale attendibile")
		} else {
			flags.StringVar(&directory, "directory", "", "Release già estratta")
		}
		if err := flags.Parse(args[1:]); err != nil {
			return help(err)
		}
		if flags.NArg() != 0 || *keyPath == "" || (*archive == "") == (directory == "") || (args[0] == "stage" && releases == "") {
			return errors.New(usage)
		}
		key, err := releasefeed.ReadPublicKey(*keyPath)
		if err != nil {
			return err
		}
		if args[0] == "stage" {
			var expected *releasefeed.Verified
			if feed != "" {
				approved, err := loadFeed(feed, channel, key)
				if err != nil {
					return err
				}
				expected = &approved
			}
			return stageRelease(*archive, releases, key, expected)
		}
		var info verification
		if directory == "" {
			info, err = verifyArchive(*archive, key, "")
		} else {
			info, err = verifyDirectory(directory, key)
		}
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(info)
	default:
		return errors.New(usage)
	}
}

func help(err error) error {
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	return err
}
