package shops

import (
	"app/internal/storagebox"
	"context"
)

// Read the current profile directly. Inventory can lag behind a rotation or cancellation.
func (n *Network) PendingStorage(ctx context.Context, id string) *storagebox.Profile {
	if !n.ControlsBackups() || !nodeAlias.MatchString(id) {
		return nil
	}
	if id == "local" {
		if n.account.Node != "local" {
			return nil
		}
		s := n.account.Status()
		if s.Error != "" {
			return nil
		}
		return s.Pending
	}
	peer, ok := n.activePeers()[id]
	if !ok {
		return nil
	}
	reply, err := peer.Call(ctx, Command{Action: "status"}, nil, nil)
	s := reply.Resources.Account
	if err != nil || s == nil || s.Error != "" {
		return nil
	}
	return s.Pending
}
