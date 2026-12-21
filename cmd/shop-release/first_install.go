package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"app/internal/diskatomic"
	"app/internal/releaseagent"
	"app/internal/releasecontrol"
	"app/internal/releasefeed"
	"app/internal/supervisorbundle"
)

type firstInstall struct {
	activation
	archive, engine, engineKey, engineExpect, launcher string
	supervisorRoot, tool, unitDir, media, node         string
	services                                           managedServices
	spec                                               deploymentEnv
	public                                             ed25519.PublicKey
	distribution                                       releasefeed.Verified
	engineManifest                                     supervisorbundle.Verified
}

func firstInstallCommand(args []string, flags *flag.FlagSet, key *string) error {
	var install firstInstall
	flags.StringVar(&install.root, "root", "", "Nuova directory di controllo del negozio")
	flags.StringVar(&install.supervisorRoot, "supervisor-root", "", "Nuova directory del supervisore")
	flags.StringVar(&install.env, "env", "", "Configurazione privata del negozio")
	flags.StringVar(&install.archive, "archive", "", "Pacchetto iniziale del negozio")
	flags.StringVar(&install.feed, "feed", "", "Distribuzione firmata iniziale")
	flags.StringVar(&install.expected, "expect", "", "SHA-256 della distribuzione approvata")
	flags.StringVar(&install.engine, "engine", "", "Pacchetto firmato del supervisore")
	flags.StringVar(&install.engineKey, "engine-key", "", "Chiave pubblica del supervisore")
	flags.StringVar(&install.engineExpect, "engine-expect", "", "SHA-256 del manifest del supervisore")
	flags.StringVar(&install.launcher, "launcher", "", "Percorso persistente di shop-supervisor")
	apply := flags.Bool("apply", false, "Installa su risorse nuove")
	timeout := flags.Duration("timeout", 5*time.Minute, "Tempo massimo della procedura")
	if err := flags.Parse(args); err != nil {
		return help(err)
	}
	if flags.NArg() != 0 || !releasefeed.ValidDigest(install.expected) || !releasefeed.ValidDigest(install.engineExpect) || *timeout <= 0 {
		return errors.New(usage)
	}
	if runtime.GOOS != "linux" || os.Geteuid() == 0 {
		return errors.New("la prima installazione richiede Linux e l’utente systemd del negozio, senza privilegi root")
	}
	install.keyPath = *key
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()
	if err := install.inspect(ctx); err != nil {
		return err
	}
	database, err := install.openEmptyDatabase(ctx, *apply)
	if err != nil {
		return err
	}
	defer database.Close(context.Background())
	if !*apply {
		return json.NewEncoder(os.Stdout).Encode(struct {
			Release     string   `json:"release"`
			Supervisor  string   `json:"supervisor"`
			Channel     string   `json:"channel"`
			Root        string   `json:"control_root"`
			ServiceRoot string   `json:"supervisor_root"`
			Units       []string `json:"systemd_units"`
		}{install.distribution.Version, install.engineManifest.Version, install.channel, install.root, install.supervisorRoot, install.unitNames()})
	}
	return install.applyFirst(ctx)
}

func (i *firstInstall) inspect(ctx context.Context) error {
	if err := i.inspectLayout(); err != nil {
		return err
	}
	var err error
	i.public, err = releasefeed.ReadPublicKey(i.keyPath)
	if err != nil {
		return err
	}
	engineKey, err := releasefeed.ReadPublicKey(i.engineKey)
	if err != nil {
		return err
	}
	if bytes.Equal(i.public, engineKey) {
		return errors.New("usa chiavi distinte per negozio e supervisore")
	}
	if err := i.inspectEnv(); err != nil {
		return err
	}
	i.distribution, err = loadFeed(i.feed, i.channel, i.public)
	if err != nil {
		return err
	}
	if i.distribution.Digest != i.expected {
		return errors.New("la distribuzione non corrisponde all’impronta approvata")
	}
	platform := runtime.GOOS + "/" + runtime.GOARCH
	expected, found := i.distribution.Find(platform)
	if !found {
		return errors.New("la distribuzione non contiene la piattaforma di questo server")
	}
	verified, artifact, err := inspectArchive(i.archive, i.public, "")
	if err != nil {
		return err
	}
	artifact.Asset = expected.Asset
	if artifact != expected || verified.Version != i.distribution.Version ||
		verified.Build.Revision != i.distribution.Revision || verified.Build.Dirty != i.distribution.Dirty {
		return errors.New("il pacchetto del negozio non corrisponde alla distribuzione approvata")
	}
	archive, err := regularFile(i.engine)
	if err != nil {
		return err
	}
	defer archive.Close()
	i.engineManifest, err = supervisorbundle.Verify(archive, engineKey, io.Discard)
	if err != nil {
		return err
	}
	if i.engineManifest.Digest != i.engineExpect || i.engineManifest.Engine.OS+"/"+i.engineManifest.Engine.Arch != platform {
		return errors.New("il supervisore non corrisponde all’impronta approvata o a questo server")
	}
	if err := i.services.proxy.VerifyClosed(ctx); err != nil {
		return err
	}
	return i.checkNewUnits(ctx)
}

