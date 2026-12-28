package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"
)

const usage = `Uso:
  shop-recovery account status|apply|check|scheduled-check NODE
  shop-recovery box --snapshot ID --source files.tar|complete.rp|database.dump --verify
  shop-recovery box --snapshot ID --source files.tar|complete.rp --output NEW_DIR [--file PATH]
  shop-recovery box --snapshot ID --source database.dump|complete.rp --env FILE
  shop-recovery backup --env FILE --output DIRECTORY [--timeout 1h]
  shop-recovery verify DIRECTORY
  shop-recovery restore --env FILE --backup DIRECTORY [--timeout 1h]`

func main() {
	clearPostgresEnv()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) > 0 && args[0] == "account" {
		return account(ctx, args[1:])
	}
	if len(args) > 0 && args[0] == "box" {
		return restoreBox(ctx, args[1:])
	}
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println(usage)
		return nil
	}
	if len(args) == 2 && args[0] == "verify" {
		root, err := canonicalPath(args[1])
		if err != nil {
			return err
		}
		manifest, err := verifyArchive(ctx, root)
		if err != nil {
			return err
		}
		fmt.Printf("Backup verificato. Migrazioni registrate: %d.\n", manifest.Migrations)
		return nil
	}
	if len(args) == 0 || (args[0] != "backup" && args[0] != "restore") {
		return errors.New(usage)
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.Usage = func() { fmt.Fprintln(flags.Output(), usage) }
	env := flags.String("env", "", "File di configurazione privato")
	timeout := flags.Duration("timeout", time.Hour, "Tempo massimo per tutta l’operazione")
	pathFlag := "output"
	if args[0] == "restore" {
		pathFlag = "backup"
	}
	path := flags.String(pathFlag, "", "Directory del backup")
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *env == "" || *path == "" || flags.NArg() != 0 || *timeout <= 0 {
		return errors.New(usage)
	}
	ctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()
	settings, err := readSettings(*env)
	if err != nil {
		return err
	}
	archive, err := canonicalPath(*path)
	if err != nil {
		return err
	}
	if !separate(archive, settings.media) || !separate(archive, settings.envPath) {
		return errors.New("La directory del backup deve essere separata da configurazione e archivio immagini.")
	}
	if args[0] == "backup" {
		if err := backup(ctx, settings, archive); err != nil {
			return err
		}
		fmt.Println("Backup creato e verificato.")
		return nil
	}
	if err := restore(ctx, settings, archive); err != nil {
		return err
	}
	fmt.Println("Database e immagini ripristinati. Esegui doctor con la configurazione di recupero.")
	return nil
}
