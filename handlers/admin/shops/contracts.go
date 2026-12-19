package shops

import (
	"encoding/hex"
	"errors"
	"strings"

	"go.laravel.com/web"

	"app/internal/mediaquota"
	"app/internal/shops"
	"app/models"
	"app/services"
	"app/support/adminaccess"
)

type Contracts struct{}

func (Contracts) Store(r *web.Request) *web.Response {
	input, err := r.Bind[struct {
		Domain    string         `json:"domain"`
		Reference string         `json:"reference"`
		Password  string         `json:"password"`
		Contract  shops.Contract `json:"contract"`
		Renew     bool           `json:"renew"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if len(input.Domain) > 253 || len(input.Reference) != 32 || len(input.Password) > 1024 {
		return web.Abort(422)
	}
	user := models.CurrentUser(r)
	if err = adminaccess.ConfirmOwner(r, user, input.Password); err != nil {
		return web.Fail(err)
	}
	c, err := services.From(r).Network.SaveContract(r, input.Domain, input.Reference, input.Contract, input.Renew, user.ID)
	if errors.Is(err, mediaquota.ErrPolicy) {
		return web.Invalid("contract", mediaquota.ErrPolicy.Error())
	}
	if errors.Is(err, shops.ErrContract) {
		return web.Invalid("contract", err.Error())
	}
	if err != nil {
		return web.Invalid("domain", "Scheda non aggiornata. Ricarica l’elenco.")
	}
	return web.JSON(c).WithHeader("Cache-Control", "no-store")
}

type MediaUsage struct{}

func (MediaUsage) Index(r *web.Request) *web.Response {
	q, err := r.Query[struct {
		References string `json:"references"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if len(q.References) > 20*33-1 {
		return web.Abort(422)
	}
	refs := make(map[string]bool)
	for ref := range strings.SplitSeq(q.References, ",") {
		if len(ref) != 32 || refs[ref] {
			return web.Abort(422)
		}
		if _, err := hex.DecodeString(ref); err != nil {
			return web.Abort(422)
		}
		refs[ref] = true
	}
	return web.JSON(services.From(r).Network.MediaSpaces(r, refs)).WithHeader("Cache-Control", "no-store")
}

func (MediaUsage) Show(r *web.Request) *web.Response {
	q, err := r.Query[struct {
		Domain    string `json:"domain"`
		Reference string `json:"reference"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	size, err := services.From(r).Network.MediaUsage(r, q.Domain, q.Reference)
	if err != nil {
		return web.Abort(503)
	}
	return web.JSON(map[string]int64{"bytes": size}).WithHeader("Cache-Control", "no-store")
}
