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
	var actor int64
	if resource == "admin_login" || resource == "admin_logout" {
		actor = accountID
	}
	return recordAccess(ctx, resource, accountID, actor)
}

func CustomerAssistance(ctx context.Context, resource string, customerID int64) error {
	actor, _ := ctx.Value(actorKey{}).(int64)
	return recordAccess(ctx, resource, customerID, actor)
}

func recordAccess(ctx context.Context, resource string, accountID, actor int64) error {
	values := db.Values{"area": "access", "resource": resource, "resource_key": strconv.FormatInt(accountID, 10), "action": "INSERT", "created_at": date.Now(ctx)}
	if actor > 0 {
		values["administrator_id"] = actor
	}
	if support, ok := ctx.Value(supportKey{}).(Support); ok {
		values["support"] = db.NewJSON(support)
	}
	return db.Transaction(ctx, func(tx context.Context) error { return db.Table("operation_events").Insert(tx, values) })
}
