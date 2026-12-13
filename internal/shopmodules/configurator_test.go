package shopmodules

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

func TestConfiguratorContractAndSocket(t *testing.T) {
	root, err := os.MkdirTemp("/tmp", "pilot-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	if err := EnsureToken(root, Configurator); err != nil {
		t.Fatal(err)
	}
	entry := Entry{ID: Configurator, Version: "1.0.0", Digest: Digest([]byte("package")), Enabled: true}
	client, err := NewConfiguratorClient(root, entry)
	if err != nil {
		t.Fatal(err)
	}
	js, css := []byte("export function mount(){}"), []byte(".pilot{}")
	d := Descriptor{ID: Configurator, Version: entry.Version, Protocol: Protocol, Capability: ProductExtension}
	info := ExtensionContract{Descriptor: d, API: 1, UI: 1, Schema: 1, JS: Digest(js), CSS: Digest(css)}
	for _, field := range []*int{&info.API, &info.UI, &info.Schema} {
		*field = 2
		if info.compatible(d) {
			t.Fatal("unsupported contract accepted")
		}
		*field = 1
	}
	info.Rules = 2
	if info.compatible(d) {
		t.Fatal("unsupported rules accepted")
	}
	info.Rules = 0
	socket := Socket(root, Configurator)
	if err := ServeConfigurator(t.Context(), socket, client.token, entry.Digest, info, css, js, nil, nil); !errors.Is(err, ErrContract) {
		t.Fatal("asset hash mismatch accepted")
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- ServeConfigurator(ctx, socket, client.token, entry.Digest, info, js, css, nil, nil) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	deadline := time.Now().Add(2 * time.Second)
	for client.Ready(ctx) != nil && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if err := client.Ready(ctx); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(client.RulesReady(ctx), ErrContract) {
		t.Fatal("UI-only pilot accepted as pricing engine")
	}
	wrong := *client
	wrong.token = Digest([]byte("wrong"))
	if wrong.Ready(ctx) == nil {
		t.Fatal("invalid token accepted")
	}
	wrong = *client
	wrong.entry.Digest = Digest([]byte("old"))
	if wrong.Ready(ctx) == nil {
		t.Fatal("stale package accepted")
	}
	wrong = *client
	wrong.entry.Version = "2.0.0"
	if !errors.Is(wrong.Ready(ctx), ErrContract) {
		t.Fatal("wrong version accepted")
	}
}

func TestConfiguratorSplitAssetContract(t *testing.T) {
	d := Descriptor{ID: Configurator, Version: "4.0.0", Capability: ProductExtension, Protocol: Protocol}
	sum := Digest([]byte("asset"))
	info := ExtensionContract{Descriptor: d, API: 1, Schema: 1, Rules: 1, UI: 2, JS: sum, CSS: sum}
	if !info.compatible(d) {
		t.Fatal("legacy combined bundle rejected")
	}
	info.UI = 3
	if info.compatible(d) {
		t.Fatal("missing administration bundle accepted")
	}
	info.Assets = map[string]string{"admin.js": sum, "admin.css": sum, "003.webp": sum}
	if !info.compatible(d) {
		t.Fatal("split bundle rejected")
	}
	for _, name := range []string{"../003.webp", "pilot.js", "file.html", "current", "003.svg"} {
		info.Assets[name] = sum
		if info.compatible(d) {
			t.Fatalf("invalid asset %q accepted", name)
		}
		delete(info.Assets, name)
	}
	info.Assets["003.webp"] = "invalid"
	if info.compatible(d) {
		t.Fatal("invalid image digest accepted")
	}
}
