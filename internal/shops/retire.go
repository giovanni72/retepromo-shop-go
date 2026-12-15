package shops

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"go.laravel.com/config"
	"go.laravel.com/crypt"

	"app/mails"
	"app/support/appsecrets"
)

// RetireKeys commits each database before clearing its encrypted history.
// Retrying after a crash also accepts rows already sealed with the current key.
func RetireKeys(ctx context.Context, env *config.Env) error {
	_, err := start(ctx, env, nil, false, func(ctx context.Context, n *Network) error {
		rows, err := n.lease.Query(ctx, "SELECT id,previous_keys FROM public.managed_shops WHERE previous_keys IS NOT NULL ORDER BY id")
		if err != nil {
			return err
		}
		stores, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Store, error) {
			var s Store
			err := row.Scan(&s.ID, &s.previousKeys)
			return s, err
		})
		if err != nil {
			return err
		}
		for _, s := range stores {
			if !identifier.MatchString(s.ID) {
				return ErrDomain
			}
			if err = n.retire(ctx, s); err != nil {
				return fmt.Errorf("ritiro chiavi %s: %w", s.ID, err)
			}
		}
		return nil
	})
	return err
}

func (n *Network) retire(ctx context.Context, s Store) error {
	old, err := n.previous(s.ID, s.previousKeys)
	if err != nil {
		return err
	}
	env := n.environment(s).With(map[string]string{"SHOP_DECRYPT_KEYS": old})
	conn, err := pgx.Connect(ctx, env.String("DATABASE_URL", ""))
	if err != nil {
		return errors.New("database non disponibile")
	}
	defer conn.Close(context.Background())
	err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		var pending bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM jobs) OR EXISTS(SELECT FROM failed_jobs)").Scan(&pending); err != nil {
			return err
		}
		if pending {
			return errors.New("completare le code e risolvere i job falliti prima del ritiro")
		}
		for table, purpose := range map[string]string{"store_smtp_settings": "smtp-credentials:v1", "koala_source_settings": "koala-credentials:v1", "koala_ftp_settings": "koala-ftp-credentials:v1"} {
			if err := reseal(ctx, tx, appsecrets.FromEnv(env, purpose), "SELECT id,password_ciphertext FROM "+table+" WHERE password_ciphertext<>'' FOR UPDATE", "UPDATE "+table+" SET password_ciphertext=$1 WHERE id=$2"); err != nil {
				return err
			}
		}
		if err := rekeyConfirmations(ctx, tx, env, true); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "DELETE FROM sessions; DELETE FROM shop_sessions")
		return err
	})
	if err != nil {
		return err
	}
	tag, err := n.lease.Exec(ctx, "UPDATE public.managed_shops SET previous_keys=NULL WHERE id=$1 AND previous_keys=$2 AND removal=''", s.ID, s.previousKeys)
	if err != nil || tag.RowsAffected() != 1 {
		return errKey
	}
	return nil
}

func reseal(ctx context.Context, tx pgx.Tx, cipher *crypt.Encrypter, query, update string) error {
	rows, err := tx.Query(ctx, query)
	if err != nil {
		return err
	}
	type record struct {
		ID    int64
		Value string
	}
	records, err := pgx.CollectRows(rows, pgx.RowToStructByPos[record])
	if err != nil {
		return err
	}
	for _, r := range records {
		plain, err := cipher.DecryptString(r.Value)
		if err != nil {
			return errKey
		}
		tag, err := tx.Exec(ctx, update, cipher.EncryptString(plain), r.ID)
		if err != nil || tag.RowsAffected() != 1 {
			return errKey
		}
	}
	return nil
}

// PrepareConfirmations runs before the scheduler starts, even if retirement is deferred.
func PrepareConfirmations(ctx context.Context, env *config.Env) error {
	if len(env.List("SHOP_DECRYPT_KEYS")) == 0 {
		return nil
	}
	conn, err := pgx.Connect(ctx, env.String("DATABASE_URL", ""))
	if err != nil {
		return errors.New("database non disponibile")
	}
	defer conn.Close(context.Background())
	return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		return rekeyConfirmations(ctx, tx, env, false)
	})
}

func rekeyConfirmations(ctx context.Context, tx pgx.Tx, env *config.Env, retiring bool) error {
	// Match Laravel's UTC timestamps when using a direct pgx connection.
	if _, err := tx.Exec(ctx, "SET LOCAL TIME ZONE 'UTC'"); err != nil {
		return err
	}
	key := env.String("APP_KEY", "")
	current, err := crypt.New(appsecrets.ShopKey(key, 32), crypt.AES256CBC)
	if err != nil {
		return errKey
	}
	var previous []string
	for _, k := range env.List("SHOP_DECRYPT_KEYS") {
		previous = append(previous, k, appsecrets.ShopKey(k, 32))
	}
	legacy, err := crypt.New(key, crypt.AES256CBC, previous...)
	if err != nil {
		return errKey
	}
	rows, err := tx.Query(ctx, `SELECT id,coalesce(payload->>'ConfirmationCiphertext','') FROM shop_order_receipts
		WHERE kind='confirmation' AND payload ? 'ConfirmationCiphertext' FOR UPDATE`)
	if err != nil {
		return err
	}
	type confirmation struct {
		ID    int64
		Value string
	}
	records, err := pgx.CollectRows(rows, pgx.RowToStructByPos[confirmation])
	if err != nil {
		return err
	}
	for _, r := range records {
		if _, err := current.DecryptString(r.Value); err == nil {
			continue
		}
		plain, err := legacy.DecryptString(r.Value)
		if err != nil {
			// A corrupt message must not take the shop offline or allow retirement.
			if retiring {
				return errKey
			}
			continue
		}
		tag, err := tx.Exec(ctx, `UPDATE shop_order_receipts SET payload=jsonb_set(payload,'{ConfirmationCiphertext}',to_jsonb($1::text)) WHERE id=$2`, current.EncryptString(plain), r.ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return errKey
		}
		// Old schedulers recorded decryption errors as transient. Keep the attempt history.
		_, err = tx.Exec(ctx, `UPDATE shop_order_receipts AS r SET attempt_limit=attempts+$2, next_attempt_at=now()
			FROM shop_order_notification_attempts a, customer_email_confirmations c
			WHERE r.id=$1 AND r.sent_at IS NULL AND r.discarded_at IS NULL AND r.attempts>=r.attempt_limit
			AND (r.lease_until IS NULL OR r.lease_until<=now())
			AND a.notification_id=r.id AND a.number=r.attempts AND a.outcome='transient'
			AND c.customer_id=r.confirmation_customer_id AND c.digest=r.payload->>'ConfirmationDigest' AND c.expires_at>now()`, r.ID, mails.ReceiptAttempts)
		if err != nil {
			return err
		}
	}
	return nil
}
