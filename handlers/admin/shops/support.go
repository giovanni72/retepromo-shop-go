package shops

import (
	"app/support/adminaccess"
	"log/slog"
	"strings"

	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/services"
)

type Support struct{}

type supportInput struct {
	Password  string `json:"password"`
	Reason    string `json:"reason"`
	Revoke    bool   `json:"revoke"`
	Domain    string `json:"domain"`
	Reference string `json:"reference"`
}

func (f *supportInput) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Password, rule.Required, rule.Max(1024)), rule.Field(&f.Reason, rule.Max(240)), rule.Field(&f.Domain, rule.Required, rule.Max(253)), rule.Field(&f.Reference, rule.Required, rule.Max(32)))
}

func (Support) Store(r *web.Request) *web.Response {
	input, err := r.Validate[supportInput]()
	if err != nil {
		return web.Fail(err)
	}
	if err = adminaccess.ConfirmOwner(r, models.CurrentUser(r), input.Password); err != nil {
		return web.Fail(err)
	}
	actor := models.CurrentUser(r).ID
	if input.Revoke {
		if err = services.From(r).Network.RevokeSupport(r, input.Domain, input.Reference); err != nil {
			return web.Invalid("domain", lang.Get(r, "Revoca couldn't."))
		}
		services.From(r).Network.Record(input.Domain, actor, "Assistenza revocata", "")
		slog.InfoContext(r, "assistenza revocata", "central_admin", actor, "shop", input.Domain)
		return web.JSON(map[string]bool{"revoked": true}).WithHeader("Cache-Control", "no-store")
	}
	if strings.TrimSpace(input.Reason) == "" {
		return web.Invalid("reason", lang.Get(r, "Indicates the reason for the intervention."))
	}
	target, err := services.From(r).Network.Support(r, input.Domain, input.Reference, actor)
	if err != nil {
		return web.Invalid("domain", lang.Get(r, "Update your list and check that the owner is active."))
	}
	services.From(r).Network.Record(input.Domain, actor, "Assistenza autorizzata", input.Reason)
	slog.InfoContext(r, "assistenza richiesta", "central_admin", actor, "shop", input.Domain)
	return web.JSON(map[string]string{"target": target}).
		WithHeader("Cache-Control", "no-store")
}
