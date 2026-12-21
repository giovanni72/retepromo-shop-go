package adminaccess

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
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
const RecoveryCodeLength = 64

var ErrRecoveryExpired = errors.New("codice di recupero non valido o scaduto")
var recoveryCodes = db.Table("admin_assisted_resets")

func IssueRecovery(ctx context.Context, email string, writeCode func(string) error) error {
	return issueRecovery(ctx, email, 0, RecoveryLifetime, writeCode)
}

func IssueHandover(ctx context.Context, email string, ownerID int64) (string, error) {
	return IssueHandoverFor(ctx, email, ownerID, RecoveryLifetime)
}
func IssueHandoverFor(ctx context.Context, email string, ownerID int64, lifetime time.Duration) (string, error) {
	if ownerID <= 0 {
		return "", ErrRecoveryExpired
	}
	var token string
	err := issueRecovery(ctx, email, ownerID, lifetime, func(code string) error { token = code; return nil })
	return token, err
}

func initialOwner(email string, ownerID int64) *db.Query {
	return Users.WhereEq("id", ownerID).WhereEq("email", email).
		WhereEq("is_admin", true).WhereEq("admin_active", true).
		WhereEq("admin_role_id", models.OwnerRoleID).WhereEq("admin_access_version", 0)
}

func PendingHandover(ctx context.Context, email string, ownerID int64) (bool, error) {
	return initialOwner(email, ownerID).Exists(db.Writer(ctx))
}

// A false result without an error requires explicit replacement of a legacy password.
func CheckSetupAccess(ctx context.Context, email string, ownerID int64, password string, replace bool) (bool, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (bool, error) {
		owner := initialOwner(email, ownerID)
		user, err := owner.LockForUpdate().First[models.User](ctx)
		if err != nil {
			return false, err
		}
		if hash.Check(password, user.Password) {
			return true, nil
		}
		if !replace {
			return false, nil
		}
		hashed, err := hash.Make(ctx, password)
		if err != nil {
			return false, err
		}
		// Keep the initial access version so a pending handover code remains valid.
		count, err := owner.Update(ctx, db.Values{"password": hashed, "remember_token": nil})
		if err != nil {
			return false, err
		}
		if count != 1 {
			return false, models.ErrAdminCredentialsChanged
		}
		return true, nil
	})
}

func issueRecovery(ctx context.Context, email string, ownerID int64, lifetime time.Duration, writeCode func(string) error) error {
	var raw [RecoveryCodeLength / 2]byte
	rand.Read(raw[:])
	code := hex.EncodeToString(raw[:])

	return db.Transaction(ctx, func(ctx context.Context) error {
		user, err := Users.WhereEq("email", email).WhereEq("is_admin", true).WhereEq("admin_active", true).
			WhereNotNull("admin_role_id").LockForUpdate().First[models.User](ctx)
		if db.IsNotFound(err) {
			return errors.New("nessun amministratore attivo con questo indirizzo email")
		}
		if err != nil {
			return err
		}
		if ownerID != 0 && (user.ID != ownerID || *user.AdminRoleID != models.OwnerRoleID || user.AdminAccessVersion != 0) {
			return ErrRecoveryExpired
		}
		if _, err := recoveryCodes.Upsert(ctx, []db.Values{{
			"user_id": user.ID, "digest": recoveryDigest(code), "access_version": user.AdminAccessVersion,
			"expires_at": date.Now(ctx).Add(lifetime),
		}}, []string{"user_id"}, []string{"digest", "access_version", "expires_at"}); err != nil {
			return err
		}
		return writeCode(code)
	})
}

func ConsumeRecovery(ctx context.Context, code, password string) (int64, error) {
	if len(code) != RecoveryCodeLength {
		return 0, ErrRecoveryExpired
	}
	if _, err := hex.DecodeString(code); err != nil {
		return 0, ErrRecoveryExpired
	}
	active := recoveryCodes.WhereEq("digest", recoveryDigest(code))
	userID, err := active.WhereGt("expires_at", date.Now(ctx)).Value[int64](ctx, "user_id")
	if db.IsNotFound(err) {
		return 0, ErrRecoveryExpired
	}
	if err != nil {
		return 0, err
	}
	hashed, err := hash.Make(ctx, password)
	if err != nil {
		return 0, err
	}
	return db.TransactionValue(ctx, func(ctx context.Context) (int64, error) {
		user, err := Users.LockForUpdate().Find[models.User](ctx, userID)
		if db.IsNotFound(err) || (err == nil && !user.CanAccessAdmin()) {
			return 0, ErrRecoveryExpired
		}
		if err != nil {
			return 0, err
		}
		deleted, err := active.WhereEq("user_id", user.ID).WhereEq("access_version", user.AdminAccessVersion).
			WhereGt("expires_at", date.Now(ctx)).Delete(ctx)
		if err != nil {
			return 0, err
		}
		if deleted != 1 {
			return 0, ErrRecoveryExpired
		}
		if err := (models.AdminUsers{}).UpdatePassword(ctx, &user, hashed); err != nil {
			return 0, err
		}
		return user.ID, forgetReset(ctx, user.ID)
	})
}

func recoveryDigest(code string) string {
	digest := sha256.Sum256([]byte(strings.ToLower(code)))
	return hex.EncodeToString(digest[:])
}
