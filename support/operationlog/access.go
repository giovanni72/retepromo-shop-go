package operationlog

import (
	"context"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/db"
)

// A reset request identifies the target account, not the person making it.
func AdminAccess(ctx context.Context, resource string, accountID int64) error {
	if accountID <= 0 {
		return nil
	}
	values := db.Values{"area": "access", "resource": resource, "resource_key": strconv.FormatInt(accountID, 10), "action": "INSERT", "created_at": date.Now(ctx)}
	if resource == "admin_login" || resource == "admin_logout" {
		values["administrator_id"] = accountID
	}
	if support, ok := ctx.Value(supportKey{}).(Support); ok {
		values["support"] = db.NewJSON(support)
	}
	return db.Transaction(ctx, func(tx context.Context) error { return db.Table("operation_events").Insert(tx, values) })
}
