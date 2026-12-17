package livevalidation

import (
	"context"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
)

func Text(value *string, message string, valid func(string) bool) rule.FieldRules {
	return rule.Field(value, rule.Required.Message(message), rule.Func(func(_ context.Context, field validation.Field) error {
		if !valid(field.String()) {
			return field.Fail(message)
		}
		return nil
	}))
}
