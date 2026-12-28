package shops

import (
	"context"
	"time"

	"app/internal/storagebox"
)

func (n *Network) currentVault() vault {
	if v := n.managedVault.Load(); v != nil {
		return *v
	}
	return n.repository
}

func (n *Network) configureStorage(ctx context.Context, a storagebox.Action) *storagebox.AccountStatus {
	if n.account.Node == "" {
		return &storagebox.AccountStatus{Error: "unmanaged"}
	}
	if !n.accountMu.TryLock() {
		return &storagebox.AccountStatus{Error: "busy"}
	}
	defer n.accountMu.Unlock()
	status := n.account.Apply(ctx, a)
	if a.Operation == "disconnect" {
		_, v, e := n.account.Active()
		if e == nil && v.Disconnected() {
			n.managedVault.Store(&v)
			n.box.Store(nil)
		}
	}
	if a.Operation == "activate" {
		p, v, e := n.account.Active()
		if e != nil || p == nil || p.ID != a.ID {
			if status.Error != "" {
				return &status
			}
			return &storagebox.AccountStatus{Error: "profile"}
		}
		n.managedVault.Store(&v)
		n.box.Store(nil)
		select {
		case n.vaultReady <- struct{}{}:
		default:
		}
	}
	return &status
}

func (n *Network) StorageAccount(ctx context.Context, id string, a storagebox.Action, actor int64) (*storagebox.AccountStatus, error) {
	if !n.ControlsBackups() || !nodeAlias.MatchString(id) || !a.Valid() || actor < 1 {
		return nil, ErrNode
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	n.membership.RLock()
	defer n.membership.RUnlock()
	var policy *BackupPolicy
	if a.Operation == "activate" {
		p, e := n.BackupPolicy()
		if e != nil {
			return nil, e
		}
		policy = &p
	}
	if id == "local" {
		return n.configureStorage(ctx, a), nil
	}
	peer, ok := n.activePeers()[id]
	if !ok {
		return nil, ErrNode
	}
	reply, e := peer.Call(ctx, Command{Action: "storage-account", Reference: id, Account: &a, Actor: actor, Policy: policy}, nil, nil)
	if e != nil || reply.Account == nil {
		return nil, ErrNode
	}
	return reply.Account, nil
}
