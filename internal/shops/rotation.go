package shops

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"go.laravel.com/config"
)

var errKey = errors.New("SHOPS_KEY non corrisponde al registro o archivio delle chiavi non leggibile")

// RotateKey uses the same exclusive session as serve, without opening applications.
func RotateKey(ctx context.Context, env *config.Env, next string) error {
	if len(next) < 32 || next == env.String("SHOPS_KEY") || next == env.String("APP_KEY") {
		return errors.New("SHOPS_NEXT_KEY deve essere nuova, indipendente e di almeno 32 caratteri")
	}
	_, err := start(ctx, env, nil, false, func(ctx context.Context, n *Network) error { return n.rotate(ctx, next) })
	return err
}

func (n *Network) verifyKey(ctx context.Context) error {
	var fingerprint []byte
	err := n.lease.QueryRow(ctx, "SELECT fingerprint FROM public.managed_key_state WHERE singleton").Scan(&fingerprint)
	expected := n.secret("registry", "verification-v1")
	if errors.Is(err, pgx.ErrNoRows) {
		// A single offline shop must not block first startup after upgrading.
		rows, e := n.lease.Query(ctx, "SELECT id FROM public.managed_shops WHERE removal='' ORDER BY id")
		if e != nil {
			return e
		}
		ids, e := pgx.CollectRows(rows, pgx.RowTo[string])
		if e != nil {
			return e
		}
		verified := len(ids) == 0
		for _, id := range ids {
			if identifier.MatchString(id) && n.canConnect(ctx, Store{ID: id}) {
				verified = true
				break
			}
		}
		if !verified {
			return errKey
		}
		_, err = n.lease.Exec(ctx, "INSERT INTO public.managed_key_state VALUES(true,$1,1)", expected)
		return err
	}
	if err != nil {
		return err
	}
	if !hmac.Equal(fingerprint, expected) {
		return errKey
	}
	return nil
}

func (n *Network) canConnect(ctx context.Context, s Store) bool {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, n.environment(s).String("DATABASE_URL"))
	if err != nil {
		return false
	}
	defer conn.Close(ctx)
	return conn.Ping(ctx) == nil
}

func (n *Network) historyCipher(id string) (cipher.AEAD, error) {
	block, err := aes.NewCipher(n.secret(id, "app-history-v1"))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func (n *Network) previous(id string, sealed []byte) (string, error) {
	if sealed == nil {
		return "", nil
	}
	a, err := n.historyCipher(id)
	if err != nil {
		return "", err
	}
	data, err := a.Open(nil, nil, sealed, []byte(id))
	if err != nil {
		return "", errKey
	}
	return string(data), nil
}

func (n *Network) rotate(ctx context.Context, next string) error {
	target := &Network{key: next}
	return pgx.BeginFunc(ctx, n.lease, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "LOCK TABLE public.managed_shops IN EXCLUSIVE MODE"); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT id,removal,stripe_credentials,paypal_credentials,assisted_secret,previous_keys FROM public.managed_shops ORDER BY id")
		if err != nil {
			return err
		}
		shops, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Store, error) {
			var s Store
			if err := row.Scan(&s.ID, &s.Removal, &s.stripe, &s.paypal, &s.assistedSecret, &s.previousKeys); err != nil {
				return s, err
			}
			if !identifier.MatchString(s.ID) || s.Removal != "" {
				return s, errors.New("completare le rimozioni e verificare il registro prima della rotazione")
			}
			return s, nil
		})
		if err != nil {
			return err
		}
		for _, s := range shops {
			if err := n.rotateShop(ctx, tx, target, s); err != nil {
				return err
			}
		}
		tag, err := tx.Exec(ctx, "UPDATE public.managed_key_state SET generation=generation+1,fingerprint=$1 WHERE singleton AND fingerprint=$2", target.secret("registry", "verification-v1"), n.secret("registry", "verification-v1"))
		if err != nil || tag.RowsAffected() != 1 {
			return errKey
		}
		return nil
	})
}

func (n *Network) rotateShop(ctx context.Context, tx pgx.Tx, target *Network, s Store) error {
	var valid bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM pg_roles r JOIN pg_database d ON d.datdba=r.oid
 WHERE r.rolname=$1 AND d.datname=$1 AND r.rolcanlogin AND NOT r.rolsuper AND NOT r.rolcreatedb AND NOT r.rolcreaterole)`, s.ID).Scan(&valid); err != nil || !valid || !n.canConnect(ctx, s) {
		return errors.New("verifica database del negozio fallita")
	}
	err := n.rewrap(&s, target, true)
	if err != nil {
		return err
	}
	previous := s.previousKeys
	if _, err = tx.Exec(ctx, "ALTER ROLE "+pgx.Identifier{s.ID}.Sanitize()+" PASSWORD '"+roleVerifier(target.secret(s.ID, "postgres"))+"'"); err != nil {
		return errors.New("aggiornamento ruolo del negozio fallito")
	}
	tag, err := tx.Exec(ctx, "UPDATE public.managed_shops SET stripe_credentials=$1,assisted_secret=$2,previous_keys=$3,paypal_credentials=$5 WHERE id=$4", s.stripe, s.assistedSecret, previous, s.ID, s.paypal)
	if err != nil || tag.RowsAffected() != 1 {
		return errKey
	}
	return nil
}

// PostgreSQL accepts a precomputed SCRAM verifier in CREATE/ALTER ROLE.
// Our login passwords are hexadecimal ASCII and require no SASLprep conversion.
func roleVerifier(secret []byte) string {
	var salt [16]byte
	rand.Read(salt[:])
	const rounds = 4096
	salted, err := pbkdf2.Key(sha256.New, hex.EncodeToString(secret), salt[:], rounds, 32)
	if err != nil {
		panic(err)
	}
	key := func(label string) []byte {
		mac := hmac.New(sha256.New, salted)
		mac.Write([]byte(label))
		return mac.Sum(nil)
	}
	stored := sha256.Sum256(key("Client Key"))
	encode := base64.StdEncoding.EncodeToString
	return "SCRAM-SHA-256$4096:" + encode(salt[:]) + "$" + encode(stored[:]) + ":" + encode(key("Server Key"))
}

func (n *Network) rewrap(s *Store, target *Network, includeCurrent bool) error {
	if len(s.paypal) > 0 {
		keys, err := n.paypalKeys(*s)
		if err != nil || target.savePayPal(s, keys) != nil {
			return ErrPayPal
		}
	}
	if len(s.stripe) > 0 {
		keys, err := n.stripeKeys(*s)
		if err != nil || target.saveKeys(s, keys) != nil {
			return ErrStripe
		}
	}
	if len(s.assistedSecret) > 0 {
		old, err := n.accessCipher(s.ID)
		if err != nil {
			return err
		}
		raw, err := old.Open(nil, nil, s.assistedSecret, []byte(s.ID))
		if err != nil {
			return errKey
		}
		updated, err := target.accessCipher(s.ID)
		if err != nil {
			return err
		}
		s.assistedSecret = updated.Seal(nil, nil, raw, []byte(s.ID))
	}
	history := ""
	if includeCurrent {
		history = "base64:" + base64.StdEncoding.EncodeToString(n.secret(s.ID, "app"))
	}
	older, err := n.previous(s.ID, s.previousKeys)
	if err != nil {
		return err
	}
	if older != "" {
		if history != "" {
			history += ","
		}
		history += older
	}
	a, err := target.historyCipher(s.ID)
	if err != nil {
		return err
	}
	s.previousKeys = a.Seal(nil, nil, []byte(history), []byte(s.ID))
	return nil
}
