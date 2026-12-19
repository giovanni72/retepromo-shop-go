package adminaccess

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

const SupportKey = "central_support"
const supportTTL = 5 * time.Minute

type Support struct {
	Session   string `json:"audit_session"`
	Actor     int64  `json:"actor"`
	ReturnURL string `json:"returnUrl"`
	Owner     int64  `json:"owner"`
	Version   int64  `json:"version"`
}

func supportKey(token string) string {
	return fmt.Sprintf("admin-support:%x", sha256.Sum256([]byte(token)))
}

const activeSupport = "admin-support:active-session"

func RevokeSupport(ctx context.Context) error { return cache.Forget(ctx, activeSupport) }
func validSupport(ctx context.Context, grant Support) bool {
	id, ok, err := cache.Get[string](ctx, activeSupport)
	return err == nil && ok && id != "" && grant.Session == id
}
func IssueSupport(ctx context.Context, actor int64, returnURL string) (string, error) {
	owner, err := model.Query[models.User]().
		Where("is_admin", "=", true).
		Where("admin_active", "=", true).
		Where("admin_role_id", "=", models.OwnerRoleID).
		OrderBy("id").First(db.Writer(ctx))
	if err != nil {
		return "", err
	}
	token := rand.Text()
	grant := Support{Session: rand.Text(), Actor: actor, ReturnURL: returnURL, Owner: owner.ID, Version: owner.AdminAccessVersion}
	if err := cache.Put(ctx, supportKey(token), grant, supportTTL); err != nil {
		return "", err
	}
	if err := cache.Put(ctx, activeSupport, grant.Session, 45*time.Minute); err != nil {
		return "", err
	}
	return token, nil
}

func RedeemSupport(ctx context.Context, token string) (Support, *models.User, error) {
	key := supportKey(token)
	grant, ok, err := cache.Get[Support](ctx, key)
	if err != nil || !ok || !validSupport(ctx, grant) {
		return Support{}, nil, err
	}
	// Pull reads and deletes separately. Only the atomic Add winner may sign in.
	won, err := cache.Add(ctx, key+":used", true, supportTTL)
	if err != nil || !won {
		return Support{}, nil, err
	}
	owner, err := models.AdminUsers{}.Find(db.Writer(ctx), fmt.Sprint(grant.Owner))
	if err != nil || !owner.CanAccessAdmin() || *owner.AdminRoleID != models.OwnerRoleID || owner.AdminAccessVersion != grant.Version {
		return Support{}, nil, err
	}
	return grant, owner, nil
}

func CurrentSupport(r *web.Request) (Support, bool) {
	return r.Session().Value[Support](SupportKey)
}

type supportContextKey struct{}

// The user provider runs before the admin role middleware.
func RestoreSupport(r *web.Request, next web.Next) *web.Response {
	grant, ok := CurrentSupport(r)
	if !ok {
		return next(r)
	}
	if !validSupport(r, grant) {
		r.Session().Invalidate()
		return web.Abort(401)
	}
	return next(r.WithContext(context.WithValue(r.Context(), supportContextKey{}, grant)))
}

func SupportsOwner(ctx context.Context, user *models.User) bool {
	grant, ok := ctx.Value(supportContextKey{}).(Support)
	return ok && grant.Actor > 0 && user.CanAccessAdmin() && *user.AdminRoleID == models.OwnerRoleID &&
		grant.Owner == user.ID && grant.Version == user.AdminAccessVersion
}

func LogoutInvalidSession(r *web.Request) error {
	if _, ok := CurrentSupport(r); ok {
		return auth.LogoutCurrentDevice(r)
	}
	return auth.Logout(r)
}
