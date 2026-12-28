package shops

import (
	"app/internal/storagebox"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"go.laravel.com/web"
)

type StorageAccounts struct{}

func (StorageAccounts) Store(r *web.Request) *web.Response {
	in, e := r.Bind[struct {
		Password string            `json:"password"`
		Node     string            `json:"node"`
		Action   storagebox.Action `json:"action"`
	}]()
	if e != nil {
		return web.Fail(e)
	}
	n := services.From(r).Network
	if n == nil || !n.ControlsBackups() {
		return web.Abort(404)
	}
	if in.Node == "" || len(in.Node) > 48 || !in.Action.Valid() || len(in.Password) > 1024 {
		return web.Abort(422)
	}
	user := models.CurrentUser(r)
	if e = adminaccess.ConfirmOwner(r, user, in.Password); e != nil {
		return web.Fail(e)
	}
	if !lockStorage(in.Node) {
		return web.Abort(409)
	}
	defer storageOperations.Delete(in.Node)
	if in.Action.Operation == "replace" {
		return web.Abort(422)
	}
	if in.Action.Operation == "prepare" {
		if !lockStorage(installerStorageLock) {
			return web.Abort(409)
		}
		defer storageOperations.Delete(installerStorageLock)
		if code := checkStorageTarget(r, n, in.Node, in.Action.Account, false, ""); code != "" {
			return web.JSON(storagebox.AccountStatus{Error: code}).WithHeader("Cache-Control", "no-store")
		}
	}
	s, e := n.StorageAccount(r, in.Node, in.Action, user.ID)
	if e != nil {
		return web.Abort(409)
	}
	outcome := "ok"
	if s.Error != "" {
		outcome = "errore"
	}
	n.Record(in.Node, user.ID, "Storage Box", in.Action.Operation+" · "+outcome)
	return web.JSON(s).WithHeader("Cache-Control", "no-store")
}
