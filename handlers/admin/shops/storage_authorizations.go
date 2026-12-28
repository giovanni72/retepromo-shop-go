package shops

import (
	"app/internal/storagebox"
	"app/internal/vps"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"go.laravel.com/web"
	"sync"
)

type StorageAuthorizations struct{}

// Keep the pending key stable during an interactive authorization or profile change.
const installerStorageLock = "installer:storage"

var storageOperations sync.Map

func lockStorage(node string) bool {
	_, busy := storageOperations.LoadOrStore(node, struct{}{})
	return !busy
}

type authorizationRequest struct {
	Node          string `json:"node"`
	Installer     bool   `json:"installer"`
	User          string `json:"user"`
	PublicKey     string `json:"publicKey"`
	Password      string `json:"password"`
	OwnerPassword string `json:"current_password"`
}

func (in *authorizationRequest) matches(p *storagebox.Profile) bool {
	return p != nil && p.User == in.User && p.PublicKey == in.PublicKey && p.Account.Valid()
}

func installerProfile(job vps.Job) *storagebox.Profile {
	if job.State != "paused" || job.Done != 4 || job.Retiring || job.Storage == nil || !storagebox.ValidPublicKey(job.StorageKey) {
		return nil
	}
	return &storagebox.Profile{Account: *job.Storage, PublicKey: job.StorageKey}
}

func (StorageAuthorizations) Store(r *web.Request) *web.Response {
	in, e := r.Bind[authorizationRequest]()
	if e != nil {
		return web.Abort(422)
	}
	n := services.From(r).Network
	if n == nil || !n.ControlsBackups() {
		return web.Abort(404)
	}
	if in.Node == "" || len(in.Node) > 48 || !storagebox.ValidPublicKey(in.PublicKey) || in.Password == "" || len(in.Password) > 1024 || len(in.OwnerPassword) > 1024 {
		return web.Abort(422)
	}
	owner := models.CurrentUser(r)
	if e = adminaccess.ConfirmOwner(r, owner, in.OwnerPassword); e != nil {
		return web.Fail(e)
	}
	lock := in.Node
	if in.Installer {
		lock = installerStorageLock
	}
	if !lockStorage(lock) {
		return web.Abort(409)
	}
	defer storageOperations.Delete(lock)
	var p *storagebox.Profile
	if in.Installer {
		j := vps.Call(r, vps.Request{Action: "status"}).Jobs[in.Node]
		if j.ID == in.Node {
			p = installerProfile(j)
		}
	} else {
		p = n.PendingStorage(r, in.Node)
	}
	if !in.matches(p) {
		return web.Abort(409)
	}
	code := "ok"
	if storagebox.Authorize(r, p.Account, p.PublicKey, in.Password) != nil {
		code = "authorization"
	}
	in.Password = ""
	in.OwnerPassword = ""
	out := map[string]any{}
	if code == "ok" && !in.Installer {
		status, err := n.StorageAccount(r, in.Node, storagebox.Action{Operation: "test", ID: p.ID}, owner.ID)
		if err != nil || status == nil || status.Error != "" || status.Pending == nil || status.Pending.ID != p.ID || status.Pending.Tested == nil {
			code = "sftp"
		} else {
			out["status"] = status
		}
	}
	n.Record(in.Node, owner.ID, "Storage Box", "SSH · "+code)
	out["result"] = code
	return web.JSON(out).WithHeader("Cache-Control", "no-store")
}
