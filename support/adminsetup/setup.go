package adminsetup

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"app/models"
	"app/support/shoplocale"
	"app/support/storecontent"
)

const CodeLength = 43
const CompletedHeader = "X-Retepromo-Setup-Completed"
const ValidFor = time.Hour

var (
	ErrClosed = errors.New("configurazione iniziale non disponibile")
	ErrCode   = errors.New("il codice di configurazione non è valido")
	ErrEmail  = errors.New("esiste già un utente con questo indirizzo email")
)

var stateTable = db.Table("admin_setup").WhereEq("id", 1)

type state struct {
	Completed   bool
	TokenDigest *string `json:"-"`
	ExpiresAt   *time.Time
}

type Owner struct {
	Name     string `json:"name"`
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
	Locale   string `json:"-"`
}

type Installation struct {
	Central              bool
	InformationTemplates []storecontent.Template
	Managed, Assisted    bool
	Owner
	StoreName string
	Languages shoplocale.Languages
	Demo      bool
}

func Completed(ctx context.Context) (bool, error) {
	return stateTable.Value[bool](db.Writer(ctx), "completed")
}

func Available(ctx context.Context) (bool, error) {
	pending, err := stateTable.WhereEq("completed", false).Where("expires_at", ">", date.Now(ctx)).Exists(db.Writer(ctx))
	if err != nil || !pending {
		return false, err
	}
	admin, err := hasAdministrator(ctx)
	return !admin, err
}

func IssueCode(ctx context.Context) (string, error) {
	return IssueFor(ctx, ValidFor)
}
func IssueFor(ctx context.Context, lifetime time.Duration) (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	code := base64.RawURLEncoding.EncodeToString(raw[:])
	err := db.Transaction(ctx, func(ctx context.Context) error {
		current, err := stateTable.LockForUpdate().First[state](ctx)
		if err != nil {
			return err
		}
		if err := requireFresh(ctx, current); err != nil {
			return err
		}
		_, err = stateTable.Update(ctx, db.Values{"token_digest": digest(code), "expires_at": date.Now(ctx).Add(lifetime)})
		return err
	})
	if err != nil {
		return "", err
	}
	return code, nil
}

func Complete(ctx context.Context, code string, input Installation) (err error) {
	var assets demoMedia
	defer func() {
		if cleanupErr := assets.removeUnregistered(ctx); cleanupErr != nil {
			err = errors.Join(err, cleanupErr)
		}
	}()
	err = db.Transaction(ctx, func(ctx context.Context) error {
		current, err := stateTable.LockForUpdate().First[state](ctx)
		if err != nil {
			return err
		}
		if err := requireFresh(ctx, current); err != nil {
			return err
		}
		if current.ExpiresAt == nil || !current.ExpiresAt.After(date.Now(ctx)) {
			return ErrClosed
		}
		if current.TokenDigest == nil || subtle.ConstantTimeCompare([]byte(*current.TokenDigest), []byte(digest(code))) != 1 {
			return ErrCode
		}
		ownerID, err := createOwner(ctx, input.Owner)
		if err != nil {
			return err
		}
		if err := saveStore(ctx, input); err != nil {
			return err
		}
		if !input.Central {
			if err := storecontent.Initialize(ctx, input.InformationTemplates); err != nil {
				return err
			}
		}
		if input.Demo {
			if err := installDemo(ctx, &assets); err != nil {
				return err
			}
		}
		if input.Managed {
			var demoThrough int64
			if input.Demo {
				demoThrough, err = db.Table("catalog_products").OrderByDesc("id").Value[int64](ctx, "id")
				if err != nil {
					return err
				}
			}
			if err := db.Table("shop_first_steps").Insert(ctx, db.Values{"owner_id": ownerID, "assisted": input.Assisted, "demo_through": demoThrough}); err != nil {
				return err
			}
		}
		return closeSetup(ctx)
	})
	if err == nil {
		assets = nil
	}
	return err
}

func CreateOwnerFromConsole(ctx context.Context, owner Owner, templates []storecontent.Template) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		current, err := stateTable.LockForUpdate().First[state](ctx)
		if err != nil {
			return err
		}
		if !current.Completed && templates != nil {
			hasOwner, err := hasAdministrator(ctx)
			if err != nil {
				return err
			}
			if !hasOwner {
				if err := storecontent.Initialize(ctx, templates); err != nil {
					return err
				}
			}
		}
		if _, err := createOwner(ctx, owner); err != nil {
			return err
		}
		return closeSetup(ctx)
	})
}

func requireFresh(ctx context.Context, current state) error {
	if current.Completed {
		return ErrClosed
	}
	exists, err := hasAdministrator(ctx)
	if err != nil {
		return err
	}
	if exists {
		return ErrClosed
	}
	return nil
}

func hasAdministrator(ctx context.Context) (bool, error) {
	return db.Table("users").WhereEq("is_admin", true).Exists(db.Writer(ctx))
}

func digest(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

func closeSetup(ctx context.Context) error {
	_, err := stateTable.Update(ctx, db.Values{"completed": true, "token_digest": nil, "expires_at": nil})
	return err
}

func createOwner(ctx context.Context, owner Owner) (int64, error) {
	password, err := hash.Make(ctx, owner.Password)
	if err != nil {
		return 0, err
	}
	user := models.User{Name: owner.Name, Email: owner.Email, Password: password, IsAdmin: true,
		AdminRoleID: new(models.OwnerRoleID), AdminActive: true, AdminLocale: owner.Locale}
	err = model.Create(ctx, &user)
	if db.IsUniqueViolation(err) {
		return 0, ErrEmail
	}
	return user.ID, err
}

func saveStore(ctx context.Context, input Installation) error {
	store, err := storecontent.IdentityTable.LockForUpdate().Find[storecontent.Identity](ctx, 1)
	if err != nil {
		return err
	}
	changes := storecontent.LanguageChanges(input.Languages, store.LocaleRevision+1)
	changes["name"] = input.StoreName
	changes["revision"] = db.Raw("revision + 1")
	_, err = storecontent.IdentityTable.WhereEq("id", 1).Update(ctx, changes)
	return err
}
