package customerdirectory

import (
	"context"
	"net/mail"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/handlers/admin/livevalidation"
	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/customerfields"
	"app/support/customergroups"
	"app/support/customerrecords"
	"app/support/customerregistration"
	"app/support/fiscal"
)

const invalidEmailMessage = "Enter a valid email address."

func validEmail(email string) bool {
	address, err := mail.ParseAddress(email)
	return err == nil && address.Address == email
}

func checkEmail(r *web.Request) *web.Response {
	var fields struct {
		Email string `json:"email" transform:"lowercase"`
	}
	return web.Fail(r.ValidateInto(&fields, livevalidation.Text(&fields.Email, invalidEmailMessage, validEmail)))
}

func Update(r *web.Request) *web.Response {
	if r.IsPrecognitive() {
		return checkEmail(r)
	}
	id, err := r.PathInt("customer")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	var input struct {
		GroupID  int64                          `json:"group_id"`
		Active   *bool                          `json:"active"`
		Revision *int64                         `json:"revision"`
		Kind     models.CustomerType            `json:"customer_type"`
		Values   customerfields.SubmittedValues `json:"values"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	err = db.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.CustomersWrite); err != nil {
			return err
		}
		if _, err := fiscal.Lock(ctx); err != nil {
			return err
		}
		row, err := db.Table("customers").LockForUpdate().Find[models.Customer](ctx, id)
		if err != nil {
			return err
		}
		if input.Revision == nil || *input.Revision != row.Revision {
			return catalog.Invalid("revision", lang.Get(r, "The customer has changed. Reload the page."))
		}
		if err := requireGroup(ctx, input.GroupID); err != nil {
			return err
		}
		values := db.Values{"group_id": input.GroupID, "revision": row.Revision + 1, "updated_at": date.Now(ctx)}
		if input.Values != nil || input.Kind != "" {
			kind := input.Kind
			if kind == "" {
				kind = row.CustomerType
			}
			fields := profile(&row)
			for key, value := range input.Values.Strings() {
				fields[key] = value
			}
			profileValues, err := validateProfile(ctx, kind, fields)
			if err != nil {
				return err
			}
			for key, value := range profileValues {
				values[key] = value
			}
		}
		if input.Active != nil {
			values["active"] = *input.Active
		}
		emailChanged := values["email"] != nil && values["email"] != row.Email
		activeChanged := input.Active != nil && *input.Active != row.Active
		var newEmail string
		if emailChanged {
			values["email_verified_at"] = nil
			values["email_verification_exempt"] = false
			newEmail, _ = values["email"].(string)
		}
		if emailChanged || activeChanged {
			revokeAccess(values, row)
			if err := customerregistration.AccountChanged(ctx, row.ID, newEmail, activeChanged && *input.Active); err != nil {
				return err
			}
		}
		_, err = db.Table("customers").WhereEq("id", id).Update(ctx, values)
		return err
	})
	if db.IsUniqueViolation(err) {
		return web.Invalid("email", lang.Get(r, "An account with this email address already exists."))
	}
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Updated customer."))
	if input.Values != nil || input.Kind != "" {
		return web.RedirectRoute("catalog.customers.edit", "customer", id)
	}
	return web.RedirectRoute("catalog.customers")
}

func profile(customer *models.Customer) map[string]string {
	phone := ""
	if customer.Phone != nil {
		phone = *customer.Phone
	}
	return map[string]string{"email": customer.Email, "first_name": customer.FirstName, "last_name": customer.LastName, "account_phone": phone}
}

func validateProfile(ctx context.Context, kind models.CustomerType, input map[string]string) (db.Values, error) {
	if kind != models.PrivateCustomer && kind != models.BusinessCustomer {
		return nil, catalog.Invalid("customer_type", lang.Get(ctx, "Select Individual or Business."))
	}
	email := strings.ToLower(strings.TrimSpace(input["email"]))
	if !validEmail(email) {
		return nil, catalog.Invalid("email", lang.Get(ctx, invalidEmailMessage))
	}
	input["email"] = email
	policy, err := (customerrecords.Editor{Administrative: true}).Policy(ctx)
	if err != nil {
		return nil, err
	}
	values, failures := policy.Values(customerfields.Account, kind, input)
	if len(failures) != 0 {
		return nil, webInvalid(failures)
	}
	if phone, exists := values["account_phone"]; exists {
		if phone == "" {
			phone = nil
		}
		values["phone"] = phone
		delete(values, "account_phone")
	}
	values["customer_type"] = kind
	return values, nil
}

func webInvalid(fields validation.Errors) error { return &web.InputError{Fields: fields} }

func requireGroup(ctx context.Context, id int64) error {
	exists, err := customergroups.Groups.WhereEq("id", id).Exists(ctx)
	if err == nil && !exists {
		return catalog.Invalid("group_id", lang.Get(ctx, "Choose an existing group."))
	}
	return err
}

func revokeAccess(values db.Values, customer models.Customer) {
	values["access_version"] = customer.AccessVersion + 1
	values["remember_token"] = nil
}
