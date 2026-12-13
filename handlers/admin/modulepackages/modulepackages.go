package modulepackages

import (
	"errors"
	"net/http"

	"go.laravel.com/web"

	"app/internal/releaseagent"
	"app/models"
	"app/services"
	"app/support/moduleinstall"
)

const MaxUploadBytes = 128 << 20

func UploadLimits() web.Limits {
	return web.Limits{Uploads: MaxUploadBytes + (64 << 10), Files: 1}
}

func Store(r *web.Request) *web.Response {
	installation, err := moduleinstall.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := installation.RequirePanel(); err != nil {
		return web.Fail(err)
	}
	var input struct {
		Package *web.Upload `json:"package"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if input.Package == nil || input.Package.Size == 0 || input.Package.Size > MaxUploadBytes {
		return web.Invalid("package", "Seleziona un pacchetto modulo firmato fino a 128 MB.")
	}
	owner := installation.PreviewOwner(r, models.CurrentUser(r))
	if owner == "" {
		return web.Abort(http.StatusForbidden)
	}
	file, err := input.Package.Open()
	if err != nil {
		return web.Invalid("package", "Il pacchetto caricato non è leggibile.")
	}
	defer file.Close()
	preview, err := releaseagent.PreviewModulePackage(r, services.From(r).Updates.Socket, owner, file)
	switch {
	case errors.Is(err, releaseagent.ErrPackageRejected):
		return web.Invalid("package", "Il pacchetto è danneggiato, ha una firma non autorizzata o è destinato a un’altra piattaforma.")
	case errors.Is(err, releaseagent.ErrConflict):
		return web.Invalid("package", "Serve una versione più recente di un modulo gestito. Riprova quando il supervisore è libero.")
	case err != nil:
		return web.Invalid("package", "Il supervisore dei pacchetti non è disponibile.")
	default:
		current, err := moduleinstall.Load(r)
		if err != nil {
			return web.Fail(err)
		}
		if err := current.RequirePanel(); err != nil {
			return web.Fail(err)
		}
		if current.Revision != installation.Revision {
			return web.Invalid("package", "La modalità di installazione è cambiata. Verifica di nuovo il pacchetto.")
		}
		return web.JSON(preview).WithHeader("Cache-Control", "no-store")
	}
}