func (i *firstInstall) applyFirst(ctx context.Context) error {
	// Reserving the directory prevents a retry over partially installed data.
	if err := os.Mkdir(i.root, 0o700); err != nil {
		return err
	}
	if err := diskatomic.SyncDir(filepath.Dir(i.root)); err != nil {
		return err
	}
	installLease, err := releasecontrol.AcquireInstallation(i.root)
	if err != nil {
		return err
	}
	defer installLease.Close()
	log, err := os.OpenFile(filepath.Join(i.root, "first-install.log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer log.Close()

	for _, directory := range []string{filepath.Join(i.root, "releases"), filepath.Join(i.root, "backups"), i.supervisorRoot} {
		if err := os.Mkdir(directory, 0o700); err != nil {
			return err
		}
		if err := diskatomic.SyncDir(filepath.Dir(directory)); err != nil {
			return err
		}
	}
	if err := prepareMedia(i.media); err != nil {
		return err
	}
	if err := i.prepareModules(); err != nil {
		return err
	}
	journal, err := i.installBase(ctx, log)
	if err != nil {
		return err
	}

	launcherConfig, err := i.writeLauncherConfig()
	if err != nil {
		return err
	}
	args := []string{"install", "--root", i.supervisorRoot, "--config", launcherConfig, "--key", i.engineKey,
		"--artifact", i.engine, "--expect", i.engineExpect}
	command := exec.CommandContext(ctx, i.launcher, args...)
	command.Stdout, command.Stderr = log, log
	if err := command.Run(); err != nil {
		return fmt.Errorf("installazione del supervisore: %w", err)
	}

	units, err := i.writeUnits(launcherConfig)
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			cleanup, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			_ = systemctl(cleanup, "stop", units)
		}
	}()
	journal.Phase = releasecontrol.InstallChecking
	if err := releasecontrol.SaveInstallation(i.root, journal); err != nil {
		return err
	}
	if err := systemctl(ctx, "daemon-reload", nil); err != nil {
		return err
	}
	if err := i.services.start(ctx, journal.Target); err != nil {
		return err
	}
	if i.services.ssr != "" {
		if err := checkInitialSSR(ctx); err != nil {
			return err
		}
	}
	if err := systemctl(ctx, "start", []string{installSupervisorUnit}); err != nil {
		return err
	}
	if err := i.waitForSupervisor(ctx); err != nil {
		return err
	}
	// Managed module units stay inactive until a package is enabled.
	core := i.services
	core.managedModules = nil
	if err := i.services.checkState(ctx, append([]string{installGuardUnit, installSupervisorUnit}, core.all()...), "active"); err != nil {
		return err
	}
	if err := systemctl(ctx, "enable", i.enabledUnits()); err != nil {
		return err
	}
	journal.Phase = releasecontrol.InstallComplete
	if err := releasecontrol.SaveInstallation(i.root, journal); err != nil {
		return err
	}
	committed = true
	if err := i.services.proxy.Open(ctx, journal.Target.BinarySHA256); err != nil {
		return fmt.Errorf("installazione locale completata, apertura HTTPS da verificare: %w", err)
	}
	return json.NewEncoder(os.Stdout).Encode(journal)
}

func (i *firstInstall) installBase(ctx context.Context, output io.Writer) (releasecontrol.Installation, error) {
	lease, err := releasecontrol.Acquire(i.root, true, true)
	if err != nil {
		return releasecontrol.Installation{}, err
	}
	defer lease.Close()
	i.lease = lease
	staged, err := prepareRelease(i.archive, filepath.Join(i.root, "releases"), i.public, &i.distribution)
	if err != nil {
		return releasecontrol.Installation{}, err
	}
	i.candidate = staged.Path
	target, err := i.selection(i.public)
	if err != nil {
		return releasecontrol.Installation{}, err
	}
	journal := releasecontrol.Installation{Phase: releasecontrol.InstallPreparing, Target: target, ConfigSHA256: i.spec.digest}
	if err := releasecontrol.SaveInstallation(i.root, journal); err != nil {
		return releasecontrol.Installation{}, err
	}
	if err := i.run(ctx, target, i.spec, output, appFile, "migrate", "--force"); err != nil {
		return releasecontrol.Installation{}, fmt.Errorf("migrazioni iniziali: %w", err)
	}
	if err := i.adopt(ctx, target, i.spec, output); err != nil {
		return releasecontrol.Installation{}, err
	}
	return journal, nil
}

func (i *firstInstall) waitForSupervisor(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		socket := filepath.Join(i.root, "control.sock")
		if _, err := releaseagent.ReadStatus(ctx, socket); err == nil {
			status, err := releaseagent.ReadModuleStatus(ctx, socket)
			if err != nil || status.Publishers == nil {
				return errors.New("registro dei firmatari non disponibile")
			}
			for id := range i.services.managedModules {
				if !status.Manages(id) {
					return fmt.Errorf("modulo %s non gestito dal supervisore", id)
				}
			}
			return nil
		}
		select {
		case <-ctx.Done():
			return errors.New("il supervisore non risponde sul proprio socket")
		case <-tick.C:
		}
	}
}
