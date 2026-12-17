package livevalidation

import (
	"context"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
)

func Text(value *string, message string, valid func(string) bool, after ...validation.Rule) rule.FieldRules {
	format := rule.Func(func(_ context.Context, field validation.Field) error {
		if !valid(field.String()) {
			return field.Fail(message)
		}
		return nil
	})
	rules := []validation.Rule{rule.Bail, rule.Required.Message(message), format}
	return rule.Field(value, append(rules, after...)...)
}
