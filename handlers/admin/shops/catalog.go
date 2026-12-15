package shops

import (
	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/support/adminaccess"
)

type Catalog struct{}

type catalogAccess struct {
	Reference string `json:"reference"`
	Domain    string `json:"domain"`
	Password  string `json:"password"`
	Enabled   *bool  `json:"enabled"`
}

func (Catalog) Store(r *web.Request) *web.Response {
	svc := services.From(r)
	if svc.Network == nil {
		return web.Abort(404)
	}
	f, err := r.Bind[catalogAccess]()
	if err != nil {
		return web.Fail(err)
	}
	if len(f.Reference) != 32 || f.Enabled == nil || len(f.Domain) > 253 || len(f.Password) > 1024 {
		return web.Invalid("domain", "Controlla i dati del negozio.")
	}
	if err = adminaccess.ConfirmOwner(r, models.CurrentUser(r), f.Password); err != nil {
		return web.Fail(err)
	}
	if *f.Enabled && (svc.ModuleCentral == nil || svc.ModuleCentral.Ready(r) != nil) {
		return web.Invalid("enabled", "Attiva il modulo Catalogo centrale prima di assegnarlo.")
	}
	if err = svc.Network.SetCatalog(r, f.Domain, f.Reference, *f.Enabled); err != nil {
		return web.Invalid("domain", "Assegnazione non riuscita. Ricarica l’elenco dei negozi.")
	}
	return web.JSON(map[string]bool{"enabled": *f.Enabled}).WithHeader("Cache-Control", "no-store")
}
