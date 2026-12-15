package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"go.laravel.com/config"

	"app/internal/diskatomic"
	"app/internal/releaseagent"
	"app/internal/releasecontrol"
	"app/internal/releaseproxy"
)

func loadProxy(spec deploymentEnv, root string) (*releaseproxy.Config, error) {
	proxy, err := releaseproxy.Load(spec.values[releaseproxy.ConfigEnv], root, spec.values["APP_URL"])
	if proxy != nil {
		env := config.NewEnv(spec.values)
		proxy.Network = env.Bool("SHOPS_ENABLED", false)
		if err := env.Err(); err != nil {
			return nil, err
		}
	}
	return proxy, err
}

func proxyCommand(action string, args []string, flags *flag.FlagSet) error {
	root := flags.String("root", "", "Directory di controllo delle release")
	env := flags.String("env", "", "File di configurazione del negozio")
	var output string
	if action == "proxy-config" {
		flags.StringVar(&output, "output", "", "Nuova directory dei frammenti Nginx")
	}
	if err := flags.Parse(args); err != nil {
		return help(err)
	}
	if flags.NArg() != 0 || !filepath.IsAbs(*root) || !filepath.IsAbs(*env) || (action == "proxy-config" && !filepath.IsAbs(output)) {
		return errors.New(usage)
	}
	spec, err := readDeploymentEnv(*env)
	if err != nil {
		return err
	}
	control := filepath.Clean(*root)
	proxy, err := loadProxy(spec, control)
	if err != nil {
		return err
	}
	if proxy == nil {
		return errors.New("configura RELEASE_PROXY_CONFIG nel file del negozio")
	}
	if action == "proxy-config" {
		if overlaps(control, output) {
			return errors.New("usa una directory dei frammenti separata dalle release del negozio")
		}
		return writeProxyFragments(proxy, output)
	}

	if os.Geteuid() == 0 {
		return errors.New("gestisci il gate con l’utente di deploy, senza privilegi root")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	supervisor, err := releasecontrol.AcquireSupervisor(control)
	if err != nil {
		return fmt.Errorf("ferma l’unità del supervisore prima di gestire il gate manualmente: %w", err)
	}
	defer supervisor.Close()
	if action == "proxy-close" {
		return proxy.Close(ctx)
	}
	lease, err := releasecontrol.Acquire(control, false, false)
	if err != nil {
		return err
	}
	defer lease.Close()
	state, err := releasecontrol.Load(control)
	fenced, fenceErr := releasecontrol.Fenced(control)
	if err != nil || fenceErr != nil || fenced || state.Pending != nil || state.ConfigSHA256 != spec.digest ||
		!matchesCurrent(control, state.Active) || !releasecontrol.InstallationComplete(control) {
		return errors.New("la release deve risultare attiva e priva di operazioni in corso prima di riaprire")
	}
	job, err := releaseagent.ReadJob(control)
	if err != nil || (job != nil && (job.Busy() || job.Phase == releaseagent.Recovery)) {
		return errors.New("riconcilia la richiesta di aggiornamento prima di riaprire")
	}
	return proxy.Open(ctx, state.Active.BinarySHA256)
}

func writeProxyFragments(proxy *releaseproxy.Config, target string) error {
	fragments, err := proxy.Nginx(target)
	if err != nil {
		return err
	}
	parent := filepath.Dir(target)
	scratch, err := os.MkdirTemp(parent, ".retepromo-nginx-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)
	for _, fragment := range []struct {
		name, data string
		mode       os.FileMode
	}{
		{"http.conf", fragments.HTTP, 0o600},
		{"server.conf", fragments.Server, 0o644},
		{"maintenance.html", fragments.Maintenance, 0o644},
	} {
		if err := writeNewFile(filepath.Join(scratch, fragment.name), []byte(fragment.data), fragment.mode); err != nil {
			return err
		}
	}
	if err := os.Chmod(scratch, 0o755); err != nil {
		return err
	}
	if err := diskatomic.SyncDir(scratch); err != nil {
		return err
	}
	if err := diskatomic.RenameNew(scratch, target); err != nil {
		return err
	}
	return diskatomic.SyncDir(parent)
}
