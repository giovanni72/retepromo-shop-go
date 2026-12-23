package modulepackages

import (
	"errors"
	"net/http"

	"go.laravel.com/lang"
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
	if err := installation.RequirePanel(r); err != nil {
		return web.Fail(err)
	}
	var input struct {
		Package *web.Upload `json:"package"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if input.Package == nil || input.Package.Size == 0 || input.Package.Size > MaxUploadBytes {
		return web.Invalid("package", lang.Get(r, "Select a module package signed up to 128 MB."))
	}
	owner := installation.PreviewOwner(r, models.CurrentUser(r))
	if owner == "" {
		return web.Abort(http.StatusForbidden)
	}
	file, err := input.Package.Open()
	if err != nil {
		return web.Invalid("package", lang.Get(r, "The package loaded is not readable."))
	}
	defer file.Close()
	preview, err := releaseagent.PreviewModulePackage(r, services.From(r).Updates.Socket, owner, file)
	switch {
	case errors.Is(err, releaseagent.ErrPackageRejected):
		return web.Invalid("package", lang.Get(r, "The package is damaged, has an unauthorized signature or is intended for another platform."))
	case errors.Is(err, releaseagent.ErrConflict):
		return web.Invalid("package", lang.Get(r, "You need a newer version of a managed module, try again when the supervisor is free."))
	case err != nil:
		return web.Invalid("package", lang.Get(r, "Package supervisor is not available."))
	default:
		current, err := moduleinstall.Load(r)
		if err != nil {
			return web.Fail(err)
		}
		if err := current.RequirePanel(r); err != nil {
			return web.Fail(err)
		}
		if current.Revision != installation.Revision {
			return web.Invalid("package", lang.Get(r, "The installation mode has changed. Check again the package."))
		}
		return web.JSON(preview).WithHeader("Cache-Control", "no-store")
	}
}
