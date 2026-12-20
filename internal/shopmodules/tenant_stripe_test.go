package shopmodules

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"app/internal/tenantbox"
)

func TestTenantStripeSupervisorRestartsAndStops(t *testing.T) {
	testPaymentSupervisor(t, Stripe, "stripe", []string{"STRIPE_ACCOUNT_ID=acct_demo", "STRIPE_SECRET_KEY=sk_test_fixture", "STRIPE_WEBHOOK_SECRET=whsec_fixture"})
}
func TestTenantPayPalSupervisorRestartsAndStops(t *testing.T) {
	testPaymentSupervisor(t, PayPal, PayPal, []string{"PAYMENT_MODE=sandbox", "PAYMENT_CLIENT_ID=client", "PAYMENT_MERCHANT_ID=merchant", "PAYMENT_CLIENT_SECRET=secret", "PAYMENT_WEBHOOK_ID=webhook"})
}
func testPaymentSupervisor(t *testing.T, id, module string, env []string) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	dir, err := os.MkdirTemp("/tmp", "rp-payment-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	build := exec.CommandContext(ctx, "go", "build", "-o", filepath.Join(dir, Executable), "../../modules/"+module)
	if output, e := build.CombinedOutput(); e != nil {
		t.Fatalf("%v %s", e, output)
	}
	token, err := NewInstallationID()
	if err != nil {
		t.Fatal(err)
	}
	socket := Socket(dir, id)
	policy, err := checkPolicy(dir, env)
	if err != nil {
		t.Fatal(err)
	}
	binding := TenantConnection{Socket: socket, Token: token, Expect: Health{Descriptor: Descriptor{ID: id, Version: "1.0.0", Protocol: Protocol, Capability: PaymentGateway}, Policy: policy}}
	client := binding.Client()
	launch := func() (*exec.Cmd, error) { return launchPayment(dir, socket, token, env, tenantbox.Limits{}) }
	first, err := launch()
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	ready := make(chan struct{}, 1)
	go func() {
		defer close(done)
		supervisePayment(ctx, first, launch, client.Ready, ready)
	}()
	wait := func(ch <-chan struct{}) {
		t.Helper()
		select {
		case <-ch:
		case <-time.After(6 * time.Second):
			t.Fatal("supervisore bloccato")
		}
	}
	wait(ready)
	if err = first.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	wait(ready)
	if err = client.Ready(ctx); err != nil {
		t.Fatal(err)
	}
	cancel()
	wait(done)
}

func TestStripePackageRequiresApprovedIdentity(t *testing.T) {
	expected := Entry{ID: Stripe, Version: "1.0.0", Digest: "original"}
	client := new(PaymentClient)
	for _, changed := range []Entry{{ID: Stripe, Version: "1.0.1", Digest: "original"}, {ID: Stripe, Version: "1.0.0", Digest: "different"}} {
		if client.acceptPackage(expected, changed, nil) || !client.PackageBlocked() {
			t.Fatal("pacchetto non approvato")
		}
	}
	if client.acceptPackage(expected, expected, ErrUnavailable) || !client.PackageBlocked() {
		t.Fatal("pacchetto non verificato")
	}
	if !client.acceptPackage(expected, expected, nil) || client.PackageBlocked() {
		t.Fatal("ripristino ignorato")
	}
}
