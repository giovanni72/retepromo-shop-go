package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"app/internal/diskatomic"
	"app/internal/releasecontrol"
	"app/internal/releasefeed"
)

type activation struct {
	skipLocalBackup                                        bool
	root, candidate, env, keyPath, feed, expected, channel string
	lease                                                  *os.File
}

func deploymentCommand(action string, args []string, flags *flag.FlagSet, key *string) error {
	root := flags.String("root", "", "Directory di controllo dell’installazione")
	if action == "deployment-status" || action == "cancel-activation" {
		if err := flags.Parse(args); err != nil {
			return help(err)
		}
		if flags.NArg() != 0 || !filepath.IsAbs(*root) {
			return errors.New(usage)
		}
		if action == "cancel-activation" {
			return cancelActivation(*root)
		}
		return deploymentStatus(*root)
	}
	var request activation
	if action == "activate" {
		flags.BoolVar(&request.skipLocalBackup, "skip-local-backup", false, "Salta il backup solo per la preview di sviluppo su localhost:8000")
	}
	flags.StringVar(&request.candidate, "candidate", "", "Directory della release già preparata")
	flags.StringVar(&request.env, "env", "", "File di configurazione privato del servizio")
	flags.StringVar(&request.feed, "feed", "", "Distribuzione firmata della release selezionata")
	flags.StringVar(&request.expected, "expect", "", "SHA-256 della distribuzione selezionata")
	flags.StringVar(&request.channel, "channel", releasefeed.Stable, "Canale attendibile")
	timeout := flags.Duration("timeout", time.Hour, "Tempo massimo della procedura")
	if err := flags.Parse(args); err != nil {
		return help(err)
	}
	if flags.NArg() != 0 || *timeout <= 0 || !filepath.IsAbs(*root) || !filepath.IsAbs(request.candidate) ||
		!filepath.IsAbs(request.env) || request.feed == "" || *key == "" || !releasefeed.ValidDigest(request.expected) {
		return errors.New(usage)
	}
	if os.Geteuid() == 0 {
		return errors.New("esegui l’attivazione con l’utente di deploy, senza privilegi root")
	}
	request.root, request.keyPath = filepath.Clean(*root), *key
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	ctx, stop := context.WithTimeout(ctx, *timeout)
	defer stop()
	return request.apply(ctx, action)
}

func (request activation) apply(ctx context.Context, action string) error {
	adopt := action == "adopt"
	lease, err := releasecontrol.Acquire(request.root, true, adopt)
	if err != nil {
		return err
	}
	defer lease.Close()
	request.lease = lease
	spec, err := readDeploymentEnv(request.env)
	if err != nil {
		return err
	}
	if request.skipLocalBackup && !localPreview(request.channel, spec.values["APP_URL"]) {
		return errors.New("backup obbligatorio fuori dalla preview locale su localhost:8000")
	}
	key, err := releasefeed.ReadPublicKey(request.keyPath)
	if err != nil {
		return err
	}
	target, err := request.selection(key)
	if err != nil {
		return err
	}
	if adopt {
		if err := request.adopt(ctx, target, spec, nil); err != nil {
			return err
		}
		return deploymentStatus(request.root)
	}
	if !releasecontrol.InstallationComplete(request.root) {
		return errors.New("completa la prima installazione prima di aggiornare la release")
	}
	proxy, err := loadProxy(spec, request.root)
	if err != nil {
		return err
	}
	if err := proxy.VerifyClosed(ctx); err != nil {
		return err
	}
	state, err := releasecontrol.Load(request.root)
	if err != nil {
		return err
	}
	fenced, err := releasecontrol.Fenced(request.root)
	if err != nil {
		return err
	}
	if action == "confirm-activation" {
		return request.confirm(ctx, state, target, spec, fenced)
	}
	if fenced || state.Pending != nil {
		return errors.New("esiste già un’attivazione da verificare. Consulta deployment-status")
	}
	if err := request.checkActive(state, target, spec, key); err != nil {
		return err
	}
	if err := request.run(ctx, state.Active, spec, nil, appFile, "deployment-check", "ready"); err != nil {
		return fmt.Errorf("la release attiva e il database non superano la verifica: %w", err)
	}
	return request.upgrade(ctx, state, target, spec)
}

func (request activation) confirm(ctx context.Context, state releasecontrol.State, target releasecontrol.Release, spec deploymentEnv, fenced bool) error {
	if !fenced || state.Pending != nil || target != state.Active || state.ConfigSHA256 != spec.digest || !matchesCurrent(request.root, state.Active) {
		return errors.New("la conferma richiede una release già registrata e il collegamento current corrispondente")
	}
	if err := request.run(ctx, target, spec, nil, appFile, "deployment-check", "ready"); err != nil {
		return fmt.Errorf("controllo della release registrata fallito: %w", err)
	}
	if err := releasecontrol.Save(request.root, state); err != nil {
		return err
	}
	if err := releasecontrol.Unfence(request.root); err != nil {
		return err
	}
	return deploymentStatus(request.root)
}

