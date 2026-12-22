package shopmodules

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"app/internal/tenantbox"
)

var errPaymentPackage = errors.New("pacchetto di pagamento del negozio modificato o non verificabile")

// TenantStripe contains only the credentials supplied for one managed shop.
type TenantStripe struct {
	Account     string `json:"account"`
	Secret      string `json:"secret"`
	Webhook     string `json:"webhook"`
	Publishable string `json:"publishable"`
}

type TenantPayPal struct {
	Mode     string `json:"mode"`
	Merchant string `json:"merchant"`
	Client   string `json:"client"`
	Secret   string `json:"secret"`
	Webhook  string `json:"webhook"`
}

func InstalledPayPal(root string) (Entry, error) { return installedPayment(root, PayPal) }
func InstalledStripe(root string) (Entry, error) { return installedPayment(root, Stripe) }
func installedPayment(root, id string) (Entry, error) {
	if root == "" {
		return Entry{}, ErrUnavailable
	}
	entries, err := Load(root)
	if err != nil {
		return Entry{}, err
	}
	for _, e := range entries {
		if e.ID == id {
			if _, err = VerifyEntry(root, e); err != nil {
				return Entry{}, err
			}
			return e, nil
		}
	}
	return Entry{}, ErrUnavailable
}

// Use the verified executable only. Never reuse the central binding, token or socket.
func StartTenantStripe(ctx context.Context, root string, keys TenantStripe, limits tenantbox.Limits) (*PaymentClient, func(), error) {
	env := []string{"LANG=C", "STRIPE_ACCOUNT_ID=" + keys.Account, "STRIPE_SECRET_KEY=" + keys.Secret, "STRIPE_WEBHOOK_SECRET=" + keys.Webhook, "STRIPE_PUBLISHABLE_KEY=" + keys.Publishable}
	return startTenantPayment(ctx, root, Stripe, env, keys.Account+":", keys.Publishable, limits)
}
func StartTenantPayPal(ctx context.Context, root string, k TenantPayPal, limits tenantbox.Limits) (*PaymentClient, func(), error) {
	env := []string{"LANG=C", "PAYMENT_MODE=" + k.Mode, "PAYMENT_MERCHANT_ID=" + k.Merchant, "PAYMENT_CLIENT_ID=" + k.Client, "PAYMENT_CLIENT_SECRET=" + k.Secret, "PAYMENT_WEBHOOK_ID=" + k.Webhook}
	return startTenantPayment(ctx, root, PayPal, env, k.Merchant+":"+k.Mode, "", limits)
}
func startTenantPayment(ctx context.Context, root, id string, env []string, scope, publishable string, limits tenantbox.Limits) (*PaymentClient, func(), error) {
	entry, err := installedPayment(root, id)
	if err != nil {
		return nil, nil, err
	}
	dir := Directory(root, entry)
	for _, v := range env {
		if len(v) > 1024 || strings.ContainsAny(v, "\r\n\x00 ") {
			return nil, nil, ErrUnavailable
		}
	}
	var policy Policy
	err = describeInBox(dir, "--describe-config", env, &policy, limits)
	if err != nil || !policy.Valid() || !strings.HasPrefix(policy.Scope, scope) || id == PayPal && (policy.Scope != scope || policy.ElementsKey != "" || policy.AllowHTTP != strings.HasSuffix(scope, ":sandbox")) {
		return nil, nil, ErrUnavailable
	}
	if entry.Settings != nil && (strings.HasPrefix(entry.Settings.Policy.Scope, scope) || publishable != "" && entry.Settings.Policy.ElementsKey == publishable) {
		return nil, nil, ErrUnavailable
	}
	run, err := os.MkdirTemp("", "rp-pay-")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { os.RemoveAll(run) }
	socket := Socket(run, id)
	token, err := NewInstallationID()
	if err != nil || len(socket) > 103 {
		cleanup()
		return nil, nil, ErrUnavailable
	}
	client := &PaymentClient{tenantSocket: socket, token: token, client: unixClient(socket, 45*time.Second), expect: Health{
		Descriptor: Descriptor{ID: id, Version: entry.Version, Protocol: Protocol, Capability: PaymentGateway}, Policy: policy}}
	launch := func() (*exec.Cmd, error) {
		current, err := installedPayment(root, id)
		if !client.acceptPackage(entry, current, err) {
			return nil, errPaymentPackage
		}
		return launchPayment(dir, socket, token, env, limits)
	}
	proc, err := launch()
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	life, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	ready := make(chan struct{}, 1)
	go func() {
		defer close(done)
		defer cleanup()
		defer client.client.CloseIdleConnections()
		supervisePayment(life, proc, launch, client.Ready, ready)
	}()
	stop := sync.OnceFunc(func() { cancel(); <-done })
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	select {
	case <-ready:
		return client, stop, nil
	case <-ctx.Done():
	case <-timer.C:
	}
	stop()
	return nil, nil, ErrUnavailable
}

