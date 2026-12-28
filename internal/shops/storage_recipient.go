package shops

import (
	"context"
	"os"
	"path/filepath"

	"app/internal/diskatomic"
	"app/internal/storagebox"
)

// Only the public recovery recipient belongs on the central server.
func (n *Network) StorageRecipient() (string, error) {
	path := filepath.Join(n.root, "storage-recipient")
	b, e := os.ReadFile(path)
	if e == nil {
		if !storagebox.ValidRecipient(string(b)) {
			return "", ErrBackup
		}
		return string(b), nil
	}
	if !os.IsNotExist(e) {
		return "", e
	}
	if n.account.Node == "local" {
		p, v, e := n.account.Active()
		if e != nil {
			return "", e
		}
		if v.Disconnected() {
			p = n.account.Status().Disconnected
			if p == nil {
				return "", ErrBackup
			}
		}
		if p != nil {
			return p.Recipient, nil
		}
	}
	return "", nil
}

func (n *Network) KeepStorageRecipient(ctx context.Context, a storagebox.Account) error {
	current, e := n.StorageRecipient()
	if e != nil || !n.ControlsBackups() || !a.Valid() || current != "" && current != a.Recipient {
		return ErrBackup
	}
	if current != "" {
		return nil
	}
	if !a.CheckRecipient(ctx) {
		return ErrBackup
	}
	f, e := os.CreateTemp(n.root, ".recipient-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.WriteString(a.Recipient)
	if e == nil {
		e = f.Sync()
	}
	if closeErr := f.Close(); e == nil {
		e = closeErr
	}
	if e != nil {
		return e
	}
	if e = diskatomic.RenameNew(f.Name(), filepath.Join(n.root, "storage-recipient")); e != nil {
		return e
	}
	return diskatomic.SyncDir(n.root)
}
