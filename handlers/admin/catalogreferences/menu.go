package catalogreferences

import (
	"context"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/operationlog"
)

type StoreMenu struct{}

func (StoreMenu) Edit(r *web.Request) *web.Response {
	menu, err := catalog.ReadMenu(r)
	if err != nil {
		return web.Fail(err)
	}
	categories, err := catalog.NavigationCategories(r, "it", "", nil)
	if err != nil {
		return web.Fail(err)
	}
	svc := services.From(r)
	var template []catalog.MenuItem
	if svc.Managed {
		ctx, cancel := context.WithTimeout(r, 3*time.Second)
		defer cancel()
		template, err = svc.Central.Menu(ctx)
		if err != nil {
			template = nil
		}
	}
	return inertia.Render("Admin/Catalog/Menu", inertia.Props{"menu": menu, "categories": categories, "managed": svc.Managed, "templateItems": template})
}

func (StoreMenu) Update(r *web.Request) *web.Response {
	menu, err := r.Bind[catalog.Menu]()
	if err != nil {
		return web.Fail(err)
	}
	if menu.Items == nil || !menu.Valid() {
		return web.Invalid("items", lang.Get(r, "Check names, categories and links. Brands can appear only once."))
	}
	var changed int64
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.CheckActor(ctx, adminaccess.CategoriesWrite); err != nil {
			return err
		}
		n, err := db.Table("catalog_menu").WhereEq("id", 1).WhereEq("revision", menu.Revision).Update(ctx, db.Values{"revision": menu.Revision + 1, "items": db.NewJSON(menu.Items)})
		changed = n
		return err
	})
	if err != nil {
		return web.Fail(err)
	}
	if changed == 0 {
		return web.Invalid("items", lang.Get(r, "Menu changed elsewhere. Reload the page."))
	}
	return web.Redirect("/admin/catalog/menu")
}
