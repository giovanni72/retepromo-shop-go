package customeraddresses

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/support/customerfields"
)

const addressLimit = 20

var addressTable = db.Table("customer_addresses")

type address struct {
	ID        int64                   `json:"id"`
	Revision  int64                   `json:"revision"`
	Label     string                  `json:"label"`
	IsDefault bool                    `json:"isDefault"`
	Data      db.JSON[map[string]any] `json:"-"`
}

type addressForm struct {
	Revision  *int64            `json:"revision"`
	Label     string            `json:"label"`
	IsDefault bool              `json:"is_default"`
	Values    map[string]string `json:"values"`
}

func (f *addressForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Label,
		rule.Required.Message("Inserisci un nome per l’indirizzo."),
		rule.Max(80).Message("Usa al massimo 80 caratteri."),
		rule.Func(func(_ context.Context, field validation.Field) error {
			if strings.ContainsFunc(field.String(), unicode.IsControl) {
				return field.Fail("Rimuovi i caratteri non validi.")
			}
			return nil
		}),
	))
}

func Index(r *web.Request) *web.Response {
	addresses, err := addressTable.WhereEq("customer_id", models.CurrentCustomer(r).ID).
		Select("id", "label", "is_default").OrderByDesc("is_default").OrderBy("id").Get[address](r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Shop/Customer/Addresses", inertia.Props{"addresses": addresses, "limit": addressLimit})
}

func Create(r *web.Request) *web.Response {
	return renderForm(r, address{})
}

func Edit(r *web.Request) *web.Response {
	id, err := r.PathInt("address")
	if err != nil {
		return web.Fail(err)
	}
	stored, err := addressTable.WhereEq("customer_id", models.CurrentCustomer(r).ID).
		Select("id", "label", "is_default", "revision").SelectRaw("to_jsonb(customer_addresses) AS data").Find[address](r, id)
	if err != nil {
		return web.Fail(err)
	}
	return renderForm(r, stored)
}

func renderForm(r *web.Request, stored address) *web.Response {
	customer := models.CurrentCustomer(r)
	policy, err := customerfields.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	values := policy.Visible(customerfields.Shipping, customer.CustomerType, stored.Data.V)
	if stored.ID == 0 {
		values["shipping_country"] = "IT"
	}
	return inertia.Render("Shop/Customer/AddressForm", inertia.Props{
		"address": stored, "values": values,
		"fieldSettings": customerfields.FormProps(policy, customerfields.Shipping, customer.CustomerType),
	})
}

func Store(r *web.Request) *web.Response {
	return save(r, 0)
}

func Update(r *web.Request) *web.Response {
	id, err := r.PathInt("address")
	if err != nil {
		return web.Fail(err)
	}
	if id <= 0 {
		return web.Abort(404)
	}
	return save(r, id)
}

func save(r *web.Request, id int64) *web.Response {
	form, err := r.Validate[addressForm]()
	if err != nil {
		return web.Fail(err)
	}
	customerID := models.CurrentCustomer(r).ID
	err = db.Transaction(r, func(ctx context.Context) error {
		customer, err := lockCustomer(ctx, customerID)
		if err != nil {
			return err
		}
		owned := addressTable.WhereEq("customer_id", customerID)
		if id != 0 {
			revision, err := owned.WhereEq("id", id).Value[int64](ctx, "revision")
			if err != nil {
				return err
			}
			if form.Revision == nil || *form.Revision != revision {
				return staleAddress()
			}
		} else {
			count, err := owned.Count(ctx)
			if err != nil {
				return err
			}
			if count >= addressLimit {
				return &web.InputError{Fields: validation.Errors{{Field: "label", Messages: []string{"Puoi salvare fino a 20 indirizzi."}}}}
			}
		}
		policy, err := customerfields.Load(ctx)
		if err != nil {
			return err
		}
		values, invalid := policy.Values(customerfields.Shipping, customer.CustomerType, form.Values)
		if len(invalid) != 0 {
			return &web.InputError{Fields: invalid}
		}
		values["label"] = form.Label
		values["is_default"] = form.IsDefault
		if form.IsDefault {
			_, err := owned.WhereEq("is_default", true).Where("id", "<>", id).
				Update(ctx, db.Values{"is_default": false, "revision": db.Raw("revision + 1")})
			if err != nil {
				return err
			}
		}
		if id == 0 {
			values["customer_id"] = customerID
			return addressTable.Insert(ctx, values)
		}
		values["revision"] = *form.Revision + 1
		_, err = owned.WhereEq("id", id).Update(ctx, values)
		return err
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Indirizzo salvato.")
	return web.RedirectRoute("customer.addresses")
}

func Destroy(r *web.Request) *web.Response {
	id, err := r.PathInt("address")
	if err != nil {
		return web.Fail(err)
	}
	var input struct {
		Revision *int64 `json:"revision"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	customerID := models.CurrentCustomer(r).ID
	err = db.Transaction(r, func(ctx context.Context) error {
		if _, err := lockCustomer(ctx, customerID); err != nil {
			return err
		}
		owned := addressTable.WhereEq("customer_id", customerID).WhereEq("id", id)
		revision, err := owned.Value[int64](ctx, "revision")
		if err != nil {
			return err
		}
		if input.Revision == nil || *input.Revision != revision {
			return staleAddress()
		}
		_, err = owned.Delete(ctx)
		return err
	})
	if errors.Is(err, sql.ErrNoRows) {
		return web.Abort(404)
	}
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Indirizzo rimosso.")
	return web.RedirectRoute("customer.addresses")
}

func lockCustomer(ctx context.Context, id int64) (models.Customer, error) {
	return db.Table("customers").Select("id", "customer_type").WhereEq("id", id).
		WhereEq("active", true).LockForUpdate().First[models.Customer](ctx)
}

func staleAddress() error {
	return &web.InputError{Fields: validation.Errors{{Field: "revision", Messages: []string{"L’indirizzo è cambiato. Ricarica la pagina prima di riprovare."}}}}
}
