package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"go.laravel.com"
	"go.laravel.com/ai"
	"go.laravel.com/aitest"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"

	"app/internal/shopmodules"
)

func TestLocalModelGate(t *testing.T) {
	c := laraveltest.New(t, laravel.Options{Env: config.NewEnv(map[string]string{"APP_ENV": "testing"})})
	fake := aitest.New(c).PreventStrayPrompts()
	file := filepath.Join(t.TempDir(), "settings.json")
	t.Setenv("SHOP_AI_SETTINGS", file)
	if err := os.WriteFile(file, []byte(`{"auth":{"api_key":"test-key"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := generate(c.Context(), shopmodules.AIInput{Model: "another-model"}); err == nil {
		t.Fatal("modello non autorizzato")
	}
	fake.AssertNothingPrompted()
	fake.Respond(aitest.Text("Errore"), aitest.Text("PRONTO"), aitest.Text("Borraccia blu"))
	in := shopmodules.AIInput{Model: shopmodules.Qwen4}
	if _, err := generate(c.Context(), in); err == nil {
		t.Fatal("verifica accettata senza conferma del modello")
	}
	if _, err := generate(c.Context(), in); err != nil {
		t.Fatal(err)
	}
	in.Product = "Borraccia blu"
	if out, err := generate(c.Context(), in); err != nil || out.Text != "Borraccia blu" {
		t.Fatal(out, err)
	}
	fake.AssertPromptedCount(3)
}

func TestNoExternalTraffic(t *testing.T) {
	for _, url := range []string{"https://example.com/v1/chat/completions", "http://127.0.0.1:8200/admin"} {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, url, nil)
		if _, err := (localOnly{}).RoundTrip(req); err == nil {
			t.Fatal("destinazione accettata", url)
		}
	}
}

func TestDedicatedBackendBoundToOwner(t *testing.T) {
	c := laraveltest.New(t, laravel.Options{Env: config.NewEnv(map[string]string{"APP_ENV": "testing"})})
	fake := aitest.New(c).PreventStrayPrompts()
	file := filepath.Join(t.TempDir(), "settings.json")
	t.Setenv("SHOP_AI_SETTINGS", file)
	if err := os.WriteFile(file, []byte(`{"backends":{"dedicated":{"inference_id":"shop_aaaaaaaaaaaaaaaaaaaaaaaa","port":8201,"api_key":"test"}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	in := shopmodules.AIInput{Model: shopmodules.Qwen4, Scope: "@catalog", Policy: shopmodules.InferencePolicy{}.Defaults()}
	in.Policy.Backend = "dedicated"
	if _, err := generate(c.Context(), in); err == nil {
		t.Fatal("cross store")
	}
	fake.AssertNothingPrompted()
	in.Scope = "shop_aaaaaaaaaaaaaaaaaaaaaaaa"
	fake.Respond(aitest.Text("PRONTO"))
	if _, err := generate(c.Context(), in); err != nil {
		t.Fatal(err)
	}
}

func TestProviderErrorCategories(t *testing.T) {
	for status, want := range map[int]error{401: shopmodules.ErrInferenceAuth, 429: shopmodules.ErrInferenceBusy, 504: context.DeadlineExceeded, 422: shopmodules.ErrInferenceInvalid, 500: shopmodules.ErrAI} {
		if got := providerFailure(t.Context(), &ai.ProviderError{Status: status, Message: "private text"}); got != want {
			t.Fatal(got)
		}
	}
}

func TestRemoIsolatesTermsImportedFromAnotherInstruction(t *testing.T) {
	c := laraveltest.New(t, laravel.Options{Env: config.NewEnv(map[string]string{"APP_ENV": "testing"})})
	fake := aitest.New(c).PreventStrayPrompts()
	bad := shopmodules.InstructionRule{Line: 1, Area: "printing", Action: "assign", All: []string{"Russell"}, Any: []string{"polo", "felpe"}, Targets: []string{"P1"}}
	second := shopmodules.InstructionRule{Line: 2, Area: "printing", Action: "assign", Any: []string{"polo", "felpe"}, Targets: []string{"P2"}, Visual: "taschino"}
	first := bad
	first.Any = nil
	fake.Respond(aitest.Structured(shopmodules.InstructionPlan{Rules: []shopmodules.InstructionRule{bad, second}}), aitest.Structured(shopmodules.InstructionPlan{Rules: []shopmodules.InstructionRule{first}}))
	input := shopmodules.InstructionInput{Section: "printing", Lines: []string{"Per il marchio Russell usa P1", "Per le polo e le felpe con taschino usa P2"}}
	result, err := compileNotes(c.Context(), shopmodules.AIInput{Model: shopmodules.Qwen4, Instructions: &input}, endpoint, "test")
	if err != nil || result.Instructions == nil || !input.Accepts(*result.Instructions) || len(result.Instructions.Rules[0].Any) != 0 || result.Instructions.Rules[1].Visual != "taschino" {
		t.Fatal(result, err)
	}
	fake.AssertPromptedCount(2)
}
