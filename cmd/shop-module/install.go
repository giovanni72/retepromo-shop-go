package main

import (
	"context"
	"crypto/ed25519"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"

	"app/internal/deploymentdb"
	"app/internal/releasefeed"
	"app/internal/shopmodules"
)

func install(root, artifact, expected string, signers []ed25519.PublicKey) error {
	lease, err := shopmodules.Init(root)
	if err != nil {
		return err
	}
	defer lease.Close()
	entries, err := shopmodules.Load(root)
	if err != nil {
		return err
	}
	archive, err := regular(artifact)
	if err != nil {
		return err
	}
	defer archive.Close()
	scratch, info, err := shopmodules.StagePackage(root, archive, expected, signers)
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)
	if err := os.Mkdir(filepath.Join(root, info.ID), 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	module, err := shopmodules.LockModule(root, info.ID)
	if err != nil {
		return err
	}
	defer module.Close()
	index := slices.IndexFunc(entries, func(entry shopmodules.Entry) bool { return entry.ID == info.ID })
	entry := shopmodules.Entry{ID: info.ID, Version: info.Version, Digest: info.Digest}
	if index >= 0 {
		active := entries[index]
		if active.Digest == entry.Digest {
			if _, err := shopmodules.VerifyEntry(root, active); err != nil {
				return err
			}
			return printJSON(active)
		}
		if releasefeed.CompareVersion(entry.Version, active.Version) <= 0 {
			return errors.New("l’aggiornamento richiede una versione del modulo successiva")
		}
		entry.Enabled, entry.Settings = active.Enabled, active.Settings
		entry.Installation = active.InstallationID()
	} else {
		entry.Installation, err = shopmodules.NewInstallationID()
		if err != nil {
			return err
		}
	}
	if err := shopmodules.CheckPackage(scratch, info, entry); err != nil {
		return err
	}
	if err := shopmodules.PublishPackage(root, scratch, entry); err != nil {
		return err
	}
	if index >= 0 {
		entries[index] = entry
	} else {
		entries = append(entries, entry)
	}
	if err := shopmodules.Save(root, entries); err != nil {
		return err
	}
	return printJSON(entry)
}

func enable(root, id, path string, enabled bool) error {
	lease, err := shopmodules.Lock(root, true, false)
	if err != nil {
		return err
	}
	defer lease.Close()
	entries, err := shopmodules.Load(root)
	if err != nil {
		return err
	}
	index := slices.IndexFunc(entries, func(entry shopmodules.Entry) bool { return entry.ID == id })
	if index < 0 {
		return errors.New("modulo non installato")
	}
	module, err := shopmodules.LockModule(root, id)
	if err != nil {
		return err
	}
	defer module.Close()
	entry := &entries[index]
	if enabled {
		if shopmodules.Capability(id) == shopmodules.PaymentGateway {
			binding, err := shopmodules.BindSettings(root, *entry, path)
			if err != nil {
				return err
			}
			if entry.Enabled && !reflect.DeepEqual(entry.Settings, binding) {
				return errors.New("disabilita il modulo prima di cambiare il conto di pagamento")
			}
			entry.Settings = binding
		} else {
			info, err := shopmodules.VerifyEntry(root, *entry)
			if err != nil {
				return err
			}
			if err := shopmodules.VerifyDescriptor(shopmodules.Directory(root, *entry), info.Descriptor); err != nil {
				return err
			}
		}
		if err := shopmodules.EnsureToken(root, id); err != nil {
			return err
		}
	}
	if !enabled && entry.Enabled && shopmodules.Capability(id) == shopmodules.PaymentGateway {
		address := os.Getenv("DB_WRITE_URL")
		if address == "" {
			address = os.Getenv("DATABASE_URL")
		}
		if err := deploymentdb.CheckPaymentWork(context.Background(), address, id); err != nil {
			return err
		}
	}
	entry.Enabled = enabled
	return shopmodules.Save(root, entries)
}
