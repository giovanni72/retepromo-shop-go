package shops

import (
	"strings"

	"go.laravel.com/web"

	"app/internal/shopmodules"
	"app/internal/shops"
	"app/models"
	"app/services"
	"app/support/adminaccess"
)

type AI struct{}
type AIPreview struct{}
type aiStore struct {
	Domain    string `json:"domain"`
	Reference string `json:"reference"`
}

func (s aiStore) settings(r *web.Request) (shops.AISettings, error) {
	svc := services.From(r)
	if len(s.Domain) > 253 || len(s.Reference) != 32 || svc.Network == nil || svc.Managed || !svc.AIReady(r) {
		return shops.AISettings{}, shops.ErrDomain
	}
	return svc.Network.AISettings(r, s.Domain, s.Reference)
}

func (AI) Show(r *web.Request) *web.Response {
	in, err := r.Query[aiStore]()
	if err != nil {
		return web.Fail(err)
	}
	current, err := in.settings(r)
	if err != nil {
		return web.Abort(404)
	}
	return web.JSON(current).WithHeader("Cache-Control", "no-store")
}

func (AI) Update(r *web.Request) *web.Response {
	f, err := r.Bind[struct {
		Domain    string `json:"domain"`
		Reference string `json:"reference"`
		Password  string `json:"password"`
		Model     string `json:"model"`
		Version   *int64 `json:"version"`
		Revision  *int64 `json:"revision"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	in := shopmodules.AIInput{Model: f.Model}
	if !in.Valid() || len(f.Password) > 1024 || f.Version == nil || f.Revision == nil {
		return web.Abort(422)
	}
	current, err := (aiStore{f.Domain, f.Reference}).settings(r)
	if err != nil {
		return web.Abort(404)
	}
	if *f.Version != current.Version || *f.Revision != current.Revision {
		return web.Abort(409)
	}
	user := models.CurrentUser(r)
	if err = adminaccess.ConfirmOwner(r, user, f.Password); err != nil {
		return web.Fail(err)
	}
	svc := services.From(r)
	if _, err = svc.ModuleAI.Generate(r, in); err != nil || !svc.AIReady(r) {
		return web.Abort(503)
	}
	current.Model = f.Model
	saved, err := svc.Network.SaveAI(r, f.Domain, f.Reference, current, user.ID)
	if err != nil {
		return web.Abort(409)
	}
	return web.JSON(saved).WithHeader("Cache-Control", "no-store")
}

func (AIPreview) Store(r *web.Request) *web.Response {
	f, err := r.Bind[struct {
		Domain    string `json:"domain"`
		Reference string `json:"reference"`
		Product   string `json:"product"`
		Version   *int64 `json:"version"`
		Revision  *int64 `json:"revision"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	scope := aiStore{f.Domain, f.Reference}
	current, err := scope.settings(r)
	if err != nil {
		return web.Abort(404)
	}
	if f.Version == nil || f.Revision == nil || current.Version != *f.Version || current.Revision != *f.Revision {
		return web.Abort(409)
	}
	in := shopmodules.AIInput{Model: current.Model, Product: strings.TrimSpace(f.Product)}
	if !in.Valid() || in.Product == "" {
		return web.Abort(422)
	}
	out, err := services.From(r).ModuleAI.Generate(r, in)
	if err != nil {
		return web.Abort(503)
	}
	if latest, err := scope.settings(r); err != nil || latest != current {
		return web.Abort(409)
	}
	return web.JSON(out).WithHeader("Cache-Control", "no-store")
}
