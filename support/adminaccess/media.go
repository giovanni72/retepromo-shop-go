package adminaccess

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/models"
	"app/support/media"
)

func MediaOperationResponse(r *web.Request, response *web.Response) *web.Response {
	if r.Prefers("application/json", "text/html") != "text/html" {
		return response
	}
	path := "/admin/media"
	if media.LibraryOwner(r) != 0 {
		path = "/admin/account/media"
	}
	query := r.URL.Query()
	filter := url.Values{}
	for _, key := range []string{"folder", "q", "trash", "sort", "format", "usage"} {
		if value := query.Get(key); value != "" {
			filter.Set(key, value)
		}
	}
	if len(filter) != 0 {
		path += "?" + filter.Encode()
	}
	return web.Redirect(path).WithStatus(http.StatusSeeOther)
}

func MediaWriteGuard(r *web.Request) func(context.Context) error {
	return mediaGuard(r, MediaWrite)
}
func MediaPurgeGuard(r *web.Request) func(context.Context) error { return mediaGuard(r, MediaPurge) }
func mediaGuard(r *web.Request, required Permission) func(context.Context) error {
	user := models.CurrentUser(r)
	owner := media.LibraryOwner(r)
	session := config.From(r).Session
	sessionID := r.Session().ID()
	return func(ctx context.Context) error {
		if user == nil {
			return auth.Allow(false)
		}
		if owner == 0 {
			if _, err := authorizeActor(ctx, user, required, false); err != nil {
				return err
			}
		} else {
			if user.ID != owner {
				return auth.Allow(false)
			}
			if _, err := lockedAccount(ctx, user, false); err != nil {
				return err
			}
		}
		if session.Driver != "database" {
			return nil
		}
		query := db.Table(session.Table).WhereEq("id", sessionID).
			WhereEq("user_id", strconv.FormatInt(user.ID, 10)).
			Where("last_activity", ">=", date.Now(ctx).Add(-session.Lifetime))
		if session.Connection != "" {
			// A separate session store cannot participate in the business transaction.
			ctx = db.Writer(db.Connection(ctx, session.Connection))
		} else {
			query = query.SharedLock()
		}
		_, err := query.Value[string](ctx, "id")
		if errors.Is(err, sql.ErrNoRows) {
			return auth.Allow(false)
		}
		return err
	}
}
