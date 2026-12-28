package shops

import (
	"app/internal/storagebox"
	"app/internal/vps"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"go.laravel.com/web"
)

type Installations struct{}

func (Installations) Store(r *web.Request) *web.Response {
	in, err := r.Bind[struct {
		Approval string      `json:"approval"`
		Box      string      `json:"current_password"`
		Password string      `json:"password"`
		Request  vps.Request `json:"request"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	owner := models.CurrentUser(r)
	scope := scopeFor(owner.ID, r.Session().ID(), in.Request)
	if in.Request.StoragePassword != "" || in.Box != "" && (in.Request.Action != "install" || in.Request.Confirm != "" || in.Request.Storage == nil || !storagebox.ValidPassword(in.Box)) {
		return web.Abort(422)
	}
	if in.Approval != "" {
		if in.Request.Confirm != "" || !consumeApproval(in.Approval, scope) {
			return web.Abort(409)
		}
	} else if err = adminaccess.ConfirmOwner(r, owner, in.Password); err != nil {
		return web.Fail(err)
	}
	n := services.From(r).Network
	action, id := in.Request.Action, in.Request.Confirm
	if action == "install" || action == "cancel" {
		if !lockStorage(installerStorageLock) {
			return web.Abort(409)
		}
		defer storageOperations.Delete(installerStorageLock)
	}
	if action == "install" && in.Request.Storage != nil {
		if id != "" || n == nil || !n.ControlsBackups() {
			return web.Abort(422)
		}
		if code := checkStorageTarget(r, n, "", *in.Request.Storage, in.Box != "", ""); code != "" {
			return web.JSON(vps.Result{Error: code}).WithHeader("Cache-Control", "no-store")
		}
		in.Request.StoragePassword = in.Box
	}
	if action == "reconnect" {
		result := vps.Result{Error: "attached"}
		if j, ok := vps.Call(r, vps.Request{Action: "status"}).Jobs[id]; ok && j.State == "done" && n.ReconnectInstalled(r, id) {
			result = vps.Result{Info: id}
			n.Record(id, models.CurrentUser(r).ID, "VPS", action)
		}
		return web.JSON(result).WithHeader("Cache-Control", "no-store")
	}
	if action == "lost" {
		j, ok := vps.Call(r, vps.Request{Action: "status"}).Jobs[id]
		if !ok || j.State != "done" || j.Fingerprint != in.Request.Fingerprint || !n.DisconnectLost(r, id) {
			return web.JSON(vps.Result{Error: "attached"}).WithHeader("Cache-Control", "no-store")
		}
	}
	if action == "cancel" && !n.Unregistered(r, id) || action == "retire" && !n.Detached(r, id) {
		return web.JSON(vps.Result{Error: "attached"}).WithHeader("Cache-Control", "no-store")
	}
	result := vps.Call(r, in.Request)
	if result.Error == "" && id == "" {
		switch action {
		case "identify":
			scope.action = "inspect"
			scope.fingerprint = result.Fingerprint
			result.Approval = issueApproval(scope)
		case "inspect":
			scope.action = "install"
			result.Approval = issueApproval(scope)
		}
	}
	if result.Error == "" && (action == "cancel" || action == "lost" || in.Request.Action == "install" || in.Request.Action == "retire") {
		n.Record(result.Info, models.CurrentUser(r).ID, "VPS", in.Request.Action)
	}
	return web.JSON(result).WithHeader("Cache-Control", "no-store")
}

func (Installations) Index(r *web.Request) *web.Response {
	return web.JSON(vps.Call(r, vps.Request{Action: "status"})).WithHeader("Cache-Control", "no-store")
}
