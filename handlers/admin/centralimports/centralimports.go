package centralimports

import (
	"context"
	"net/http"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/catalogimport"
)

type filters struct {
	Search string `json:"q"`
	After  int64  `json:"after"`
}

type input struct {
	ID      int64  `json:"id"`
	Action  string `json:"action"`
	Markup  int    `json:"markup"`
	Stock   bool   `json:"stock"`
	Images  bool   `json:"images"`
	Prices  bool   `json:"prices"`
	Restore bool   `json:"restore"`
}

func Index(r *web.Request) *web.Response {
	svc := services.From(r)
	if !svc.CentralEnabled() {
		return web.Abort(http.StatusNotFound)
	}
	if svc.ModuleCentral.Ready(r) != nil {
		return web.Abort(503)
	}
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}
	f.Search = strings.TrimSpace(f.Search)
	if len(f.Search) > 240 || f.After < 0 {
		return web.Invalid("q", "Controlla i filtri.")
	}
	rows, more, err := svc.Offers(r, f.Search, f.After)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Catalog/Central", inertia.Props{"items": rows, "more": more, "search": f.Search, "after": f.After})
}

func Store(r *web.Request) *web.Response {
	svc := services.From(r)
	if !svc.CentralEnabled() {
		return web.Abort(404)
	}
	f, err := r.Bind[input]()
	if err != nil {
		return web.Fail(err)
	}
	if f.ID <= 0 || f.Markup < 0 || f.Markup > 1000 || (f.Action != "import" && f.Action != "sync") || (f.Action == "sync" && !f.Images && !f.Prices && !f.Stock) || (f.Restore && (!f.Images || f.Action != "sync")) {
		return web.Invalid("id", "Controlla prodotto, campi e ricarico.")
	}
	if svc.ModuleCentral.Ready(r) != nil {
		return web.Abort(503)
	}
	p, err := svc.Offer(r, f.ID, f.Markup)
	if err != nil {
		return web.Invalid("id", "Prodotto non disponibile. Controlla immagini e ricarico.")
	}
	if !svc.CentralEnabled() {
		return web.Abort(404)
	}
	created := false
	err = db.Transaction(r, func(ctx context.Context) error {
		role, e := adminaccess.CheckActor(ctx, adminaccess.ProductsWrite)
		if e != nil {
			return e
		}
		if f.Restore && !role.Has(adminaccess.MediaRead) {
			return catalog.Invalid("restore", "Serve il permesso di lettura dei media.")
		}
		if f.Action == "sync" {
			return p.Sync(ctx, catalogimport.SyncOptions{Images: f.Images, Stock: f.Stock, Prices: f.Prices, Restore: f.Restore})
		}
		_, created, e = p.Import(ctx)
		return e
	})
	if err != nil {
		return web.Invalid("id", "Operazione annullata. Verifica permessi, codici, varianti, valuta e modalità IVA.")
	}
	return web.JSON(map[string]bool{"created": created}).WithHeader("Cache-Control", "no-store")
}
