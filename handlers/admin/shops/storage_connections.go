package shops

import (
	"app/internal/shops"
	"app/internal/storagebox"
	"app/internal/vps"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"context"
	"go.laravel.com/web"
	"os"
)

type StorageConnections struct{}

func usedStorageUser(user, node string, nodes []shops.Node, jobs map[string]vps.Job) bool {
	for _, other := range nodes {
		s := other.Resources.Account
		if other.ID == node || s == nil {
			continue
		}
		if s.Active != nil && s.Active.User == user || s.Pending != nil && s.Pending.User == user {
			return true
		}
	}
	for _, j := range jobs {
		if j.State != "done" && j.ID != node && j.Storage != nil && j.Storage.User == user && j.State != "cancelled" && j.State != "lost" && j.State != "retired" {
			return true
		}
	}
	return false
}

func sameStorageTarget(s *storagebox.AccountStatus, a storagebox.Account, replace string) bool {
	if s.Pending != nil && s.Pending.Account != a {
		return false
	}
	if s.Active != nil {
		return replace == s.Active.ID && s.Active.User != a.User && s.Active.Recipient == a.Recipient
	}
	return replace == "" && (s.Disconnected == nil || s.Disconnected.Recipient == a.Recipient)
}
func checkStorageTarget(ctx context.Context, n *shops.Network, node string, a storagebox.Account, automatic bool, replace string) string {
	if !a.Valid() {
		return "invalid"
	}
	nodes, e := n.Nodes(ctx)
	if e != nil {
		return "profile"
	}
	var jobs map[string]vps.Job
	if os.Getenv("VPS_INSTALLER_SOCKET") != "" {
		result := vps.Call(ctx, vps.Request{Action: "status"})
		if result.Error != "" {
			return "unavailable"
		}
		jobs = result.Jobs
	}
	if usedStorageUser(a.User, node, nodes, jobs) {
		return "duplicate"
	}
	if node != "" {
		found := false
		for _, item := range nodes {
			if item.ID != node {
				continue
			}
			found = true
			s := item.Resources.Account
			if !item.Online || s == nil || s.Error != "" {
				return "unavailable"
			}
			if automatic && !sameStorageTarget(s, a, replace) {
				return "stale"
			}
			if automatic && s.Disconnected != nil {
				return ""
			}
		}
		if !found {
			return "unavailable"
		}
	}
	if automatic && replace == "" {
		if _, e = n.BackupPolicy(); e != nil {
			return "profile"
		}
		if n.KeepStorageRecipient(ctx, a) != nil {
			return "recipient"
		}
	}
	return ""
}

func (StorageConnections) Store(r *web.Request) *web.Response {
	in, e := r.Bind[struct {
		Replace   string `json:"replace"`
		Node      string `json:"node"`
		User      string `json:"user"`
		Recipient string `json:"recipient"`
		Password  string `json:"password"`
		Owner     string `json:"current_password"`
	}]()
	if e != nil || in.Node == "" || len(in.Node) > 48 || len(in.Owner) > 1024 || !storagebox.ValidPassword(in.Password) {
		return web.Abort(422)
	}
	n := services.From(r).Network
	if n == nil || !n.ControlsBackups() {
		return web.Abort(404)
	}
	owner := models.CurrentUser(r)
	if e = adminaccess.ConfirmOwner(r, owner, in.Owner); e != nil {
		return web.Fail(e)
	}
	if !lockStorage(in.Node) {
		return web.Abort(409)
	}
	defer storageOperations.Delete(in.Node)
	if !lockStorage(installerStorageLock) {
		return web.Abort(409)
	}
	defer storageOperations.Delete(installerStorageLock)
	a := storagebox.Account{User: in.User, Host: in.User + ".your-storagebox.de", Recipient: in.Recipient}
	status := storagebox.AccountStatus{}
	if code := checkStorageTarget(r, n, in.Node, a, true, in.Replace); code != "" {
		status.Error = code
	} else {
		status = n.ConnectStorage(r, in.Node, a, in.Password, owner.ID, in.Replace)
	}
	outcome := status.Error
	if outcome == "" {
		outcome = "ok"
	}
	n.Record(in.Node, owner.ID, "Storage Box", "connect · "+outcome)
	return web.JSON(status).WithHeader("Cache-Control", "no-store")
}
