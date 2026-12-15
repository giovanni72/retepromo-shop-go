package shops

import (
	"errors"
	"slices"

	"go.laravel.com/web"

	"app/internal/shops"
	"app/models"
	"app/services"
	"app/support/adminaccess"
)

type Modules struct{}
type Deletions struct{}
type moduleAssignment struct {
	Domain    string   `json:"domain"`
	Reference string   `json:"reference"`
	Password  string   `json:"password"`
	Modules   []string `json:"modules"`
}
type deletion struct {
	Domain       string `json:"domain"`
	Reference    string `json:"reference"`
	Password     string `json:"password"`
	Confirmation string `json:"confirmation"`
	Backup       string `json:"backup"`
}

func (Modules) Store(r *web.Request) *web.Response {
	svc := services.From(r)
	if svc.Network == nil {
		return web.Abort(404)
	}
	f, err := r.Bind[moduleAssignment]()
	if err != nil {
		return web.Fail(err)
	}
	allowed := svc.AvailableModules()
	if len(f.Modules) == 0 || len(f.Modules) > len(allowed) || len(f.Domain) > 253 || len(f.Reference) != 32 || len(f.Password) > 1024 {
		return web.Invalid("modules", "Controlla il negozio e i moduli selezionati.")
	}
	if err = adminaccess.ConfirmOwner(r, models.CurrentUser(r), f.Password); err != nil {
		return web.Fail(err)
	}
	for _, id := range f.Modules {
		if !slices.Contains(allowed, id) || !svc.ModuleReady(r, id) {
			return web.Invalid("modules", "Seleziona solo moduli disponibili nel centrale.")
		}
	}
	ids, err := svc.Network.AddModules(r, f.Domain, f.Reference, f.Modules)
	if err != nil {
		return web.Invalid("modules", "Assegnazione non riuscita. Ricarica l’elenco dei negozi.")
	}
	return web.JSON(map[string]any{"modules": ids}).WithHeader("Cache-Control", "no-store")
}

func (Deletions) Store(r *web.Request) *web.Response {
	svc := services.From(r)
	if svc.Network == nil {
		return web.Abort(404)
	}
	f, err := r.Bind[deletion]()
	if err != nil {
		return web.Fail(err)
	}
	if f.Domain == "" || len(f.Domain) > 253 || len(f.Reference) != 32 || f.Domain != f.Confirmation || len(f.Password) > 1024 {
		return web.Invalid("confirmation", "Digita il dominio esatto del negozio.")
	}
	if err = adminaccess.ConfirmOwner(r, models.CurrentUser(r), f.Password); err != nil {
		return web.Fail(err)
	}
	backup, err := svc.Network.Remove(r, f.Domain, f.Reference, f.Backup)
	if errors.Is(err, shops.ErrBackup) {
		return web.Invalid("backup", "Backup non completato. Eliminazione annullata. Verifica spazio, file e strumenti PostgreSQL.")
	}
	if errors.Is(err, shops.ErrDamagedArchive) {
		return web.Invalid("backup", "Backup mancante o modificato. Ripristina la copia originale prima di proseguire.")
	}
	if errors.Is(err, shops.ErrPending) {
		return web.Invalid("domain", "Eliminazione in sospeso. Ricarica l’elenco e riprendi l’operazione.")
	}
	if err != nil {
		return web.Invalid("domain", "Impossibile eliminare il negozio. Ricarica l’elenco e verifica i dati.")
	}
	return web.JSON(map[string]string{"backup": backup}).WithHeader("Cache-Control", "no-store")
}
