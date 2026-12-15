package shops

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
)

type initialAccess struct {
	Password string
	Expires  time.Time
}

func (n *Network) accessCipher(id string) (cipher.AEAD, error) {
	block, err := aes.NewCipher(n.secret(id, "assisted-access-v2"))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func (n *Network) newAccess(s *Store) (initialAccess, error) {
	a := initialAccess{Password: rand.Text(), Expires: time.Now().UTC().Add(24 * time.Hour)}
	c, err := n.accessCipher(s.ID)
	if err != nil {
		return initialAccess{}, err
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return initialAccess{}, err
	}
	s.assistedSecret = c.Seal(nil, nil, raw, []byte(s.ID))
	return a, nil
}

func (n *Network) access(s Store) (initialAccess, error) {
	if len(s.assistedSecret) == 0 {
		return initialAccess{}, nil
	}
	c, err := n.accessCipher(s.ID)
	if err != nil {
		return initialAccess{}, err
	}
	raw, err := c.Open(nil, nil, s.assistedSecret, []byte(s.ID))
	if err != nil {
		return initialAccess{}, err
	}
	var a initialAccess
	err = json.Unmarshal(raw, &a)
	return a, err
}

func (n *Network) reveal(ctx context.Context, site *Instance, s Store, replace bool) (string, string, error) {
	a, err := n.access(s)
	if err != nil {
		return "", "", err
	}
	if replace || a.Password == "" || time.Now().After(a.Expires) {
		pending, err := site.Pending(ctx, s)
		if err != nil || !pending {
			return "", "", ErrDomain
		}
		if !replace {
			return "", "", nil
		}
		a, err = n.newAccess(&s)
		if err != nil {
			return "", "", err
		}
		// Commit the new expiry only after the tenant accepts the password.
		// On interruption the previous ciphertext cannot validate the new hash.
		finish, stop := context.WithTimeout(n.life, 15*time.Second)
		defer stop()
		err = pgx.BeginFunc(finish, n.registry, func(tx pgx.Tx) error {
			tag, err := tx.Exec(finish, "UPDATE public.managed_shops SET assisted_secret=$1 WHERE id=$2 AND domain=$3 AND removal=''", s.assistedSecret, s.ID, s.Domain)
			if err != nil || tag.RowsAffected() != 1 {
				return ErrDomain
			}
			ready, err := site.CheckAccess(finish, s, a.Password, true)
			if err != nil {
				return err
			}
			if !ready {
				return ErrDomain
			}
			return nil
		})
		if err != nil {
			return "", "", err
		}
		n.mu.Lock()
		n.stores[s.Domain] = s
		n.mu.Unlock()
	} else {
		ready, err := site.CheckAccess(ctx, s, a.Password, false)
		if err != nil || !ready {
			return "", "", err
		}
	}
	if site.SetInitial != nil {
		site.SetInitial(s.AssistedOwnerID, a.Expires)
	}
	return s.Email, a.Password, nil
}
