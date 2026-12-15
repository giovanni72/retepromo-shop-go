package appsecrets

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
)

// FromEnv uses the shared application key, independent of the admin and shop session keys.
func FromEnv(env *config.Env, purpose string) *crypt.Encrypter {
	key := env.String("APP_KEY", "")
	if key == "" {
		return nil
	}
	previous := env.List("APP_PREVIOUS_KEYS")
	if env.String("MANAGED_SHOP", "") != "" {
		previous = env.List("SHOP_DECRYPT_KEYS")
	}
	keys := make([]string, 0, len(previous))
	for _, old := range previous {
		keys = append(keys, derive(old, purpose))
	}
	encrypter, _ := crypt.New(derive(key, purpose), crypt.AES256GCM, keys...)
	return encrypter
}

func derive(key, purpose string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte("retepromo-shop-go:" + purpose))
	return "base64:" + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// ShopKey keeps storefront encryption distinct from the admin key.
func ShopKey(key string, size int) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte("retepromo-shop-local-key"))
	return "base64:" + base64.StdEncoding.EncodeToString(mac.Sum(nil)[:size])
}
