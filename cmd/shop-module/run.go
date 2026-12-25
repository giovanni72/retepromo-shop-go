package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"app/internal/releasecontrol"
	"app/internal/shopmodules"
)

func start(root, releaseRoot, id string) error {
	var application *os.File
	if releaseRoot != "" {
		if filepath.Clean(root) == filepath.Clean(releaseRoot) {
			return errors.New("la directory dei moduli deve essere separata dalle release del negozio")
		}
		var err error
		application, err = releasecontrol.AcquireCompanion(releaseRoot)
		if err != nil {
			return err
		}
		defer application.Close()
	}
	lease, err := shopmodules.Lock(root, false, false)
	if err != nil {
		return err
	}
	defer lease.Close()
	entries, err := shopmodules.Load(root)
	if err != nil {
		return err
	}
	index := slices.IndexFunc(entries, func(entry shopmodules.Entry) bool { return entry.ID == id && entry.Enabled })
	if index < 0 {
		return errors.New("modulo non abilitato")
	}
	entry := entries[index]

	single, err := shopmodules.LockModule(root, id)
	if err != nil {
		return err
	}
	defer single.Close()
	info, err := shopmodules.VerifyEntry(root, entry)
	if err != nil {
		return err
	}
	dir := shopmodules.Directory(root, entry)
	if err := shopmodules.VerifyDescriptor(dir, info.Descriptor); err != nil {
		return err
	}
	env := []string{"LANG=C", "PATH=/usr/bin:/bin"}
	waitDelay := 68 * time.Second
	if entry.Settings != nil {
		env, err = shopmodules.SettingsEnv(entry)
		if err != nil {
			return err
		}
		if err := shopmodules.VerifySettings(dir, env, entry.Settings.Policy); err != nil {
			return err
		}
		waitDelay = 38 * time.Second
	} else if certificate := os.Getenv("CURL_CA_BUNDLE"); certificate != "" {
		env = append(env, "CURL_CA_BUNDLE="+certificate)
	}
	token, err := shopmodules.Token(root, id)
	if err != nil {
		return err
	}

	if err := lease.Close(); err != nil {
		return err
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	command := exec.CommandContext(ctx, filepath.Join(dir, shopmodules.Executable), "serve")
	command.Dir = dir
	command.Env = append(env, shopmodules.TokenEnv+"="+token, shopmodules.SocketEnv+"="+shopmodules.Socket(root, id))
	if id == shopmodules.Assistant {
		path := filepath.Join(root, "ai-assistant.settings.json")
		if _, err := os.Lstat(path); os.IsNotExist(err) {
			if home, e := os.UserHomeDir(); e == nil {
				path = filepath.Join(home, ".omlx", "settings.json")
			}
		}
		command.Env = append(command.Env, "SHOP_AI_SETTINGS="+path)
	}
	if id == shopmodules.Configurator {
		command.Env = append(command.Env, shopmodules.DigestEnv+"="+entry.Digest)
	}
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	command.ExtraFiles = []*os.File{single}
	if application != nil {
		command.ExtraFiles = append(command.ExtraFiles, application)
	}
	command.Cancel = func() error { return command.Process.Signal(syscall.SIGTERM) }
	command.WaitDelay = waitDelay
	err = command.Run()
	if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
		return nil
	}
	return err
}
