package shopmodules

import (
	"app/internal/supplierconnectors/camac"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSupplierModuleSocket(t *testing.T) {
	root, err := os.MkdirTemp("/tmp", "rp-koala-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	token := strings.Repeat("a", 64)
	if err := os.WriteFile(filepath.Join(root, Suppliers+".token"), []byte(token), 0o600); err != nil {
		t.Fatal(err)
	}
	module, err := NewSupplierClient(root, Entry{ID: Suppliers, Version: "1.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	end := make(chan error, 1)
	go func() { end <- ServeSuppliers(ctx, Socket(root, Suppliers), token, module.descriptor) }()
	t.Cleanup(func() {
		cancel()
		if err := <-end; err != nil {
			t.Error(err)
		}
	})
	start := time.NewTimer(3 * time.Second)
	defer start.Stop()
	for module.Ready(ctx) != nil {
		select {
		case <-start.C:
			t.Fatal("Supplier socket did not become ready")
		case <-time.After(10 * time.Millisecond):
		}
	}

	if _, err := module.Fetch(ctx, camac.Request{Operation: "brands"}); err == nil {
		t.Fatal("credenziali mancanti accettate")
	}
	module.token = "errato"
	if module.Ready(ctx) == nil {
		t.Fatal("token non verificato")
	}
	module.token = token
	module.descriptor.Version = "2.0.0"
	if module.Ready(ctx) == nil {
		t.Fatal("versione non verificata")
	}
}
