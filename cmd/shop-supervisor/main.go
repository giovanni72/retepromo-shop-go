package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"app/internal/diskatomic"
	"app/internal/releasefeed"
	"app/internal/supervisorbundle"
)

const usage = `Uso:
  shop-supervisor pack --version VERSION --engine FILE --key PRIVATE.pem --output FILE
  shop-supervisor verify --artifact FILE --key PUBLIC.pem
  shop-supervisor status --root DIR --key PUBLIC.pem
  shop-supervisor install --root DIR --config FILE --key PUBLIC.pem --artifact FILE --expect SHA256
  shop-supervisor rollback --root DIR --config FILE --key PUBLIC.pem --expect SHA256
  shop-supervisor run --root DIR --config FILE --key PUBLIC.pem [--reconcile]`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println(usage)
		return nil
	}
	if len(args) == 0 {
		return errors.New(usage)
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.Usage = func() { fmt.Fprintln(flags.Output(), usage) }
	keyPath := flags.String("key", "", "Chiave Ed25519 PEM del supervisore")
	switch args[0] {
	case "pack", "verify":
		return artifactCommand(args[0], args[1:], flags, keyPath)
	case "install", "rollback", "status", "run":
		return installedCommand(args[0], args[1:], flags, keyPath)
	default:
		return errors.New(usage)
	}
}

func artifactCommand(action string, args []string, flags *flag.FlagSet, key *string) error {
	var engine, version, output, file string
	if action == "pack" {
		flags.StringVar(&engine, "engine", "", "Binario Linux shop-release")
		flags.StringVar(&version, "version", "", "Versione del supervisore")
		flags.StringVar(&output, "output", "", "Nuovo file del pacchetto")
	} else {
		flags.StringVar(&file, "artifact", "", "Artefatto firmato")
	}
	if err := flags.Parse(args); err != nil {
		return handleHelp(err)
	}
	if flags.NArg() != 0 || *key == "" {
		return errors.New(usage)
	}
	if action == "pack" {
		if engine == "" || output == "" || !releasefeed.ValidVersion(version) {
			return errors.New(usage)
		}
		return writeArtifact(engine, version, output, *key)
	}
	if file == "" {
		return errors.New(usage)
	}
	public, err := releasefeed.ReadPublicKey(*key)
	if err != nil {
		return err
	}
	input, err := regular(file)
	if err != nil {
		return err
	}
	defer input.Close()
	info, err := supervisorbundle.Verify(input, public, io.Discard)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(info)
}

func installedCommand(action string, args []string, flags *flag.FlagSet, key *string) error {
	root := flags.String("root", "", "Directory dei binari e dello stato del supervisore")
	var configFile, artifact, expected string
	var reconcile bool
	if action != "status" {
		flags.StringVar(&configFile, "config", "", "Configurazione privata del launcher")
	}
	if action == "install" {
		flags.StringVar(&artifact, "artifact", "", "Artefatto firmato")
	}
	if action == "install" || action == "rollback" {
		flags.StringVar(&expected, "expect", "", "SHA-256 del manifest selezionato")
	}
	if action == "run" {
		flags.BoolVar(&reconcile, "reconcile", false, "Riconcilia lo stato dopo un recupero operatore")
	}
	if err := flags.Parse(args); err != nil {
		return handleHelp(err)
	}
	if flags.NArg() != 0 || !filepath.IsAbs(*root) || *key == "" || (action != "status" && !filepath.IsAbs(configFile)) ||
		(action == "install" && artifact == "") || ((action == "install" || action == "rollback") && !releasefeed.ValidDigest(expected)) {
		return errors.New(usage)
	}
	public, err := releasefeed.ReadPublicKey(*key)
	if err != nil {
		return err
	}
	rootPath := filepath.Clean(*root)
	if action == "status" {
		return showState(rootPath, public)
	}
	if runtime.GOOS != "linux" || os.Geteuid() == 0 {
		return errors.New("installazione e avvio del supervisore richiedono Linux e un utente senza privilegi root")
	}
	config, err := loadConfig(rootPath, configFile, public)
	if err != nil {
		return err
	}
	if action == "run" {
		return launch(rootPath, config, public, reconcile)
	}
	return changeEngine(rootPath, config, public, action, artifact, expected)
}

func writeArtifact(engine, version, output, keyPath string) error {
	key, err := releasefeed.ReadPrivateKey(keyPath)
	if err != nil {
		return err
	}
	input, err := regular(engine)
	if err != nil {
		return err
	}
	defer input.Close()
	parent := filepath.Dir(output)
	file, err := os.CreateTemp(parent, ".supervisor-artifact-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = supervisorbundle.Pack(file, input, version, key)
	if err == nil {
		err = file.Sync()
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	if err := diskatomic.RenameNew(file.Name(), output); err != nil {
		return err
	}
	return diskatomic.SyncDir(parent)
}

func regular(path string) (*os.File, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("atteso un file regolare")
	}
	return os.Open(path)
}

func handleHelp(err error) error {
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	return err
}
