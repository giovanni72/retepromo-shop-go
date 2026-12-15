package shopmodules

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
	proc := exec.Command(filepath.Join(dir, Executable), "serve")
	proc.Dir = dir
	proc.Env = append(env, SocketEnv+"="+socket, TokenEnv+"="+token)
	if err = proc.Start(); err != nil {
		cleanup()
		return nil, nil, err
	}
	done := make(chan struct{})
	go func() { _ = proc.Wait(); close(done) }()
	stop := func() {
		_ = proc.Process.Signal(os.Interrupt)
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			_ = proc.Process.Kill()
			<-done
		}
		cleanup()
	}
	client := &PaymentClient{token: token, client: unixClient(socket, 45*time.Second), expect: Health{
		Descriptor: Descriptor{ID: Stripe, Version: entry.Version, Protocol: Protocol, Capability: PaymentGateway}, Policy: policy}}
	ready, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tick := time.NewTicker(25 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-done:
			cleanup()
			return nil, nil, ErrUnavailable
		case <-ready.Done():
			stop()
			return nil, nil, ErrUnavailable
		case <-tick.C:
			if client.Ready(ready) == nil {
				return client, stop, nil
			}
		}
	}
}