func (request activation) selection(key ed25519.PublicKey) (releasecontrol.Release, error) {
	candidate := filepath.Clean(request.candidate)
	releases := filepath.Join(request.root, "releases")
	info, err := os.Lstat(releases)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0o022 != 0 || filepath.Dir(candidate) != releases {
		return releasecontrol.Release{}, errors.New("il candidato deve risiedere direttamente nella directory releases controllata")
	}
	feed, err := loadFeed(request.feed, request.channel, key)
	if err != nil {
		return releasecontrol.Release{}, err
	}
	if feed.Digest != request.expected {
		return releasecontrol.Release{}, errors.New("la distribuzione non corrisponde all’impronta selezionata")
	}
	artifact, ok := feed.Find(runtime.GOOS + "/" + runtime.GOARCH)
	if !ok {
		return releasecontrol.Release{}, errors.New("la distribuzione non contiene questa piattaforma")
	}
	verified, err := verifyDirectory(candidate, key)
	if err != nil {
		return releasecontrol.Release{}, err
	}
	if verified.Version != feed.Version || verified.Build.Revision != feed.Revision || verified.Build.Dirty != feed.Dirty ||
		verified.Build.OS != runtime.GOOS || verified.Build.Arch != runtime.GOARCH ||
		verified.SHA256 != artifact.ManifestSHA256 || verified.BinarySHA256 != artifact.BinarySHA256 {
		return releasecontrol.Release{}, errors.New("la release preparata non corrisponde al candidato pubblicato")
	}
	return releasecontrol.Release{Directory: filepath.Base(candidate), Version: feed.Version,
		ManifestSHA256: verified.SHA256, BinarySHA256: verified.BinarySHA256,
		Channel: feed.Channel, Sequence: feed.Sequence, FeedSHA256: feed.Digest}, nil
}

func (request activation) adopt(ctx context.Context, target releasecontrol.Release, spec deploymentEnv, output io.Writer) error {
	_, err := releasecontrol.Load(request.root)
	fenced, fenceErr := releasecontrol.Fenced(request.root)
	if !errors.Is(err, os.ErrNotExist) || fenceErr != nil || fenced {
		return errors.New("la directory ha già un registro di attivazione")
	}
	if err := request.run(ctx, target, spec, output, appFile, "deployment-check", "ready"); err != nil {
		return fmt.Errorf("verifica della release iniziale: %w", err)
	}
	current := filepath.Join(request.root, "current")
	if err := os.Symlink(linkTarget(target), current); err != nil && !matchesCurrent(request.root, target) {
		return errors.New("il collegamento current esiste con una destinazione diversa")
	}
	if err := diskatomic.SyncDir(request.root); err != nil {
		return err
	}
	return releasecontrol.Save(request.root, releasecontrol.State{Format: 1, ConfigSHA256: spec.digest, Active: target})
}

func (request activation) checkActive(state releasecontrol.State, target releasecontrol.Release, spec deploymentEnv, key ed25519.PublicKey) error {
	if state.ConfigSHA256 != spec.digest || !matchesCurrent(request.root, state.Active) {
		return errors.New("configurazione dei dati o collegamento current diversi dalla release registrata")
	}
	if target.Channel != state.Active.Channel || target.Sequence <= state.Active.Sequence || releasefeed.CompareVersion(target.Version, state.Active.Version) <= 0 {
		return errors.New("l’attivazione richiede una versione e una sequenza successive nello stesso canale")
	}
	installed, err := verifyDirectory(releasecontrol.Directory(request.root, state.Active), key)
	if err != nil {
		return err
	}
	if installed.SHA256 != state.Active.ManifestSHA256 || installed.BinarySHA256 != state.Active.BinarySHA256 || installed.Version != state.Active.Version {
		return errors.New("i file della release attiva non corrispondono al registro")
	}
	return nil
}

