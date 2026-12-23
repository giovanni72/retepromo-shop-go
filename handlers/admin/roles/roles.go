package roles

import (
	"context"
	"errors"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/operationlog"
)

type roleRow struct {
	adminaccess.Role
	Assigned  int64 `json:"assigned"`
	Editable  bool  `json:"editable" db:"-"`
	Protected bool  `json:"protected" db:"-"`
}

func Index(r *web.Request) *web.Response {
	actor := adminaccess.Current(r)
	roles, err := adminaccess.Roles.Select("id", "name", "permissions", "revision").
		SelectRaw("(SELECT count(*) FROM users WHERE admin_role_id = admin_roles.id) AS assigned").
		OrderBy("id").Get[roleRow](r)
	if err != nil {
		return web.Fail(err)
	}
	for i := range roles {
		row := &roles[i]
		row.Protected = row.Owner()
		row.Editable = actor.Has(adminaccess.RolesWrite) && !row.Owner() && actor.MayGrant(row.Role)
	}
	templates, err := actor.Templates(r)
	if err != nil {
		return web.Fail(err)
	}
	areas, actions := adminaccess.Labels(r)
	return inertia.Render("Admin/Access/Roles", inertia.Props{
		"templates": templates,
		"roles":     roles, "areas": areas, "actions": actions, "grantable": actor.Keys(),
	})
}

func Store(r *web.Request) *web.Response { return save(r, 0) }

func Update(r *web.Request) *web.Response {
	id, err := r.PathInt("role")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	return save(r, id)
}

func save(r *web.Request, id int64) *web.Response {
	var input struct {
		Name        string                   `json:"name"`
		Permissions []adminaccess.Permission `json:"permissions"`
		Revision    *int64                   `json:"revision"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	var invalid validation.Errors
	catalog.CheckText(r, &invalid, "name", input.Name, 100, true, false)
	if len(invalid) != 0 {
		return web.InvalidErrors(invalid)
	}
	permissions, err := adminaccess.NormalizePermissions(r, input.Permissions)
	if err != nil {
		return web.Fail(err)
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		actor, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.RolesWrite)
		if err != nil {
			return err
		}
		next := adminaccess.Role{ID: id, Name: input.Name, Permissions: db.NewJSON(permissions)}
		if !actor.MayGrant(next) {
			return web.Errorf(403, "%s", lang.Get(r, "The role includes permissions you cannot grant."))
		}
		values := db.Values{"name": next.Name, "permissions": next.Permissions}
		if id == 0 {
			count, err := adminaccess.Roles.Count(ctx)
			if err != nil {
				return err
			}
			if count >= 100 {
				return catalog.Invalid("name", lang.Get(r, "You have reached the limit of 100 roles."))
			}
			return adminaccess.Roles.Insert(ctx, values)
		}
		current, err := editable(ctx, actor, id, input.Revision)
		if err != nil {
			return err
		}
		values["revision"] = current.Revision + 1
		if _, err := adminaccess.Roles.WhereEq("id", id).Update(ctx, values); err != nil {
			return err
		}
		// Older migrations appended keys without sorting them.
		slices.Sort(current.Permissions.V)
		if !slices.Equal(slices.Compact(current.Permissions.V), permissions) {
			_, err = adminaccess.Users.WhereEq("admin_role_id", id).Update(ctx, db.Values{"admin_access_version": db.Raw("admin_access_version + 1")})
		}
		return err
	})
	if db.IsUniqueViolation(err) {
		return web.Invalid("name", lang.Get(r, "There is already a role with this name."))
	}
	return saved(r, err)
}

func Destroy(r *web.Request) *web.Response {
	id, err := r.PathInt("role")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	var input struct {
		Revision *int64 `json:"revision"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		actor, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.RolesWrite)
		if err != nil {
			return err
		}
		if _, err := editable(ctx, actor, id, input.Revision); err != nil {
			return err
		}
		assigned, err := adminaccess.Users.WhereEq("admin_role_id", id).Exists(ctx)
		if err != nil {
			return err
		}
		if assigned {
			return catalog.Invalid("revision", lang.Get(r, "The role is assigned to one or more administrators."))
		}
		_, err = adminaccess.Roles.WhereEq("id", id).Delete(ctx)
		return err
	})
	return saved(r, err)
}

func editable(ctx context.Context, actor adminaccess.Role, id int64, revision *int64) (adminaccess.Role, error) {
	role, err := adminaccess.Roles.Find[adminaccess.Role](ctx, id)
	if err != nil {
		return role, err
	}
	if role.Owner() || !actor.MayGrant(role) {
		return role, web.Errorf(403, "%s", lang.Get(ctx, "This role is protected."))
	}
	if revision == nil || *revision != role.Revision {
		return role, catalog.Invalid("revision", lang.Get(ctx, "The role has changed. Reopen the change and try again."))
	}
	return role, nil
}

func saved(r *web.Request, err error) *web.Response {
	if err != nil {
		var failure interface{ SQLState() string }
		if errors.As(err, &failure) && failure.SQLState() == "23503" {
			return web.Invalid("revision", lang.Get(r, "The role is assigned to one or more administrators."))
		}
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Up-to-date administrative roles."))
	return web.RedirectRoute("settings.roles")
}
