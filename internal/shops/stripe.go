package shops

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"app/internal/shopmodules"
	"app/internal/tenantbox"
)

var ErrStripe = errors.New("Verifica il pacchetto Stripe e le credenziali dedicate del negozio. Usa un account diverso dal centrale e dagli altri negozi.")

func (n *Network) stripeCipher(id string) (cipher.AEAD, error) {
	return n.paymentCipher(id, "stripe-credentials-v1")
}
func (n *Network) paymentCipher(id, purpose string) (cipher.AEAD, error) {
	block, err := aes.NewCipher(n.secret(id, purpose))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func (n *Network) saveKeys(s *Store, keys shopmodules.TenantStripe) error {
	aead, err := n.stripeCipher(s.ID)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(keys)
	if err != nil {
		return err
	}
	s.stripe = aead.Seal(nil, nil, raw, []byte(s.ID))
	s.StripeConfigured = true
	return nil
}

func (n *Network) stripeKeys(s Store) (shopmodules.TenantStripe, error) {
	var keys shopmodules.TenantStripe
	aead, err := n.stripeCipher(s.ID)
	if err != nil {
		return keys, err
	}
	raw, err := aead.Open(nil, nil, s.stripe, []byte(s.ID))
	if err != nil {
		return keys, err
	}
	err = json.Unmarshal(raw, &keys)
	return keys, err
}

func (n *Network) runtimeStripeKeys(s Store) (shopmodules.TenantStripe, error) {
	keys, err := n.stripeKeys(s)
	if err != nil || strings.HasPrefix(keys.Secret, "sk_live_") && n.central.Scheme != "https" {
		return shopmodules.TenantStripe{}, ErrStripe
	}
	return keys, nil
}

func (n *Network) paymentLimits() tenantbox.Limits {
	if n.isolate {
		return tenantbox.Limits{MemoryMiB: 128, CPUs: 1}
	}
	return tenantbox.Limits{}
}
func (n *Network) connectStripe(ctx context.Context, s Store, site *Instance) error {
	keys, err := n.runtimeStripeKeys(s)
	if err != nil || site.SetStripe == nil {
		return ErrStripe
	}
	client, stop, err := shopmodules.StartTenantStripe(ctx, n.moduleRoot, keys, n.paymentLimits())
	if err != nil {
		return ErrStripe
	}
	site.stripeClient = client
	site.SetStripe(client)
	closeShop := site.Close
	site.Close = func() { defer stop(); closeShop() }
	return nil
}

func (n *Network) StripeAvailable() bool {
	_, err := shopmodules.InstalledStripe(n.moduleRoot)
	return err == nil
}

func (n *Network) checkKeys(s Store, keys *shopmodules.TenantStripe) error {
	if !slices.Contains(s.Modules, shopmodules.Stripe) {
		if keys != nil {
			return ErrStripe
		}
		return nil
	}
	if keys == nil {
		if !s.StripeConfigured {
			return ErrStripe
		}
		_, err := n.runtimeStripeKeys(s)
		return err
	}
	return n.uniqueStripe(s, keys)
}
func (n *Network) uniqueStripe(s Store, keys *shopmodules.TenantStripe) error {
	if strings.HasPrefix(keys.Secret, "sk_live_") && n.central.Scheme != "https" {
		return ErrStripe
	}
	n.mu.RLock()
	defer n.mu.RUnlock()
	for _, other := range n.stores {
		if !other.StripeConfigured {
			continue
		}
		existing, err := n.stripeKeys(other)
		if err != nil {
			return ErrStripe
		}
		if other.ID == s.ID {
			if existing.Account != keys.Account {
				return ErrStripe
			}
		} else if existing.Account == keys.Account || existing.Webhook == keys.Webhook || existing.Secret == keys.Secret || keys.Publishable != "" && existing.Publishable == keys.Publishable {
			return ErrStripe
		}
	}
	return nil
}
