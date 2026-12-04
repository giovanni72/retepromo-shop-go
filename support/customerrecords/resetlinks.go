package customerrecords

import (
	"context"
	"encoding/base64"
	"errors"
	"net/url"
	"strings"

	"go.laravel.com/crypt"

	"app/models"
	"app/support/shoplocale"
)

const selfResetPrefix = "self-"

type resetClaim struct {
	Token   string `json:"token"`
	Email   string `json:"email"`
	Version int64  `json:"version"`
}

func ScopeSelfReset(ctx context.Context, customer *models.Customer, link string) (string, error) {
	target, err := url.Parse(link)
	if err != nil {
		return "", errors.New("invalid customer password reset URL")
	}
	prefix, token, ok := strings.Cut(target.Path, "/reset-password/")
	if !ok || token == "" || strings.Contains(token, "/") {
		return "", errors.New("invalid customer password reset route")
	}
	sealed, err := crypt.Encrypt(ctx, resetClaim{Token: token, Email: customer.Email, Version: customer.AccessVersion})
	if err != nil {
		return "", err
	}
	target.Path = shoplocale.For(ctx).Path(shoplocale.Current(ctx), prefix+"/reset-password/"+selfResetPrefix+base64.RawURLEncoding.EncodeToString([]byte(sealed)))
	target.RawPath = ""
	return target.String(), nil
}

func SelfReset(ctx context.Context, email, token string) (string, int64, error) {
	if !strings.HasPrefix(token, selfResetPrefix) {
		return token, 0, nil
	}
	if len(token) > 2048 {
		return "", 0, ErrRecoveryExpired
	}
	sealed, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(token, selfResetPrefix))
	if err != nil {
		return "", 0, ErrRecoveryExpired
	}
	claim, err := crypt.Decrypt[resetClaim](ctx, string(sealed))
	if err != nil || claim.Email != email || claim.Token == "" {
		return "", 0, ErrRecoveryExpired
	}
	return claim.Token, claim.Version, nil
}
