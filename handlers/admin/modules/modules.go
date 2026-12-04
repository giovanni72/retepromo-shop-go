package modules

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/services"
	"app/support/adminaccess"
	"app/support/moduleinstall"
)

func Index(r *web.Request) *web.Response {
	owner := adminaccess.Current(r).Owner()
	inventory := services.From(r).ModuleInventory(r, owner)
	if owner {
		installation, err := moduleinstall.Load(r)
		if err != nil {
			return web.Fail(err)
		}
		inventory.Installation = installation.Mode
		if installation.Mode != moduleinstall.Panel {
			inventory.Packages = false
			if inventory.Job != nil && inventory.Job.Proposal.ChangesPackage() {
				inventory.Retry = nil
			}
		}
	}
	if r.ExpectsJSON() {
		return web.JSON(inventory).WithHeader("Cache-Control", "no-store")
	}
	return inertia.Render("Admin/Modules", inertia.Props{"inventory": inventory}).WithHeader("Cache-Control", "no-store")
}
