package mediamaintenance

import (
	"errors"
	"net/http"

	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/support/adminaccess"
	"app/support/media"
)

func Index(r *web.Request) *web.Response {
	run, err := media.LatestMaintenance(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(run).WithHeader("Cache-Control", "no-store")
}

func Store(r *web.Request) *web.Response {
	var input struct {
		Kind    media.MaintenanceKind `json:"kind"`
		Confirm bool                  `json:"confirm"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if !input.Kind.Valid() || (media.LibraryOwner(r) != 0 && input.Kind != media.MaintenancePurge) {
		return web.Invalid("kind", lang.Get(r, "Choose a maintenance operation."))
	}
	if !input.Confirm {
		return web.Invalid("confirm", lang.Get(r, "Confirm the maintenance operation."))
	}
	run, err := media.StartMaintenance(r, input.Kind, adminaccess.MediaPurgeGuard(r))
	if errors.Is(err, media.ErrMaintenanceActive) {
		return web.Invalid("kind", lang.Get(r, "Wait for the current operation to finish."))
	}
	if err != nil {
		return web.Fail(err)
	}
	return adminaccess.MediaOperationResponse(r, web.JSON(run).WithStatus(http.StatusAccepted))
}
