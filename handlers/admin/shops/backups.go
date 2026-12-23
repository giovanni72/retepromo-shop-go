package shops

import (
	"app/internal/shops"
	"app/models"
	"app/services"
	"app/support/adminaccess"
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
		return web.Invalid("archive", fmt.Sprintf(lang.Get(r, "Backup created in deleted-backups/%s. The store did not restart. Check the history."), name))
	}
	if err != nil {
		return web.Invalid("archive", lang.Get(r, "Non-completed operation. Domain verification, free destination, archive, key and module versions."))
	}
	return web.JSON(map[string]string{"archive": name}).WithHeader("Cache-Control", "no-store")
}
