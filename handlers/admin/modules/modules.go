package modules

import (
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/internal/shopmodules"
	"app/services"
	"app/support/adminaccess"
	"app/support/moduleinstall"
)

func Index(r *web.Request) *web.Response {
	owner := adminaccess.Current(r).Owner()
	inventory := services.From(r).ModuleInventory(r, owner)
	if owner {
		impact, err := db.SelectOne[services.ConfiguratorImpact](db.Writer(r), `
 SELECT count(DISTINCT i.cart_id) AS carts, count(DISTINCT (i.cart_id,i.configuration_id)) AS groups
 FROM shop_cart_items i JOIN shop_carts c ON c.id=i.cart_id
 WHERE i.configuration_id <> '' AND (c.customer_id IS NOT NULL OR c.expires_at > ?)`, date.Now(r))
		if err != nil {
			return web.Fail(err)
		}
		inventory.ConfiguratorImpact = &impact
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
	return inertia.Render("Admin/Modules", inertia.Props{"inventory": inventory, "labels": shopmodules.Labels()}).WithHeader("Cache-Control", "no-store")
}
