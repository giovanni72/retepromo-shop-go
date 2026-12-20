package adminaccess

import (
	"context"
	"crypto/rand"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/web"

	"app/models"
	"app/support/operationlog"
)

const customerGrantKey = "customer_grant"
const grantLifetime = time.Minute

type CustomerAccess struct {
	Grant                        string
	CustomerID, Version, AdminID int64
	AdminName                    string
	Expires                      time.Time
	Support                      Support
}

func IssueCustomerAccess(r *web.Request, c *models.Customer) string {
	grant := CustomerAccess{Grant: rand.Text(), CustomerID: c.ID, Version: c.AccessVersion, AdminID: models.CurrentUser(r).ID, Expires: date.Now(r).Add(grantLifetime)}
	r.Session().Put(customerGrantKey, grant)
	return grant.Grant
}

func CheckCustomerAccess(ctx context.Context, token, grant string, start bool) (CustomerAccess, bool) {
	var access CustomerAccess
	ok := checkPanel(ctx, token, func(r *web.Request, user *models.User) bool {
		saved, found := r.Session().Value[CustomerAccess](customerGrantKey)
		if !found || grant == "" || saved.Grant != grant || saved.AdminID != user.ID {
			return false
		}
		role, err := Load(r, user)
		if err != nil || !role.Has(CustomersActAs) {
			return false
		}
		if start {
			if !date.Now(r).Before(saved.Expires) {
				return false
			}
			won, err := cache.Add(r, "customer-access:"+grant, true, grantLifetime)
			if err != nil || !won {
				return false
			}
		}
		access = saved
		access.AdminName = user.Name
		access.Support, _ = CurrentSupport(r)
		return true
	})
	return access, ok
}

type assistedKey struct{}

func WithAssistance(ctx context.Context, access CustomerAccess, shop string) context.Context {
	ctx = operationlog.WithActor(ctx, access.AdminID)
	if access.Support.Actor > 0 {
		ctx = operationlog.WithSupport(ctx, access.Support.Actor, shop, access.Support.Session)
	}
	return context.WithValue(ctx, assistedKey{}, access)
}

func AssistedCustomer(ctx context.Context) (CustomerAccess, bool) {
	access, ok := ctx.Value(assistedKey{}).(CustomerAccess)
	return access, ok
}
