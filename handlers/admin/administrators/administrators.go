package administrators

import (
	"context"
	"errors"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/operationlog"
)

type entry struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	RoleID   int64  `json:"role_id"`
	RoleName string `json:"role_name"`
	Active   bool   `json:"active"`
	Revision int64  `json:"revision"`
}

func Index(r *web.Request) *web.Response {
	actor := adminaccess.Current(r)
	rows, err := db.Table("users AS u").WhereEq("u.is_admin", true).
		Join("admin_roles AS role", "role.id", "=", "u.admin_role_id").
		Select("u.id", "u.name", "u.email", "u.admin_role_id AS role_id", "role.name AS role_name",
			"u.admin_active AS active", "u.admin_access_version AS revision").OrderBy("u.name").OrderBy("u.id").
		Paginate[entry](r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}
	active, err := adminaccess.Users.WhereEq("is_admin", true).WhereEq("admin_active", true).Count(r)
	if err != nil {
		return web.Fail(err)
	}
	roles, err := adminaccess.Roles.OrderBy("name").OrderBy("id").Get[adminaccess.Role](r)
	if err != nil {
		return web.Fail(err)
	}
	type roleChoice struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	assignable := []roleChoice{}
	if actor.Has(adminaccess.UsersWrite) {
		for _, role := range roles {
			if actor.MayGrant(role) {
				assignable = append(assignable, roleChoice{role.ID, role.Name})
			}
		}
	}
	return inertia.Render("Admin/Access/Administrators", inertia.Props{"administrators": rows.WithQueryString(), "active": active, "roles": assignable})
}

type createInput struct {
	Name     string `json:"name"`
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
	RoleID   int64  `json:"role_id"`
}

func (input *createInput) Rules() validation.Rules {
	return validation.For(input, rule.Field(&input.Name, rule.Required, rule.Max(255)),
		rule.Field(&input.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&input.Password, rule.Required, rule.Min(12), hash.Password),
		rule.Field(&input.RoleID, rule.Min(1)))
}

func Store(r *web.Request) *web.Response {
	input, err := r.Validate[createInput]()
	if err != nil {
		return web.Fail(err)
	}
	hashed, err := hash.Make(r, input.Password)
	if err != nil {
		return web.Fail(err)
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		actor, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.UsersWrite)
		if err != nil {
			return err
		}
		if err := assignable(ctx, actor, input.RoleID); err != nil {
			return err
		}
		user := models.User{Name: strings.TrimSpace(input.Name), Email: input.Email, Password: hashed, IsAdmin: true,
			AdminActive: true, AdminRoleID: &input.RoleID}
		return model.Create(ctx, &user)
	})
	if db.IsUniqueViolation(err) {
		return web.Invalid("email", lang.Get(r, "There is already a user with this email address."))
	}
	return saved(r, err)
}

func Update(r *web.Request) *web.Response {
	id, err := r.PathInt("administrator")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	var input struct {
		RoleID   int64  `json:"role_id"`
		Active   *bool  `json:"active"`
		Revision *int64 `json:"revision"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if input.Active == nil || input.Revision == nil {
		return web.Invalid("revision", lang.Get(r, "Reopen the administrator and try again."))
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		actor, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.UsersWrite)
		if err != nil {
			return err
		}
		user, err := adminaccess.Users.WhereEq("is_admin", true).Find[models.User](ctx, id)
		if err != nil {
			return err
		}
		if err := assignable(ctx, actor, *user.AdminRoleID); err != nil {
			return err
		}
		if err := assignable(ctx, actor, input.RoleID); err != nil {
			return err
		}
		if *input.Revision != user.AdminAccessVersion {
			return catalog.Invalid("revision", lang.Get(r, "Access has changed. Reopen the change and try again."))
		}
		if user.AdminActive == *input.Active && *user.AdminRoleID == input.RoleID {
			return nil
		}
		if *user.AdminRoleID == models.OwnerRoleID && user.AdminActive {
			count, err := adminaccess.Users.WhereEq("admin_role_id", models.OwnerRoleID).WhereEq("admin_active", true).Count(ctx)
			if err != nil {
				return err
			}
			if count < 2 {
				return catalog.Invalid("active", lang.Get(r, "You have to stay at least an active owner."))
			}
		}
		return model.Update(ctx, &user, db.Values{"admin_role_id": input.RoleID, "admin_active": *input.Active,
			"admin_access_version": user.AdminAccessVersion + 1, "remember_token": nil})
	})
	return saved(r, err)
}

func assignable(ctx context.Context, actor adminaccess.Role, id int64) error {
	role, err := adminaccess.Roles.Find[adminaccess.Role](ctx, id)
	var missing *db.NotFoundError
	if errors.As(err, &missing) {
		return catalog.Invalid("role_id", lang.Get(ctx, "Choose a role available."))
	}
	if err != nil {
		return err
	}
	return auth.Allow(actor.MayGrant(role))
}

func saved(r *web.Request, err error) *web.Response {
	if catalog.Constraint(err) == "shop_limit_admins" {
		return web.Invalid("role_id", lang.Get(r, "Limit administrators of the plan reached. Disable another account or request an additional place."))
	}
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Updated administrative access."))
	return web.RedirectRoute("settings.administrators")
}
