package adminlocale

import (
	"app/resources/translations/locales"
	"context"

	"go.laravel.com/lang"
)

type localeKey struct{}

func With(ctx context.Context, locale string) context.Context {
	if !locales.Known(locale) {
		locale = "it"
	}
	return Resolved(ctx, locale, locale)
}

type selection struct{ code, base string }

func Resolved(ctx context.Context, code, base string) context.Context {
	return context.WithValue(lang.WithLocale(ctx, base), localeKey{}, selection{code, base})
}
func Current(ctx context.Context) string {
	if v, ok := ctx.Value(localeKey{}).(selection); ok {
		return v.code
	}
	return "it"
}
func Text(ctx context.Context, italian, english string) string {
	if v, ok := ctx.Value(localeKey{}).(selection); ok && v.base == "en" {
		return english
	}
	return italian
}
