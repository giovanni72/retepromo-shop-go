package shops

import (
	"context"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"app/internal/shopmodules"
)

var ErrPayPal = errors.New("Verifica il pacchetto PayPal, le credenziali dedicate, l’ambiente e il webhook del negozio.")

func (n *Network) paypalCipher(id string) (cipher.AEAD, error) {
	return n.paymentCipher(id, "paypal-credentials-v1")
}
func (n *Network) savePayPal(s *Store, keys shopmodules.TenantPayPal) error {
	aead, err := n.paypalCipher(s.ID)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(keys)
	if err != nil {
		return err
	}
	s.paypal = aead.Seal(nil, nil, raw, []byte(s.ID))
	s.PayPalConfigured = true
	return nil
}

func (n *Network) paypalKeys(s Store) (shopmodules.TenantPayPal, error) {
	var keys shopmodules.TenantPayPal
	aead, err := n.paypalCipher(s.ID)
	if err != nil {
		return keys, err
	}
	raw, err := aead.Open(nil, nil, s.paypal, []byte(s.ID))
	if err != nil {
		return keys, err
	}
	err = json.Unmarshal(raw, &keys)
	return keys, err
}

func (n *Network) runtimePayPalKeys(s Store) (shopmodules.TenantPayPal, error) {
	keys, err := n.paypalKeys(s)
	if err != nil || keys.Mode == "live" && n.central.Scheme != "https" {
		return shopmodules.TenantPayPal{}, ErrPayPal
	}
	return keys, nil
}

func (n *Network) connectPayPal(ctx context.Context, s Store, site *Instance) error {
	keys, err := n.runtimePayPalKeys(s)
	if err != nil || site.SetPayPal == nil {
		return ErrPayPal
	}
	client, stop, err := shopmodules.StartTenantPayPal(ctx, n.moduleRoot, keys, n.paymentLimits())
	if err != nil {
		return ErrPayPal
	}
	site.paypalClient = client
	site.SetPayPal(client)
	closeShop := site.Close
	site.Close = func() { defer stop(); closeShop() }
	return nil
}

func (n *Network) PayPalAvailable() bool {
	_, err := shopmodules.InstalledPayPal(n.moduleRoot)
	return err == nil
}

func (n *Network) checkPayPal(s Store, keys *shopmodules.TenantPayPal) error {
	if !slices.Contains(s.Modules, shopmodules.PayPal) {
		if keys != nil {
			return ErrPayPal
		}
		return nil
	}
	if keys == nil {
		if !s.PayPalConfigured {
			return nil
		}
		_, err := n.runtimePayPalKeys(s)
		return err
	}
	return n.uniquePayPal(s, keys)
}
func (n *Network) uniquePayPal(s Store, keys *shopmodules.TenantPayPal) error {
	if keys.Mode == "live" && n.central.Scheme != "https" {
		return ErrPayPal
	}
	n.mu.RLock()
	defer n.mu.RUnlock()
	for _, other := range n.stores {
		if !other.PayPalConfigured {
			continue
		}
		existing, err := n.paypalKeys(other)
		if err != nil {
			return ErrPayPal
		}
		if other.ID == s.ID {
			if existing.Merchant != keys.Merchant && existing.Mode == keys.Mode {
				return ErrPayPal
			}
		} else if existing.Mode == keys.Mode && existing.Merchant == keys.Merchant || existing.Webhook == keys.Webhook || existing.Secret == keys.Secret || keys.Client == existing.Client {
			return ErrPayPal
		}
	}
	return nil
}

func (n *Network) VerifyPayPal(ctx context.Context, domain, reference string, keys *shopmodules.TenantPayPal) error {
	n.management.RLock()
	defer n.management.RUnlock()
	defer n.lockDomain(domain)()
	s, conn, err := n.managed(ctx, domain, reference)
	if err != nil {
		return ErrPayPal
	}
	defer conn.Close(context.Background())
	if !n.assistedPaymentSetup(ctx, s) {
		return ErrHandover
	}
	if keys == nil {
		saved, e := n.runtimePayPalKeys(s)
		if e != nil {
			return ErrPayPal
		}
		keys = &saved
	}
	return n.verifyPayPal(ctx, s, keys)
}
func (n *Network) verifyPayPal(ctx context.Context, s Store, k *shopmodules.TenantPayPal) error {
	if n.uniquePayPal(s, k) != nil {
		return ErrPayPal
	}
	client, stop, err := shopmodules.StartTenantPayPal(ctx, n.moduleRoot, *k, n.paymentLimits())
	if err != nil {
		return ErrPayPal
	}
	defer stop()
	if client.Verify(ctx, n.paypalWebhook(s.Domain, k.Mode)) != nil {
		return ErrPayPal
	}
	return nil
}

// Ask each node about the account without distributing API credentials.
func (n *Network) checkPayPalPeers(ctx context.Context, domain, target string, keys shopmodules.TenantPayPal) error {
	scope := shopmodules.Digest([]byte(keys.Merchant + ":" + keys.Mode))
	if target != "local" {
		if err := n.checkPayPalScope(domain, scope); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	for id, peer := range n.peers {
		if id == target {
			continue
		}
		if _, err := peer.Call(ctx, Command{Action: "paypal-available", Domain: domain, Reference: scope}, nil, nil); err != nil {
			return ErrPayPal
		}
	}
	return nil
}

func (n *Network) checkPayPalScope(domain, digest string) error {
	if n.moduleRoot != "" {
		entries, err := shopmodules.Load(n.moduleRoot)
		if err != nil {
			return ErrPayPal
		}
		for _, entry := range entries {
			if entry.ID == shopmodules.PayPal && entry.Settings != nil && shopmodules.Digest([]byte(entry.Settings.Policy.Scope)) == digest {
				return ErrPayPal
			}
		}
	}
	n.mu.RLock()
	defer n.mu.RUnlock()
	for _, s := range n.stores {
		if s.Domain == domain || !s.PayPalConfigured {
			continue
		}
		k, err := n.paypalKeys(s)
		if err != nil || shopmodules.Digest([]byte(k.Merchant+":"+k.Mode)) == digest {
			return ErrPayPal
		}
	}
	return nil
}

const paypalWebhookPath = "/api/payments/payment-paypal/webhook"

// Override only webhook verification, never the buyer's return URL.
func (n *Network) paypalWebhook(domain, mode string) string {
	if mode == "sandbox" {
		if hook := n.sandboxWebhook(domain); hook != "" {
			return hook
		}
	}
	return n.origin(domain) + paypalWebhookPath
}

func (n *Network) sandboxWebhook(domain string) string {
	local, host, ok := strings.Cut(n.paypalSandboxTunnel, "=")
	if !ok || domain != local || !strings.HasSuffix(domain, ".localhost") || n.central.Hostname() != "localhost" {
		return ""
	}
	subdomain, ok := strings.CutSuffix(host, ".trycloudflare.com")
	if !ok || !label.MatchString(subdomain) {
		return ""
	}
	return "https://" + host + paypalWebhookPath
}
