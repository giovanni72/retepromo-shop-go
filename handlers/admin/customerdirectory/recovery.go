package customerdirectory

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/handlers/authforms"
	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/customerrecords"
	"app/support/storefront"
)

type accessInput struct {
	Revision *int64 `json:"revision"`
	Confirm  bool   `json:"confirm"`
	Recovery bool   `json:"recovery"`
}

type accessChange struct {
	customer models.Customer
	code     string
}

func CreateRecovery(r *web.Request) *web.Response {
	customer, err := findCustomer(r)
	if err != nil {
		return web.Fail(err)
	}
	return recoveryPage(r, customer, "", nil)
}

func StoreRecovery(r *web.Request) *web.Response {
	id, err := r.PathInt("customer")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	input, err := r.Bind[accessInput]()
	if err != nil {
		return web.Fail(err)
	}
	input.Recovery = true
	change, err := changeAccess(r, id, input)
	if invalid, ok := errors.AsType[*web.InputError](err); ok {
		customer, err := findCustomer(r)
		if err != nil {
			return web.Fail(err)
		}
		return recoveryPage(r, customer, "", invalid.Fields)
	}
	if err != nil {
		return web.Fail(err)
	}
	return recoveryPage(r, change.customer, change.code, nil)
}

func Revoke(r *web.Request) *web.Response {
	id, err := r.PathInt("customer")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	input, err := r.Bind[accessInput]()
	if err != nil {
		return web.Fail(err)
	}
	change, err := changeAccess(r, id, input)
	if err == nil && input.Recovery {
		return web.JSON(map[string]any{
			"link": storefront.Origin(r) + "/reset-password/" + change.code, "revision": change.customer.Revision,
		}).WithHeader("Cache-Control", "no-store").WithHeader("Referrer-Policy", "no-referrer")
	}
	return saved(r, id, "access", "Sessioni cliente revocate.", err)
}

func changeAccess(r *web.Request, id int64, input accessInput) (accessChange, error) {
	if !input.Confirm {
		return accessChange{}, catalog.Invalid("confirm", lang.Get(r, "Confirm revocation of sessions."))
	}
	return db.TransactionValue(r, func(ctx context.Context) (accessChange, error) {
		if _, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.CustomersRecovery); err != nil {
			return accessChange{}, err
		}
		customer, err := customers.LockForUpdate().Find[models.Customer](ctx, id)
		if err != nil {
			return accessChange{}, err
		}
		if input.Revision == nil || *input.Revision != customer.Revision {
			return accessChange{}, catalog.Invalid("revision", lang.Get(r, "The customer has changed. Reload the page."))
		}
		if input.Recovery && !customer.Active {
			return accessChange{}, catalog.Invalid("active", lang.Get(r, "Reactivate the account before creating a code."))
		}
		values := db.Values{"updated_at": date.Now(ctx), "revision": customer.Revision + 1}
		revokeAccess(values, customer)
		if _, err := customers.WhereEq("id", id).Update(ctx, values); err != nil {
			return accessChange{}, err
		}
		var code string
		if input.Recovery {
			code, err = customerrecords.IssueRecovery(ctx, id, customer.AccessVersion+1)
			if err != nil {
				return accessChange{}, err
			}
		}
		customer.Revision++
		return accessChange{customer: customer, code: code}, nil
	})
}

func recoveryPage(r *web.Request, customer models.Customer, code string, issues validation.Errors) *web.Response {
	back := directoryPath + "/" + strconv.FormatInt(customer.ID, 10)
	props := inertia.Props{"email": customer.Email, "active": customer.Active, "revision": customer.Revision,
		"action": back + "/recovery", "back": back, "issues": issues}
	if code != "" {
		props["code"] = code
		props["resetURL"] = storefront.Origin(r) + "/account/reset"
	}
	page := authforms.Page(r, "Admin/Customers/Recovery", props).WithHeader("Referrer-Policy", "no-referrer")
	if len(issues.Messages("revision")) != 0 {
		return page.WithStatus(http.StatusConflict)
	}
	if len(issues) != 0 {
		return page.WithStatus(http.StatusUnprocessableEntity)
	}
	return page
}
