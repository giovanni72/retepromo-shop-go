package customerrecords

import (
	"context"
	"strings"
	"unicode"

	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/support/customerfields"
)

const AddressLimit = 20

var addressTable = db.Table("customer_addresses")

type Address struct {
	ID        int64                   `json:"id"`
	Revision  int64                   `json:"revision"`
	Label     string                  `json:"label"`
	IsDefault bool                    `json:"isDefault"`
	Data      db.JSON[map[string]any] `json:"-"`
}

// AddressSummary carries the fields the customer may see.
type AddressSummary struct {
	Address
	Values map[string]string `json:"values"`
}

type AddressForm struct {
	Revision  *int64                         `json:"revision"`
	Label     string                         `json:"label"`
	IsDefault bool                           `json:"is_default"`
	Values    customerfields.SubmittedValues `json:"values"`
}

func (f *AddressForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Label,
		rule.Required.Message("Enter a name for the address."),
		rule.Max(80).Message("Use at most 80 characters."),
		rule.Func(func(_ context.Context, field validation.Field) error {
			if strings.ContainsFunc(field.String(), unicode.IsControl) {
				return field.Fail("Remove invalid characters.")
			}
			return nil
		}),
	))
}

func (editor Editor) Addresses(ctx context.Context) ([]Address, error) {
	return models.CustomerAddresses(editor.CustomerID).
		Select("id", "label", "is_default", "revision").OrderByDesc("is_default").OrderBy("id").Get[Address](ctx)
}

func (editor Editor) AddressSummaries(ctx context.Context, kind models.CustomerType) ([]AddressSummary, error) {
	policy, err := editor.Policy(ctx)
	if err != nil {
		return nil, err
	}
	stored, err := models.CustomerAddresses(editor.CustomerID).
		Select("id", "label", "is_default", "revision").SelectRaw("to_jsonb(customer_addresses) AS data").
		OrderByDesc("is_default").OrderBy("id").Get[Address](ctx)
	if err != nil {
		return nil, err
	}
	summaries := make([]AddressSummary, len(stored))
	for i, address := range stored {
		summaries[i] = AddressSummary{Address: address, Values: policy.Visible(customerfields.Shipping, kind, address.Data.V)}
	}
	return summaries, nil
}

func (editor Editor) Address(ctx context.Context, id int64) (Address, error) {
	return models.CustomerAddresses(editor.CustomerID).
		Select("id", "label", "is_default", "revision").SelectRaw("to_jsonb(customer_addresses) AS data").Find[Address](ctx, id)
}

func (editor Editor) SaveAddress(ctx context.Context, id int64, form AddressForm) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		customer, err := editor.lock(ctx)
		if err != nil {
			return err
		}
		owned := models.CustomerAddresses(editor.CustomerID)
		if id != 0 {
			revision, err := owned.WhereEq("id", id).Value[int64](ctx, "revision")
			if err != nil {
				return err
			}
			if form.Revision == nil || *form.Revision != revision {
				return staleAddress(ctx)
			}
		} else {
			count, err := owned.Count(ctx)
			if err != nil {
				return err
			}
			if count >= AddressLimit {
				return invalid("label", "Puoi salvare fino a 20 indirizzi.")
			}
		}
		policy, err := editor.Policy(ctx)
		if err != nil {
			return err
		}
		values, failures := policy.Values(customerfields.Shipping, customer.CustomerType, form.Values.Strings())
		if len(failures) != 0 {
			return &web.InputError{Fields: failures}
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
			values["customer_id"] = editor.CustomerID
			return addressTable.Insert(ctx, values)
		}
		values["revision"] = *form.Revision + 1
		_, err = owned.WhereEq("id", id).Update(ctx, values)
		return err
	})
}

func (editor Editor) DeleteAddress(ctx context.Context, id int64, expected *int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := editor.lock(ctx); err != nil {
			return err
		}
		owned := models.CustomerAddresses(editor.CustomerID).WhereEq("id", id)
		revision, err := owned.Value[int64](ctx, "revision")
		if err != nil {
			return err
		}
		if expected == nil || *expected != revision {
			return staleAddress(ctx)
		}
		_, err = owned.Delete(ctx)
		return err
	})
}

func staleAddress(ctx context.Context) error {
	return invalid("revision", lang.Get(ctx, "The address changed. Reload the page before trying again."))
}
