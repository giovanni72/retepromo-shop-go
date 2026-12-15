package shopmodules

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// TenantStripe contains only the credentials supplied for one managed shop.
type TenantStripe struct {
	Account     string `json:"account"`
	Secret      string `json:"secret"`
	Webhook     string `json:"webhook"`
	Publishable string `json:"publishable"`
}

func InstalledStripe(root string) (Entry, error) {
	if root == "" {
		return Entry{}, ErrUnavailable
	}
	entries, err := Load(root)
	if err != nil {
		return Entry{}, err
	}
	for _, e := range entries {
		if e.ID == Stripe {
			if _, err = VerifyEntry(root, e); err != nil {
				return Entry{}, err
			}
			return e, nil
		}
	}
	return Entry{}, ErrUnavailable
}

// Use the verified executable only. Never reuse the central binding, token or socket.
func StartTenantStripe(ctx context.Context, root string, keys TenantStripe) (*PaymentClient, func(), error) {
	entry, err := InstalledStripe(root)
	if err != nil {
		return nil, nil, err
	}
	dir := Directory(root, entry)
	env := []string{"LANG=C", "STRIPE_ACCOUNT_ID=" + keys.Account, "STRIPE_SECRET_KEY=" + keys.Secret, "STRIPE_WEBHOOK_SECRET=" + keys.Webhook, "STRIPE_PUBLISHABLE_KEY=" + keys.Publishable}
	for _, v := range env {
		if len(v) > 1024 || strings.ContainsAny(v, "\r\n\x00 ") {
			return nil, nil, ErrUnavailable
		}
	}
	policy, err := checkPolicy(dir, env)
	if err != nil || !strings.HasPrefix(policy.Scope, keys.Account+":") {
		return nil, nil, ErrUnavailable
	}
	if entry.Settings != nil && (strings.HasPrefix(entry.Settings.Policy.Scope, keys.Account+":") || keys.Publishable != "" && entry.Settings.Policy.ElementsKey == keys.Publishable) {
		return nil, nil, ErrUnavailable
	}
	run, err := os.MkdirTemp("", "rp-pay-")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { os.RemoveAll(run) }
	socket := Socket(run, Stripe)
	token, err := NewInstallationID()
	if err != nil || len(socket) > 103 {
		cleanup()
		return nil, nil, ErrUnavailable
	}
	client := &PaymentClient{tenantSocket: socket, token: token, client: unixClient(socket, 45*time.Second), expect: Health{
		Descriptor: Descriptor{ID: Stripe, Version: entry.Version, Protocol: Protocol, Capability: PaymentGateway}, Policy: policy}}
	launch := func() (*exec.Cmd, error) {
		current, err := InstalledStripe(root)
		if err != nil || current.Digest != entry.Digest || current.Version != entry.Version || Directory(root, current) != dir {
			return nil, ErrUnavailable
		}
		return launchStripe(dir, socket, token, env)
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
		superviseStripe(life, proc, launch, client.Ready, ready)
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

func superviseStripe(ctx context.Context, proc *exec.Cmd, launch func() (*exec.Cmd, error), check func(context.Context) error, ready chan<- struct{}) {
	delay := time.Second
	for ctx.Err() == nil || proc != nil {
		if proc != nil {
			started := time.Now()
			runStripeChild(ctx, proc, check, ready)
			proc = nil
			if ctx.Err() != nil {
				return
			}
			if time.Since(started) > time.Minute {
				delay = time.Second
			}
		}
		slog.Warn("Riavvio del processo Stripe del negozio", "attesa", delay)
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		delay = min(30*time.Second, 2*delay)
		if ctx.Err() == nil {
			var err error
			proc, err = launch()
			if err != nil {
				proc = nil
			}
		}
	}
}

func runStripeChild(ctx context.Context, proc *exec.Cmd, check func(context.Context) error, ready chan<- struct{}) {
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
}

func (c *PaymentClient) TenantConnection() *TenantConnection {
	if c.tenantSocket == "" {
		return nil
	}
	return &TenantConnection{c.tenantSocket, c.token, c.expect, c.checkoutLocale.Load()}
}

func (s *TenantConnection) Client() *PaymentClient {
	c := &PaymentClient{token: s.Token, client: unixClient(s.Socket, 45*time.Second), expect: s.Expect}
	c.checkoutLocale.Store(s.Locale)
	return c
}

func launchStripe(dir, socket, token string, env []string) (*exec.Cmd, error) {
	// Only the supervisor owns this private socket. A killed child can leave it behind.
	if err := os.Remove(socket); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	proc := exec.Command(filepath.Join(dir, Executable), "serve")
	proc.Dir = dir
	proc.Env = append(env, SocketEnv+"="+socket, TokenEnv+"="+token)
	if err := proc.Start(); err != nil {
		return nil, ErrUnavailable
	}
	return proc, nil
}
