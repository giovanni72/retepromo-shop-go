package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"app/internal/shopmodules"
)

func TestEnabledPaymentModuleKeepsItsAccountUntilCheckedDisable(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "rp-payment-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	root := filepath.Join(dir, "modules")
	binary := filepath.Join(dir, "stripe")
	artifact := filepath.Join(dir, "stripe.rpmodule")
	if out, err := exec.Command("go", "build", "-o", binary, "app/modules/stripe").CombinedOutput(); err != nil {
		t.Fatalf("build stripe: %v %s", err, out)
	}
	if err := pack(binary, shopmodules.Stripe, "1.0.0", artifact, ""); err != nil {
		t.Fatal(err)
	}
	info, err := verify(artifact, io.Discard, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := install(root, artifact, info.Digest, nil); err != nil {
		t.Fatal(err)
	}
	env := filepath.Join(dir, "stripe.env")
	configure := func(account string) {
		t.Helper()
		raw := "STRIPE_ACCOUNT_ID=" + account + "\nSTRIPE_SECRET_KEY=sk_test_fixture\nSTRIPE_WEBHOOK_SECRET=whsec_fixture\n"
		if err := os.WriteFile(env, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	configure("acct_fixture")
	if err := enable(root, shopmodules.Stripe, env, true); err != nil {
		t.Fatal(err)
	}
	before, err := shopmodules.Load(root)
	if err != nil || len(before) != 1 || !before[0].Enabled {
		t.Fatalf("registro iniziale: %v", err)
	}
	if err := enable(root, shopmodules.Stripe, env, true); err != nil {
		t.Fatalf("stessa configurazione: %v", err)
	}
	configure("acct_other")
	if err := enable(root, shopmodules.Stripe, env, true); err == nil || !strings.Contains(err.Error(), "disabilita il modulo") {
		t.Fatalf("cambio conto: %v", err)
	}
	t.Setenv("DB_WRITE_URL", "")
	t.Setenv("DATABASE_URL", "")
	if err := enable(root, shopmodules.Stripe, "", false); err == nil {
		t.Fatal("disabilitazione senza verifica PostgreSQL")
	}
	after, err := shopmodules.Load(root)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("il registro è cambiato: %v", err)
	}
}
