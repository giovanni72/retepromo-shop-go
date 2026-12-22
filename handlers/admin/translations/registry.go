package translations

import (
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/operationlog"
	"app/support/shoplocale"
	"context"
	"encoding/json"
	"go.laravel.com/db"
	"go.laravel.com/web"
)

type Registry struct{}
type snapshot struct {
	Version     *int64              `json:"version"`
	Definitions shoplocale.Registry `json:"definitions"`
	Import      bool                `json:"import"`
}

func (Registry) Update(r *web.Request) *web.Response {
	input, err := r.Bind[snapshot]()
	if err != nil {
		return web.Fail(err)
	}
	if services.From(r).Managed && !input.Import {
		return web.Abort(403)
	}
	if input.Version == nil || input.Definitions == nil || len(input.Definitions) > 100 {
		return web.Invalid("definitions", "Verifica il registro.")
	}
	for code, d := range input.Definitions {
		if !shoplocale.Dynamic(code) || !d.Valid() || input.Import && d.State == "draft" {
			return web.Invalid("definitions", "Verifica codice, nome, stato e lingua di riserva.")
		}
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		role, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.SettingsWrite)
		if err != nil {
			return err
		}
		if !role.Owner() {
			return catalog.Invalid("definitions", "Operazione riservata al titolare.")
		}
		current, err := shoplocale.Load(ctx)
		if err != nil {
			return err
		}
		defs := current.Definitions()
		for k, v := range input.Definitions {
			defs[k] = v
		}
		if len(defs) > 100 {
			return catalog.Invalid("definitions", "Massimo 100 lingue aggiuntive.")
		}
		raw, err := json.Marshal(defs)
		if err != nil {
			return err
		}
		n, err := db.Table("store_identity").WhereEq("id", 1).WhereEq("locale_revision", *input.Version).Update(ctx, db.Values{"language_registry": string(raw), "locale_revision": *input.Version + 1})
		if err == nil && n == 0 {
			return catalog.Invalid("definitions", "Registro aggiornato. Ricarica la pagina.")
		}
		return err
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/admin/settings/translations")
}
