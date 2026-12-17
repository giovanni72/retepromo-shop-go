package listeners

import (
	"context"

	"go.laravel.com/auth"

	"app/models"
	"app/support/operationlog"
)

func AdminLoggedIn(ctx context.Context, e auth.LoggedIn[models.User]) error {
	return operationlog.AdminAccess(ctx, "admin_login", e.User.ID)
}
func AdminLoggedOut(ctx context.Context, e auth.LoggedOut[models.User]) error {
	return operationlog.AdminAccess(ctx, "admin_logout", e.User.ID)
}
func AdminResetLink(ctx context.Context, e auth.PasswordResetLinkSent[models.User]) error {
	return operationlog.AdminAccess(ctx, "admin_reset_link", e.User.ID)
}
func AdminReset(ctx context.Context, e auth.PasswordReset[models.User]) error {
	return operationlog.AdminAccess(ctx, "admin_password_reset", e.User.ID)
}