func (request activation) upgrade(ctx context.Context, state releasecontrol.State, target releasecontrol.Release, spec deploymentEnv) error {
	backups := filepath.Join(request.root, "backups")
	info, err := os.Lstat(backups)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0o077 != 0 {
		return errors.New("serve una directory backups privata")
	}
	backupName := time.Now().UTC().Format("20060102T150405Z") + "-" + rand.Text()
	backup := filepath.Join(backups, backupName)
	log, err := os.OpenFile(backup+".log", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer log.Close()
	state.Pending = &releasecontrol.Attempt{Target: target, Phase: releasecontrol.Preflight, Backup: backupName}
	if err := releasecontrol.Save(request.root, state); err != nil {
		return err
	}
	if err := releasecontrol.Fence(request.root); err != nil {
		return err
	}
	if err := request.run(ctx, target, spec, log, appFile, "deployment-check", "plan"); err != nil {
		return fmt.Errorf("controllo preliminare fallito: %w", err)
	}
	v, err := spec.repository(request.root)
	if err != nil {
		return err
	}
	if v.URL != "" {
		id, e := spec.saveRemote(ctx, v)
		if e != nil {
			return fmt.Errorf("backup remoto fallito: %w", e)
		}
		if _, e = fmt.Fprintln(log, "Storage Box", id); e != nil {
			return e
		}
		if e = log.Sync(); e != nil {
			return e
		}
		state.Pending.Phase = releasecontrol.BackedUp
		if e = releasecontrol.Save(request.root, state); e != nil {
			return e
		}
	} else if request.skipLocalBackup {
		fmt.Fprintln(log, "Preview locale con dati di sviluppo: backup omesso su richiesta.")
	} else {
		snapshot, err := spec.snapshot(backups)
		if err != nil {
			return err
		}
		defer os.Remove(snapshot)
		if err := request.run(ctx, state.Active, spec, log, recoveryFile, "backup", "--env", snapshot, "--output", backup); err != nil {
			return fmt.Errorf("backup coordinato fallito: %w", err)
		}
		if err := request.run(ctx, state.Active, spec, log, recoveryFile, "verify", backup); err != nil {
			return fmt.Errorf("verifica del backup fallita: %w", err)
		}
		state.Pending.Phase = releasecontrol.BackedUp
		if err := releasecontrol.Save(request.root, state); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	state.Pending.Phase = releasecontrol.Migrating
	if err := releasecontrol.Save(request.root, state); err != nil {
		return err
	}
	if err := request.run(ctx, target, spec, log, appFile, "migrate", "--force"); err != nil {
		return fmt.Errorf("migrazione interrotta o fallita: %w", err)
	}
	if err := request.run(ctx, target, spec, log, appFile, "doctor"); err != nil {
		return fmt.Errorf("diagnostica dopo la migrazione fallita: %w", err)
	}
	if err := request.run(ctx, target, spec, log, appFile, "deployment-check", "ready"); err != nil {
		return fmt.Errorf("verifica dopo la migrazione fallita: %w", err)
	}
	state.Pending.Phase = releasecontrol.Switching
	if err := releasecontrol.Save(request.root, state); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := switchCurrent(request.root, state.Active, target); err != nil {
		return err
	}
	state.Active, state.Pending = target, nil
	if err := releasecontrol.Save(request.root, state); err != nil {
		return err
	}
	if err := releasecontrol.Unfence(request.root); err != nil {
		return err
	}
	return deploymentStatus(request.root)
}

func deploymentStatus(root string) error {
	state, err := releasecontrol.Load(root)
	if err != nil {
		return err
	}
	fenced, err := releasecontrol.Fenced(root)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(struct {
		releasecontrol.State
		Fenced bool `json:"fenced"`
	}{state, fenced || state.Pending != nil})
}

func cancelActivation(root string) error {
	lease, err := releasecontrol.Acquire(root, true, false)
	if err != nil {
		return err
	}
	defer lease.Close()
	state, err := releasecontrol.Load(root)
	if err != nil {
		return err
	}
	if state.Pending == nil || (state.Pending.Phase != releasecontrol.Preflight && state.Pending.Phase != releasecontrol.BackedUp) || !matchesCurrent(root, state.Active) {
		return errors.New("annullamento disponibile soltanto prima della migrazione, con current ancora sulla release precedente")
	}
	state.Pending = nil
	if err := releasecontrol.Save(root, state); err != nil {
		return err
	}
	if err := releasecontrol.Unfence(root); err != nil {
		return err
	}
	return deploymentStatus(root)
}

func matchesCurrent(root string, release releasecontrol.Release) bool {
	link, err := os.Readlink(filepath.Join(root, "current"))
	return err == nil && link == linkTarget(release)
}

func linkTarget(release releasecontrol.Release) string {
	return filepath.Join("releases", release.Directory)
}

func switchCurrent(root string, old, target releasecontrol.Release) error {
	if !matchesCurrent(root, old) {
		return errors.New("il collegamento current è cambiato durante l’attivazione")
	}
	scratch, err := os.MkdirTemp(root, ".switch-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)
	link := filepath.Join(scratch, "next")
	if err := os.Symlink(linkTarget(target), link); err != nil {
		return err
	}
	if err := os.Rename(link, filepath.Join(root, "current")); err != nil {
		return err
	}
	return diskatomic.SyncDir(root)
}

func localPreview(channel, origin string) bool {
	return channel == releasefeed.Preview && origin == "http://localhost:8000"
}
