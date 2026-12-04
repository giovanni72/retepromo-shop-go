package modulepublishers

import (
	"errors"
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/releaseagent"
	"app/internal/releasefeed"
	"app/models"
	"app/services"
	"app/support/adminaccess"
)

type newPublisher struct {
	releaseagent.PublisherKey
	Password string `json:"password"`
}

func (f *newPublisher) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.PublicKey, rule.Required, rule.Max(4096)),
		rule.Field(&f.Password, rule.Required, rule.Max(1024)),
	)
}

type revokePublisher struct {
	Password string `json:"password"`
}

func (f *revokePublisher) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Password, rule.Required, rule.Max(1024)))
}

func Store(r *web.Request) *web.Response {
	input, err := r.Validate[newPublisher]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := releasefeed.ParsePublicKey([]byte(input.PublicKey)); err != nil {
		return web.Invalid("public_key", "Incolla una chiave pubblica Ed25519 in formato PEM.")
	}
	if err := adminaccess.ConfirmOwner(r, models.CurrentUser(r), input.Password); err != nil {
		return web.Fail(err)
	}
	return updated(r, releaseagent.TrustPublisher(r, services.From(r).Updates.Socket, input.PublisherKey))
}

func Destroy(r *web.Request) *web.Response {
	fingerprint := r.PathValue("fingerprint")
	if !releasefeed.ValidDigest(fingerprint) {
		return web.Abort(http.StatusNotFound)
	}
	input, err := r.Validate[revokePublisher]()
	if err != nil {
		return web.Fail(err)
	}
	if err := adminaccess.ConfirmOwner(r, models.CurrentUser(r), input.Password); err != nil {
		return web.Fail(err)
	}
	return updated(r, releaseagent.RevokePublisher(r, services.From(r).Updates.Socket,
		releaseagent.PublisherFingerprint{Fingerprint: fingerprint}))
}

func updated(r *web.Request, err error) *web.Response {
	switch {
	case errors.Is(err, releaseagent.ErrPublisherKey):
		return web.Invalid("public_key", "La chiave pubblica del firmatario non è valida.")
	case errors.Is(err, releaseagent.ErrConflict):
		return web.Invalid("public_key", "Il firmatario non è disponibile o è stato raggiunto il limite del registro.")
	case err != nil:
		return web.Invalid("public_key", "La gestione dei firmatari dal pannello non è disponibile.")
	default:
		if r.ExpectsJSON() {
			return web.NoContent().WithHeader("Cache-Control", "no-store")
		}
		return web.RedirectRoute("modules")
	}
}
