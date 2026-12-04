package customerrecords

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/support/customerfields"
)

type Editor struct {
	CustomerID     int64
	Administrative bool
}

func (editor Editor) lock(ctx context.Context) (models.Customer, error) {
	query := db.Table("customers").Select("id", "customer_type", "billing_revision_floor").WhereEq("id", editor.CustomerID)
	if !editor.Administrative {
		query = query.WhereEq("active", true)
	}
	return query.LockForUpdate().First[models.Customer](ctx)
}

func (editor Editor) Policy(ctx context.Context) (customerfields.Policy, error) {
	policy, err := customerfields.Load(ctx)
	if err == nil && editor.Administrative {
		policy = policy.ForAdministration()
	}
	return policy, err
}

func invalid(field, message string) error {
	return &web.InputError{Fields: validation.Errors{{Field: field, Messages: []string{message}}}}
}
