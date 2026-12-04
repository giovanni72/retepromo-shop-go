package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"maps"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"app/internal/releaseagent"
	"app/internal/releasecontrol"
	"app/internal/releasefeed"
	"app/internal/shopmodules"
	"app/internal/supervisorbundle"
)

type launchConfig struct {
	ControlRoot    string            `json:"control_root"`
	Environment    string            `json:"environment"`
	ApplicationKey string            `json:"application_key"`
	Feed           string            `json:"feed_url"`
	Channel        string            `json:"channel"`
	Web            string            `json:"web"`
	Writers        []string          `json:"writers"`
	Modules        []string          `json:"modules,omitempty"`
	ManagedModules map[string]string `json:"managed_modules,omitempty"`
	SSR            string            `json:"ssr,omitempty"`
	Probe          string            `json:"probe"`

	appPublic ed25519.PublicKey
}

func loadConfig(root, filename string, supervisorKey ed25519.PublicKey) (launchConfig, error) {
	info, err := os.Lstat(filename)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 {
		return launchConfig{}, errors.New("serve una configurazione del launcher privata e regolare")
	}
	file, err := os.Open(filename)
	if err != nil {
		return launchConfig{}, err
	}
	defer file.Close()
	var config launchConfig
	if releaseagent.Decode(file, &config) != nil || !filepath.IsAbs(config.ControlRoot) ||
		!filepath.IsAbs(config.Environment) || !filepath.IsAbs(config.ApplicationKey) ||
		config.Web == "" || config.Probe == "" || !releasefeed.ValidChannel(config.Channel) {
		return launchConfig{}, errors.New("configurazione del launcher non valida")
	}
	for id, unit := range config.ManagedModules {
		if shopmodules.Capability(id) == "" || unit == "" {
			return launchConfig{}, errors.New("modulo gestito non valido")
		}
	}
	if _, err := releasefeed.FeedURL(config.Feed); err != nil {
		return launchConfig{}, err
	}
	installation, err := filepath.EvalSymlinks(root)
	if err != nil {
		return launchConfig{}, err
	}
	control, err := filepath.EvalSymlinks(config.ControlRoot)
	if err != nil {
		return launchConfig{}, err
	}
	if containsPath(installation, control) || containsPath(control, installation) {
		return launchConfig{}, errors.New("le directory del supervisore e dell’applicazione devono essere separate")
	}
	config.ControlRoot = control
	public, err := releasefeed.ReadPublicKey(config.ApplicationKey)
	if err != nil {
		return launchConfig{}, err
	}
	if bytes.Equal(public, supervisorKey) {
		return launchConfig{}, errors.New("la chiave del supervisore deve essere distinta dalla chiave delle release del negozio")
	}
	config.appPublic = public
	return config, nil
}

func containsPath(parent, child string) bool {
	relative, err := filepath.Rel(parent, child)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func (c launchConfig) arguments(reconcile bool) []string {
	args := []string{"supervise", "--root", c.ControlRoot, "--env", c.Environment, "--key", c.ApplicationKey,
		"--feed-url", c.Feed, "--channel", c.Channel, "--web", c.Web, "--probe", c.Probe}
	for _, writer := range c.Writers {
		args = append(args, "--writer", writer)
	}
	for _, module := range c.Modules {
		args = append(args, "--module", module)
	}
	for _, id := range slices.Sorted(maps.Keys(c.ManagedModules)) {
		args = append(args, "--managed-module", id+"="+c.ManagedModules[id])
	}
	if c.SSR != "" {
		args = append(args, "--ssr", c.SSR)
	}
	if reconcile {
		args = append(args, "--reconcile")
	}
	return args
}

func launch(root string, config launchConfig, key ed25519.PublicKey, reconcile bool) error {
	lease, err := releasecontrol.Acquire(root, false, false)
	if err != nil {
		return err
	}
	defer lease.Close()
	state, err := loadState(root)
	if err != nil {
		return err
	}
	if !state.matches(config, key) {
		return errors.New("la configurazione o le chiavi differiscono da quelle del supervisore installato")
	}
	verified, err := verifyRecord(root, state.Active, key)
	if err != nil {
		return err
	}
	if !runnable(verified) {
		return errors.New("binario del supervisore destinato a un’altra piattaforma")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	command := exec.CommandContext(ctx, filepath.Join(engineDirectory(root, state.Active), supervisorbundle.EngineFile), config.arguments(reconcile)...)
	command.Dir = root
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	command.ExtraFiles = []*os.File{lease}
	command.Cancel = func() error { return command.Process.Signal(syscall.SIGTERM) }
	command.WaitDelay = 20 * time.Second
	err = command.Run()
	if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
		return nil
	}
	return err
}
