package shops

import (
	"errors"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/internal/shopmodules"
	"app/internal/shops"
	"app/models"
	"app/services"
	"app/support/adminaccess"
)

type AI struct{}
type AIPreview struct{}

func (AI) Edit(*web.Request) *web.Response {
	return inertia.Render("Admin/Settings/AI").WithHeader("Cache-Control", "no-store")
}

type AITarget struct {
	Domain     string `json:"domain"`
	Reference  string `json:"reference"`
	Node       string `json:"node"`
	Generation int64  `json:"generation"`
}

func (in AITarget) run(r *web.Request, cmd shops.AICommand) *web.Response {
	svc := services.From(r)
	if svc.Network == nil || svc.Managed || len(in.Domain) > 253 || len(in.Node) > 48 {
		return web.Abort(404)
	}
	if in.Domain == shops.CatalogAI {
		if in.Node != "" || in.Reference != "" || in.Generation != 0 {
			return web.Abort(404)
		}
	} else if len(in.Reference) != 32 {
		return web.Abort(404)
	}
	result, err := svc.Network.RunAI(r, shops.Administration{Domain: in.Domain, Reference: in.Reference, Node: in.Node, Generation: in.Generation, AI: &cmd}, models.CurrentUser(r).ID)
	switch {
	case errors.Is(err, shops.ErrRevision):
		return web.Abort(409)
	case errors.Is(err, shopmodules.ErrAI), errors.Is(err, shops.ErrNode):
		return web.Abort(503)
	case err != nil:
		return web.Abort(404)
	}
	if cmd.Operation == "stats" {
		if result.Stats == nil {
			return web.Abort(503)
		}
		return web.JSON(result.Stats).WithHeader("Cache-Control", "no-store")
	}
	if cmd.Operation == "preview" {
		return web.JSON(result.Output).WithHeader("Cache-Control", "no-store")
	}
	return web.JSON(result.Settings).WithHeader("Cache-Control", "no-store")
}

func (AI) Show(r *web.Request) *web.Response {
	in, err := r.Query[struct {
		AITarget
		Stats bool `json:"stats"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if in.Stats {
		return in.run(r, shops.AICommand{Operation: "stats"})
	}
	return in.run(r, shops.AICommand{Operation: "load"})
}

type AIChange struct {
	AITarget
	Version  *int64 `json:"version"`
	Revision *int64 `json:"revision"`
}

func (AI) Update(r *web.Request) *web.Response {
	f, err := r.Bind[struct {
		AIChange
		Password string                      `json:"password"`
		Model    string                      `json:"model"`
		Policy   shopmodules.InferencePolicy `json:"policy"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if !f.Policy.Valid() || !(shopmodules.AIInput{Model: f.Model}).Valid() || len(f.Password) > 1024 || f.Version == nil || f.Revision == nil {
		return web.Abort(422)
	}
	if err = adminaccess.ConfirmOwner(r, models.CurrentUser(r), f.Password); err != nil {
		return web.Fail(err)
	}
	return f.run(r, shops.AICommand{Operation: "save", Settings: shops.AISettings{Model: f.Model, Policy: f.Policy, Version: *f.Version, Revision: *f.Revision}})
}

func (AIPreview) Store(r *web.Request) *web.Response {
	f, err := r.Bind[struct {
		AIChange
		Product string `json:"product"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	// Remote previews use the worker of the assigned node.
	if (f.Node == "" || f.Node == "local") && !services.From(r).AIReady(r) {
		return web.Abort(404)
	}
	f.Product = strings.TrimSpace(f.Product)
	if f.Product == "" || len(f.Product) > 1200 {
		return web.Abort(422)
	}
	if f.Version == nil || f.Revision == nil {
		return web.Abort(409)
	}
	return f.run(r, shops.AICommand{Operation: "preview", Settings: shops.AISettings{Version: *f.Version, Revision: *f.Revision}, Product: f.Product})
}
