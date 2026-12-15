package bootstrap

import (
	"errors"
	"net/url"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/urls"
)

func TestManagedHTTPSurfacesRejectPreviousSignatures(t *testing.T) {
	old, current := crypt.GenerateKey(crypt.AES256CBC), crypt.GenerateKey(crypt.AES256CBC)
	for name, options := range map[string]laravel.Options{"admin": AdminOptions(), "shop": ShopOptions()} {
		t.Run(name, func(t *testing.T) {
			generator := func(key, history string) *urls.Generator {
				env := config.NewEnv(map[string]string{"APP_KEY": key, "MANAGED_SHOP": "fixture", "SHOP_DECRYPT_KEYS": history, "APP_PREVIOUS_KEYS": history})
				cfg := config.FromEnv(env)
				options.Configure(cfg, env)
				return &urls.Generator{Root: "https://shop.test", Key: cfg.App.Key, PreviousKeys: cfg.App.PreviousKeys}
			}
			prior := generator(old, "")
			active := generator(current, old)
			for _, signer := range []*urls.Generator{prior, active} {
				link, err := signer.TemporarySignedURL("/verify-email/1/test", time.Hour, nil)
				if err != nil {
					t.Fatal(err)
				}
				u, err := url.Parse(link)
				if err != nil {
					t.Fatal(err)
				}
				err = active.Verify(u)
				if signer == prior && !errors.Is(err, urls.ErrInvalidSignature) || signer == active && err != nil {
					t.Fatalf("firma non gestita dopo rotazione: %v", err)
				}
			}
		})
	}
}
