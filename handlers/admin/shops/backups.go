package shops

import (
	"app/internal/shops"
	"app/internal/storagebox"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"errors"
	"fmt"
	"go.laravel.com/lang"
	"go.laravel.com/web"
)

type Backups struct{}

func (Backups) Store(r *web.Request) *web.Response {
	input, err := r.Bind[struct {
		Domain    string `json:"domain"`
		Reference string `json:"reference"`
		Password  string `json:"password"`
		Archive   string `json:"archive"`
		Restore   bool   `json:"restore"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if input.Domain == "" || len(input.Domain) > 253 || len(input.Password) > 1024 || len(input.Archive) > 256 || len(input.Reference) > 128 {
		return web.Abort(422)
	}
	user := models.CurrentUser(r)
	if err = adminaccess.ConfirmOwner(r, user, input.Password); err != nil {
		return web.Fail(err)
	}
	n := services.From(r).Network
	b, e := n.StartBackup(r, user.ID, input.Domain, input.Reference, input.Archive, input.Restore)
	if errors.Is(e, storagebox.ErrBusy) {
		return web.Invalid("archive", lang.Get(r, "A manual backup or restore is already running."))
	}
	if e != nil {
		return web.Invalid("archive", lang.Get(r, "Non-completed operation. Domain verification, free destination, archive, key and module versions."))
	}
	return web.JSON(b).WithHeader("Cache-Control", "no-store")
}

func (Backups) Show(r *web.Request) *web.Response {
	b, e := services.From(r).Network.LastBackup(r, models.CurrentUser(r).ID)
	if e != nil {
		return web.Abort(503)
	}
	return web.JSON(b).WithHeader("Cache-Control", "no-store")
}

func (Backups) Destroy(r *web.Request) *web.Response {
	input, e := r.Bind[struct {
		ID string `json:"id"`
	}]()
	if e != nil {
		return web.Fail(e)
	}
	if !services.From(r).Network.CancelBackup(models.CurrentUser(r).ID, input.ID) {
		return web.Abort(409)
	}
	return web.JSON(true)
}

type BackupPolicies struct{}

func (BackupPolicies) Update(r *web.Request) *web.Response {
	input, e := r.Bind[struct {
		Password string             `json:"password"`
		Policy   shops.BackupPolicy `json:"policy"`
	}]()
	if e != nil {
		return web.Fail(e)
	}
	n := services.From(r).Network
	if n == nil || !n.ControlsBackups() {
		return web.Abort(404)
	}
	if !input.Policy.Valid() || len(input.Password) > 1024 {
		return web.Abort(422)
	}
	user := models.CurrentUser(r)
	if e = adminaccess.ConfirmOwner(r, user, input.Password); e != nil {
		return web.Fail(e)
	}
	if e = n.SetBackupPolicy(input.Policy); e != nil {
		return web.Fail(e)
	}
	n.Record("@central", user.ID, "Strategia backup aggiornata", fmt.Sprintf("%+v", input.Policy))
	return web.JSON(input.Policy).WithHeader("Cache-Control", "no-store")
}
