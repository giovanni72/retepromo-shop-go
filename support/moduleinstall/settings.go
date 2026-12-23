package moduleinstall

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/storecontent"
)

const (
	Panel = "panel"
	CLI   = "cli"
)

type Settings struct {
	Mode     string `json:"mode" db:"module_install_mode"`
	Revision int64  `json:"revision" db:"module_install_revision"`
}

type Input struct {
	Mode     string `json:"mode"`
	Revision *int64 `json:"revision"`
	Password string `json:"password,omitempty"`
}

func Load(ctx context.Context) (Settings, error) {
	return query().Find[Settings](db.Writer(ctx), 1)
}

func query() *db.Query {
	return storecontent.IdentityTable.Select("id", "module_install_mode", "module_install_revision")
}

func (s Settings) RequirePanel(ctx context.Context) error {
	if s.Mode != Panel {
		return auth.Deny(lang.Get(ctx, "Installing packages from the panel is disabled."))
	}
	return nil
}

func (s Settings) PreviewOwner(r *web.Request, user *models.User) string {
	binding := adminaccess.SessionBinding(r, user)
	if binding == "" || s.Revision == 0 {
		return binding
	}
	sum := sha256.Sum256(fmt.Appendf(nil, "module-preview:%d:%s", s.Revision, binding))
	return hex.EncodeToString(sum[:])
}

func Save(ctx context.Context, user *models.User, input Input) error {
	if input.Mode != Panel && input.Mode != CLI {
		return catalog.Invalid("mode", lang.Get(ctx, "Select an available installation mode."))
	}
	current, err := query().LockForUpdate().Find[Settings](ctx, 1)
	if err != nil {
		return err
	}
	if input.Revision == nil || *input.Revision != current.Revision {
		return catalog.Invalid("revision", lang.Get(ctx, "The installation mode changed. Reopen the settings."))
	}
	if current.Mode == input.Mode {
		return nil
	}
	if len(input.Password) == 0 || len(input.Password) > 1024 {
		return catalog.Invalid("password", lang.Get(ctx, "Enter the owner’s current password."))
	}
	if err := adminaccess.ConfirmOwner(ctx, user, input.Password); err != nil {
		return err
	}
	_, err = storecontent.IdentityTable.WhereEq("id", 1).Update(ctx, db.Values{
		"module_install_mode": input.Mode, "module_install_revision": current.Revision + 1,
	})
	return err
}

func WithOwner(ctx context.Context, user *models.User, password string, action func(context.Context, Settings) error) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := adminaccess.ConfirmOwner(ctx, user, password); err != nil {
			return err
		}
		settings, err := query().SharedLock().Find[Settings](ctx, 1)
		if err != nil {
			return err
		}
		return action(ctx, settings)
	})
}
