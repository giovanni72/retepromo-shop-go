package customerrecords

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"

	"app/models"
)

const RecoveryLifetime = 30 * time.Minute
const recoveryPrefix = "assist-"
const RecoveryCodeLength = len(recoveryPrefix) + 43

var recoveryTable = db.Table("customer_assisted_resets")
var ErrRecoveryExpired = errors.New("customer recovery no longer valid")

func IsAssistedRecovery(token string) bool { return strings.HasPrefix(token, recoveryPrefix) }

func IssueRecoveryForEmail(ctx context.Context, email string, writeCode func(string) error) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		customer, err := db.Table("customers").WhereEq("email", email).WhereEq("active", true).
			LockForUpdate().First[models.Customer](ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("nessun account cliente attivo per l’indirizzo indicato")
		}
		if err != nil {
			return err
		}
		token, err := IssueRecovery(ctx, customer.ID, customer.AccessVersion)
		if err != nil {
			return err
		}
		return writeCode(token)
	})
}

// IssueRecovery requires the caller to hold the customer row lock.
func IssueRecovery(ctx context.Context, customerID, accessVersion int64) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := recoveryPrefix + base64.RawURLEncoding.EncodeToString(raw)
	_, err := recoveryTable.Upsert(ctx, []db.Values{{
		"customer_id": customerID, "digest": recoveryDigest(token), "access_version": accessVersion,
		"expires_at": date.Now(ctx).Add(RecoveryLifetime),
	}}, []string{"customer_id"}, []string{"digest", "access_version", "expires_at"})
	if err != nil {
		return "", err
	}
	return token, nil
}

func RecoveryCustomer(ctx context.Context, token string) (models.Customer, error) {
	if !IsAssistedRecovery(token) || len(token) != RecoveryCodeLength {
		return models.Customer{}, ErrRecoveryExpired
	}
	customer, err := db.Table("customers").WhereEq("active", true).
		WhereExists(recoveryTable.WhereEq("digest", recoveryDigest(token)).
			WhereColumn("customer_assisted_resets.customer_id", "=", "customers.id").
			WhereColumn("customer_assisted_resets.access_version", "=", "customers.access_version").
			WhereGt("expires_at", date.Now(ctx))).
		First[models.Customer](ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return customer, ErrRecoveryExpired
	}
	return customer, err
}

func ConsumeRecovery(ctx context.Context, email, token, password string) error {
	return consumeRecovery(ctx, token, password, &email)
}

func ConsumeRecoveryCode(ctx context.Context, token, password string) error {
	return consumeRecovery(ctx, token, password, nil)
}

func consumeRecovery(ctx context.Context, token, password string, email *string) error {
	customer, err := RecoveryCustomer(ctx, token)
	if err != nil {
		return err
	}
	if email != nil && customer.Email != *email {
		return ErrRecoveryExpired
	}
	hashed, err := hash.Make(ctx, password)
	if err != nil {
		return err
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		current, err := db.Table("customers").LockForUpdate().Find[models.Customer](ctx, customer.ID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrRecoveryExpired
		}
		if err != nil {
			return err
		}
		if !current.Active || current.Email != customer.Email || current.AccessVersion != customer.AccessVersion {
			return ErrRecoveryExpired
		}
		deleted, err := recoveryTable.WhereEq("customer_id", current.ID).WhereEq("access_version", current.AccessVersion).
			WhereEq("digest", recoveryDigest(token)).WhereGt("expires_at", date.Now(ctx)).Delete(ctx)
		if err != nil {
			return err
		}
		if deleted != 1 {
			return ErrRecoveryExpired
		}
		_, err = db.Table("customers").WhereEq("id", current.ID).Update(ctx, db.Values{
			"password": hashed, "remember_token": nil, "updated_at": date.Now(ctx),
			"revision": current.Revision + 1, "access_version": current.AccessVersion + 1,
		})
		return err
	})
}

func recoveryDigest(token string) string {
	digest := sha256.Sum256([]byte(token))
	return hex.EncodeToString(digest[:])
}
