package main

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"app/internal/diskatomic"
	"app/internal/releasefeed"
	"app/internal/shopmodules"
)

const usage = `shop-module pack --id stripe|payment-paypal|koala-import|suppliers|central-catalog|product-configurator|ai-assistant --version VERSION --executable FILE --output FILE [--key PRIVATE.pem]
shop-module verify --artifact FILE [--key PUBLIC.pem]
shop-module install --root DIR --artifact FILE --expect SHA256 [--key PUBLIC.pem]
shop-module init --root DIR
shop-module enable --root DIR --id stripe|payment-paypal --env FILE
shop-module enable --root DIR --id koala-import|suppliers|central-catalog|product-configurator|ai-assistant
shop-module disable --root DIR --id stripe|payment-paypal|koala-import|suppliers|central-catalog|product-configurator|ai-assistant
shop-module status --root DIR
shop-module check-enabled --root DIR --id stripe|payment-paypal|koala-import|suppliers|central-catalog|product-configurator|ai-assistant
shop-module run --root DIR --id stripe|payment-paypal|koala-import|suppliers|central-catalog|product-configurator|ai-assistant [--release-root DIR]`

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
	switch args[0] {
	case "pack", "verify", "install":
		return artifactCommand(args[0], args[1:])
	case "init", "enable", "disable", "status", "check-enabled", "run":
		return installedCommand(args[0], args[1:])
	default:
		return errors.New(usage)
	}
}

func artifactCommand(action string, args []string) error {
	flags := commandFlags(action)
	key := flags.String("key", "", "Chiave PEM Ed25519 del firmatario")
	if action == "pack" {
		id := flags.String("id", "", "Identificatore del modulo")
		version := flags.String("version", "", "Versione")
		executable := flags.String("executable", "", "Binario del modulo")
		output := flags.String("output", "", "Nuovo pacchetto del modulo")
		if err := flags.Parse(args); err != nil {
			return help(err)
		}
		if flags.NArg() != 0 || shopmodules.Capability(*id) == "" || !releasefeed.ValidVersion(*version) || *executable == "" || *output == "" {
			return errors.New(usage)
		}
		return pack(*executable, *id, *version, *output, *key)
	}
	artifact := flags.String("artifact", "", "Pacchetto del modulo")
	var root, expected string
	if action == "install" {
		flags.StringVar(&root, "root", "", "Directory privata dei moduli")
		flags.StringVar(&expected, "expect", "", "SHA-256 del manifest approvato")
	}
	if err := flags.Parse(args); err != nil {
		return help(err)
	}
	if flags.NArg() != 0 || *artifact == "" || (action == "install" && !releasefeed.ValidDigest(expected)) {
		return errors.New(usage)
	}
	var signers []ed25519.PublicKey
	if *key != "" {
		public, err := releasefeed.ReadPublicKey(*key)
		if err != nil {
			return err
		}
		signers = []ed25519.PublicKey{public}
	}
	if action == "install" {
		if os.Geteuid() == 0 {
			return errors.New("installa il modulo con l’utente del negozio, senza privilegi root")
		}
		return install(root, *artifact, expected, signers)
	}
	info, err := verify(*artifact, io.Discard, signers)
	if err != nil {
		return err
	}
	return printJSON(info)
}

func installedCommand(action string, args []string) error {
	flags := commandFlags(action)
	root := flags.String("root", "", "Directory privata dei moduli")
	var id, env, releaseRoot string
	needsID := action != "status" && action != "init"
	if needsID {
		flags.StringVar(&id, "id", "", "Identificatore del modulo")
	}
	if action == "enable" {
		flags.StringVar(&env, "env", "", "Configurazione privata del modulo")
	}
	if action == "run" {
		flags.StringVar(&releaseRoot, "release-root", "", "Controllo delle release del negozio")
	}
	if err := flags.Parse(args); err != nil {
		return help(err)
	}
	capability := shopmodules.Capability(id)
	if flags.NArg() != 0 || !filepath.IsAbs(*root) || (needsID && capability == "") ||
		(action == "enable" && ((capability == shopmodules.PaymentGateway && !filepath.IsAbs(env)) ||
			(capability != shopmodules.PaymentGateway && env != ""))) {
		return errors.New(usage)
	}
	switch action {
	case "init":
		if os.Geteuid() == 0 {
			return errors.New("prepara il registro con l’utente del negozio, senza privilegi root")
		}
		lease, err := shopmodules.Init(*root)
		if err != nil {
			return err
		}
		return lease.Close()
	case "enable", "disable":
		if os.Geteuid() == 0 {
			return errors.New("configura il modulo con l’utente del negozio, senza privilegi root")
		}
		return enable(*root, id, env, action == "enable")
	case "run":
		if os.Geteuid() == 0 {
			return errors.New("avvia il modulo con l’utente del negozio, senza privilegi root")
		}
		return start(*root, releaseRoot, id)
	default:
		entries, err := shopmodules.Load(*root)
		if err != nil {
			return err
		}
		if action == "check-enabled" {
			if !slices.ContainsFunc(entries, func(entry shopmodules.Entry) bool { return entry.ID == id && entry.Enabled }) {
				return errors.New("modulo non abilitato")
			}
			return nil
		}
		if entries == nil {
			entries = []shopmodules.Entry{}
		}
		return printJSON(entries)
	}
}

func commandFlags(action string) *flag.FlagSet {
	flags := flag.NewFlagSet(action, flag.ContinueOnError)
	flags.Usage = func() { fmt.Fprintln(flags.Output(), usage) }
	return flags
}

func help(err error) error {
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	return err
}

func printJSON(value any) error { return json.NewEncoder(os.Stdout).Encode(value) }

func pack(path, id, version, output, keyPath string) error {
	var key ed25519.PrivateKey
	if keyPath != "" {
		var err error
		key, err = releasefeed.ReadPrivateKey(keyPath)
		if err != nil {
			return err
		}
	}
	source, err := regular(path)
	if err != nil {
		return err
	}
	defer source.Close()
	var info shopmodules.Verified
	if err := writeNew(output, 0o600, func(w io.Writer) error {
		var err error
		if key != nil {
			info, err = shopmodules.PackSigned(w, source, id, version, key)
		} else {
			info, err = shopmodules.Pack(w, source, id, version)
		}
		return err
	}); err != nil {
		return err
	}
	return printJSON(info)
}

func verify(path string, target io.Writer, signers []ed25519.PublicKey) (shopmodules.Verified, error) {
	file, err := regular(path)
	if err != nil {
		return shopmodules.Verified{}, err
	}
	defer file.Close()
	if signers != nil {
		return shopmodules.VerifySigned(file, target, "", signers)
	}
	return shopmodules.Verify(file, target, "")
}

func regular(path string) (*os.File, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("serve un file regolare")
	}
	return os.Open(path)
}

func writeNew(path string, mode os.FileMode, write func(io.Writer) error) error {
	parent := filepath.Dir(path)
	file, err := os.CreateTemp(parent, ".shop-module-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = write(file)
	if err == nil {
		err = file.Chmod(mode)
	}
	if err == nil {
		err = file.Sync()
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	if err := diskatomic.RenameNew(file.Name(), path); err != nil {
		return err
	}
	return diskatomic.SyncDir(parent)
}