func (c *PaymentClient) acceptPackage(expected, current Entry, err error) bool {
	ok := err == nil && current.ID == expected.ID && current.Version == expected.Version && current.Digest == expected.Digest
	c.packageBlocked.Store(!ok)
	return ok
}

func supervisePayment(ctx context.Context, proc *exec.Cmd, launch func() (*exec.Cmd, error), check func(context.Context) error, ready chan<- struct{}) {
	blocked := false
	delay := time.Second
	for ctx.Err() == nil || proc != nil {
		if proc != nil {
			started := time.Now()
			runPaymentChild(ctx, proc, check, ready)
			proc = nil
			if ctx.Err() != nil {
				return
			}
			if time.Since(started) > time.Minute {
				delay = time.Second
			}
		}
		if !blocked {
			slog.Warn("Riavvio del processo di pagamento del negozio", "attesa", delay)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		delay = min(30*time.Second, 2*delay)
		if ctx.Err() == nil {
			var err error
			proc, err = launch()
			if errors.Is(err, errPaymentPackage) {
				if !blocked {
					slog.Error("Pacchetto di pagamento modificato o non verificabile. Ripristinare il pacchetto approvato o completare l’aggiornamento dal pannello")
				}
				blocked = true
				delay = 30 * time.Second
			} else if blocked {
				blocked = false
				delay = time.Second
				if err == nil {
					slog.Info("Pacchetto di pagamento ripristinato")
				}
			}
			if err != nil {
				proc = nil
			}
		}
	}
}

func runPaymentChild(ctx context.Context, proc *exec.Cmd, check func(context.Context) error, ready chan<- struct{}) {
	exited := make(chan struct{})
	go func() { _ = proc.Wait(); close(exited) }()
	tick := time.NewTicker(25 * time.Millisecond)
	defer tick.Stop()
	failures := 0
	healthy := false
	started := time.Now()
loop:
	for {
		select {
		case <-exited:
			return
		case <-ctx.Done():
			break loop
		case <-tick.C:
			if check(ctx) == nil {
				if !healthy {
					select {
					case ready <- struct{}{}:
					default:
					}
					tick.Reset(10 * time.Second)
				}
				healthy = true
				failures = 0
			} else {
				failures++
				if healthy && failures >= 3 || !healthy && time.Since(started) >= 5*time.Second {
					break loop
				}
			}
		}
	}
	_ = proc.Process.Signal(os.Interrupt)
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		_ = proc.Process.Kill()
		<-exited
	}
}

// TenantConnection is passed only through the private pipe to this shop's
// storefront. It contains no Stripe API or webhook secrets.
type TenantConnection struct {
	Socket, Token string
	Expect        Health
	Locale        bool
	Extended      bool
}

func (c *PaymentClient) TenantConnection() *TenantConnection {
	if c.tenantSocket == "" {
		return nil
	}
	return &TenantConnection{c.tenantSocket, c.token, c.expect, c.checkoutLocale.Load(), c.extendedLocales.Load()}
}

func (s *TenantConnection) Client() *PaymentClient {
	c := &PaymentClient{token: s.Token, client: unixClient(s.Socket, 45*time.Second), expect: s.Expect}
	c.extendedLocales.Store(s.Extended)
	c.checkoutLocale.Store(s.Locale)
	return c
}

func launchPayment(dir, socket, token string, env []string, limits tenantbox.Limits) (*exec.Cmd, error) {
	// Only the supervisor owns this private socket. A killed child can leave it behind.
	if err := os.Remove(socket); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	proc := exec.Command(filepath.Join(dir, Executable), "serve")
	proc.Dir = dir
	proc.Env = append(env, SocketEnv+"="+socket, TokenEnv+"="+token)
	if err := limits.Wrap(proc, tenantbox.Files{Write: []string{filepath.Dir(socket)}}); err != nil {
		return nil, err
	}
	if err := proc.Start(); err != nil {
		return nil, ErrUnavailable
	}
	return proc, nil
}
