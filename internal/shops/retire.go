package shops

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"go.laravel.com/config"
	"go.laravel.com/crypt"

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
		key := env.String("APP_KEY", "")
		previous := []string{key}
		for _, k := range env.List("SHOP_DECRYPT_KEYS") {
			previous = append(previous, k, appsecrets.ShopKey(k, 32))
		}
		cipher, err := crypt.New(appsecrets.ShopKey(key, 32), crypt.AES256CBC, previous...)
		if err != nil {
			return errKey
		}
		if err = reseal(ctx, tx, cipher, "SELECT id,payload->>'ConfirmationCiphertext' FROM shop_order_receipts WHERE payload ? 'ConfirmationCiphertext' FOR UPDATE",
			"UPDATE shop_order_receipts SET payload=jsonb_set(payload,'{ConfirmationCiphertext}',to_jsonb($1::text)) WHERE id=$2"); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "DELETE FROM sessions; DELETE FROM shop_sessions")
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
