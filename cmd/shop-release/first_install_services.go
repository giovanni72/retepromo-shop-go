package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"app/internal/diskatomic"
	"app/internal/releasecontrol"
)

const (
	installGuardUnit         = "retepromo-install-guard.service"
	installSupervisorUnit    = "retepromo-supervisor.service"
	installWebUnit           = "retepromo-web.service"
	installQueueUnit         = "retepromo-queue.service"
	installSupplierQueueUnit = "retepromo-suppliers-queue.service"
	installKoalaQueueUnit    = "retepromo-koala-queue.service"
	installScheduleUnit      = "retepromo-schedule.service"
	installSSRUnit           = "retepromo-ssr.service"
	localSSR                 = "http://127.0.0.1:13714"
)

func initialServices() managedServices {
	return managedServices{web: installWebUnit, writers: []string{installQueueUnit, installScheduleUnit}}
}

func (i firstInstall) enabledUnits() []string {
	return append([]string{installSupervisorUnit}, i.services.all()...)
}

func (i firstInstall) unitNames() []string {
	units := append([]string{installGuardUnit}, i.enabledUnits()...)
	if i.services.managedModules["koala-import"] != "" {
		units = append(units, installKoalaQueueUnit)
	}
	if i.services.managedModules["suppliers"] != "" {
		units = append(units, installSupplierQueueUnit)
	}
	return units
}

func (i firstInstall) checkNewUnits(ctx context.Context) error {
	units := i.unitNames()
	if i.services.ssr == "" {
		units = append(units, installSSRUnit)
	}
	// Refuse a stale systemd unit or one installed outside the user's config.
	for _, unit := range units {
		if err := requireAbsent(filepath.Join(i.unitDir, unit)); err != nil {
			return err
		}
		state, err := unitProperty(ctx, unit, "LoadState")
		if err != nil || state != "not-found" {
			return fmt.Errorf("il servizio %s esiste già o il gestore systemd dell’utente non risponde", unit)
		}
	}
	return nil
}

func (i firstInstall) writeLauncherConfig() (string, error) {
	data, err := json.Marshal(struct {
		Root    string            `json:"control_root"`
		Env     string            `json:"environment"`
		Key     string            `json:"application_key"`
		Feed    string            `json:"feed_url"`
		Channel string            `json:"channel"`
		Web     string            `json:"web"`
		Writers []string          `json:"writers"`
		SSR     string            `json:"ssr,omitempty"`
		Managed map[string]string `json:"managed_modules"`
		Probe   string            `json:"probe"`
	}{i.root, i.env, i.keyPath, i.spec.values["RELEASE_FEED_URL"], i.channel, i.services.web, i.services.writers, i.services.ssr, i.services.managedModules, i.services.probe.String()})
	if err != nil {
		return "", err
	}
	path := filepath.Join(i.supervisorRoot, "launcher.json")
	return path, writeNewFile(path, data, 0o600)
}

