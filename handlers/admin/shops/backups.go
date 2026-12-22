package shops

import (
	"app/internal/shops"
	"app/models"
	"app/services"
	"app/support/adminaccess"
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
	if input.Domain == "" || len(input.Domain) > 253 || len(input.Password) > 1024 || len(input.Archive) > 256 {
		return web.Abort(422)
	}
	user := models.CurrentUser(r)
	if err = adminaccess.ConfirmOwner(r, user, input.Password); err != nil {
		return web.Fail(err)
	}
	n := services.From(r).Network
	name := input.Archive
	if input.Restore {
		err = n.Restore(r, input.Domain, name, user.ID)
	} else {
		name, err = n.Snapshot(r, input.Domain, input.Reference, user.ID)
	}
	if err == shops.ErrRestart {
		return web.Invalid("archive", "Backup creato in deleted-backups/"+name+". Il negozio non è ripartito. Consulta lo storico.")
	}
	if err != nil {
		return web.Invalid("archive", "Operazione non completata. Verifica dominio, destinazione libera, archivio, chiave e versioni dei moduli.")
	}
	return web.JSON(map[string]string{"archive": name}).WithHeader("Cache-Control", "no-store")
}
