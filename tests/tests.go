package tests

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"

	"go.laravel.com/laraveltest"

	"app/bootstrap"
)

func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	return newClient(t, bootstrap.ShopOptions(), append([]laraveltest.Option{laraveltest.RefreshDatabase}, with...)...)
}

func NewAdmin(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	return newClient(t, bootstrap.AdminOptions(), append([]laraveltest.Option{laraveltest.RefreshDatabase}, with...)...)
}

func AdminOnSharedDatabase(t testing.TB, shop *laraveltest.Client, with ...laraveltest.Option) *laraveltest.Client {
	options := bootstrap.AdminOptions()
	options.DB = db.From(shop.Context())
	return newClient(t, options, with...)
}

func newClient(t testing.TB, options laravel.Options, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()
	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"APP_ENV":              "testing",
			"APP_DEBUG":            "true",
			"BCRYPT_ROUNDS":        "4",
			"BROADCAST_CONNECTION": "discard",
			"CACHE_STORE":          "memory",
			"FEATURE_STORE":        "memory",
			"INERTIA_SSR":          "false",
			"MAIL_MAILER":          "log",
			"OTEL_SDK_DISABLED":    "true",
			"QUEUE_CONNECTION":     "sync",
			"SEARCH_ENGINE":        "database",
			"SESSION_DRIVER":       "memory",
			"SMS_SENDER":           "log",
			"WORKFLOW_STORE":       "memory",
		}),
	}, with...)

	return laraveltest.New(t, options, with...)
}