func (i firstInstall) writeUnits(launcherConfig string) ([]string, error) {
	if err := os.MkdirAll(i.unitDir, 0o755); err != nil {
		return nil, err
	}
	current := filepath.Join(i.root, "current")
	binary := filepath.Join(current, appFile)
	environment := fmt.Sprintf("WorkingDirectory=%s\nEnvironmentFile=%s\n", unitPath(current), unitPath(i.env))
	units := map[string]string{
		installGuardUnit: fmt.Sprintf("[Unit]\nDescription=RetePromo first installation guard\n\n[Service]\nType=notify\nExecStart=%s\n",
			unitCommand(i.tool, "install-guard", "--root", i.root)),
		installSupervisorUnit: installationUnit("RetePromo update supervisor", "", i.launcher,
			"run", "--root", i.supervisorRoot, "--config", launcherConfig, "--key", i.engineKey),
		installWebUnit:   installationUnit("RetePromo web", environment, binary, "serve"),
		installQueueUnit: installationUnit("RetePromo queue", environment, binary, "queue:work"),
		installKoalaQueueUnit: installationUnit("RetePromo Koala queue", environment, binary,
			"queue:work", "--queue=koala", "--concurrency=3"),
		installScheduleUnit: installationUnit("RetePromo scheduler", environment, binary, "schedule:work"),
	}
	if module := i.services.managedModules["suppliers"]; module != "" {
		unit := installationUnit("RetePromo Fornitori", environment, binary, "queue:work", "--queue=suppliers", "--concurrency=2")
		units[installSupplierQueueUnit] = strings.Replace(unit, "[Unit]\n", "[Unit]\nAfter="+module+"\nBindsTo="+module+"\nPartOf="+module+"\n", 1)
	}
	if module := i.services.managedModules["koala-import"]; module != "" {
		units[installKoalaQueueUnit] = strings.Replace(units[installKoalaQueueUnit], "[Unit]\n",
			"[Unit]\nAfter="+module+"\nBindsTo="+module+"\nPartOf="+module+"\n", 1)
	}
	if i.services.ssr != "" {
		units[installSSRUnit] = installationUnit("RetePromo server rendering", "WorkingDirectory="+unitPath(current)+"\n", i.node, ssrMain)
	}
	for id, name := range i.services.managedModules {
		units[name] = i.moduleUnit(id)
	}
	names := i.unitNames()
	for _, name := range names {
		if err := writeNewFile(filepath.Join(i.unitDir, name), []byte(units[name]), 0o644); err != nil {
			return nil, err
		}
	}
	return names, nil
}

func installationUnit(description, settings string, args ...string) string {
	return fmt.Sprintf("[Unit]\nDescription=%s\nBindsTo=%s\nAfter=%s\n\n[Service]\nType=exec\n%sExecStart=%s\nRestart=on-failure\n\n[Install]\nWantedBy=default.target\n",
		description, installGuardUnit, installGuardUnit, settings, unitCommand(args...))
}

func unitCommand(args ...string) string {
	escaped := make([]string, len(args))
	for index, arg := range args {
		escaped[index] = strconv.Quote(strings.ReplaceAll(unitPath(arg), "$", "$$"))
	}
	return strings.Join(escaped, " ")
}

func unitPath(value string) string { return strings.ReplaceAll(value, "%", "%%") }

func checkInitialSSR(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	transport := &http.Transport{DisableKeepAlives: true}
	defer transport.CloseIdleConnections()
	client := &http.Client{Timeout: 2 * time.Second, Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, localSSR+"/health", nil)
		if err != nil {
			return err
		}
		response, err := client.Do(request)
		if err == nil {
			var health struct {
				Status string `json:"status"`
			}
			decoded := json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&health)
			response.Body.Close()
			if decoded == nil && response.StatusCode == http.StatusOK && health.Status == "OK" {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return errors.New("il servizio SSR non ha superato la sonda locale")
		case <-tick.C:
		}
	}
}

func writeNewFile(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	file, err := os.CreateTemp(dir, ".install-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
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
	return diskatomic.SyncDir(dir)
}

func installGuardCommand(args []string, flags *flag.FlagSet) error {
	root := flags.String("root", "", "Installation control directory")
	if err := flags.Parse(args); err != nil {
		return help(err)
	}
	address := os.Getenv("NOTIFY_SOCKET")
	if flags.NArg() != 0 || !filepath.IsAbs(*root) || address == "" || os.Geteuid() == 0 {
		return errors.New("avvia il controllo della prima installazione con systemd dell’utente")
	}
	if err := releasecontrol.CheckInstallation(*root, true); err != nil {
		return err
	}
	socket, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: address, Net: "unixgram"})
	if err != nil {
		return err
	}
	_, err = socket.Write([]byte("READY=1"))
	socket.Close()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
			if err := releasecontrol.CheckInstallation(*root, true); err != nil {
				return err
			}
		}
	}
}
