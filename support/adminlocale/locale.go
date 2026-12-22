package adminlocale

import (
	"context"

	"go.laravel.com/lang"
)

type localeKey struct{}

func With(ctx context.Context, locale string) context.Context {
	if locale != "en" {
		locale = "it"
	}
	return context.WithValue(lang.WithLocale(ctx, locale), localeKey{}, locale)
}

func Current(ctx context.Context) string {
	if ctx.Value(localeKey{}) == "en" {
		return "en"
	}
	return "it"
}

func Text(ctx context.Context, italian, english string) string {
	if Current(ctx) == "en" {
		return english
	}
	return italian
}
