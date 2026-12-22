package modulepublishers

import (
	"errors"
	"net/http"

	"go.laravel.com/lang"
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
		return web.Invalid("public_key", lang.Get(r, "Paste a public key Ed25519 in PEM format."))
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
		return web.Invalid("public_key", lang.Get(r, "The public key to the signatory is not valid."))
	case errors.Is(err, releaseagent.ErrConflict):
		return web.Invalid("public_key", lang.Get(r, "The signatory is not available or has been reached the limit of the register."))
	case err != nil:
		return web.Invalid("public_key", lang.Get(r, "The management of the signatories from the panel is not available."))
	default:
		if r.ExpectsJSON() {
			return web.NoContent().WithHeader("Cache-Control", "no-store")
		}
		return web.RedirectRoute("modules")
	}
}
