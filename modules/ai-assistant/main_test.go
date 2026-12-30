package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"go.laravel.com"
	"go.laravel.com/ai"
	"go.laravel.com/aitest"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"

	"app/internal/shopmodules"
)

func TestRemoStructuredOutputBudgets(t *testing.T) {
	c := laraveltest.New(t, laravel.Options{Env: config.NewEnv(map[string]string{"APP_ENV": "testing"})})
	for _, tt := range []struct {
		field      string
		conditions int
		tokens     int
	}{
		{"rules", 0, 3072},
		{"observations", 3, 704},
		{"observations", 12, 2432},
	} {
		t.Run(tt.field+"-"+strconv.Itoa(tt.conditions), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body struct {
					MaxTokens int `json:"max_tokens"`
					Format    struct {
						Type       string
						JSONSchema struct {
							Schema struct {
								Type       string
								Properties map[string]struct{ Type string }
							}
						} `json:"json_schema"`
					} `json:"response_format"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				schema := body.Format.JSONSchema.Schema
				if body.MaxTokens != tt.tokens || body.Format.Type != "json_schema" || schema.Type != "object" ||
					len(schema.Properties) != 1 || schema.Properties[tt.field].Type != "array" {
					t.Errorf("richiesta incompatibile con il ponte oMLX: %d token, formato %q, schema %q", body.MaxTokens, body.Format.Type, schema.Type)
				}
				w.WriteHeader(http.StatusUnprocessableEntity)
			}))
			defer server.Close()
			in := shopmodules.AIInput{Model: shopmodules.Qwen4}
			var err error
			if tt.conditions == 0 {
				in.Instructions = &shopmodules.InstructionInput{Section: "printing", Lines: []string{"Per le polo usa P1"}}
				_, err = compileNotes(c.Context(), in, server.URL, "fixture")
			} else {
				in.Vision = &shopmodules.VisionInput{Conditions: make([]string, tt.conditions)}
				_, err = observe(c.Context(), in, server.URL, "fixture")
			}
			if err != shopmodules.ErrInferenceInvalid {
				t.Fatalf("rifiuto del ponte inatteso: %v", err)
			}
		})
	}
}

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

func TestCatalogueFamilies(t *testing.T) {
	known := []string{"Borracce", "Tazze", "Zaini", "Penne", "Matite"}
	if got := catalogueFamilies(known, " tazze |Inesistente|Tazze|penne|Zaini|Borracce|Matite"); got != "Tazze|Penne|Zaini|Borracce" {
		t.Fatal(got)
	}
	if got := catalogueFamilies(nil, "Tazze"); got != "" {
		t.Fatal(got)
	}
}

func TestConversationCorrectsUnverifiedClaims(t *testing.T) {
	c := laraveltest.New(t, laravel.Options{Env: config.NewEnv(map[string]string{"APP_ENV": "testing"})})
	fake := aitest.New(c).PreventStrayPrompts()
	bad := shopmodules.Advice{Reply: "Sconto del 30% garantito"}
	good := shopmodules.Advice{Reply: "Per la fiera prenderei in considerazione delle shopper. Quanti visitatori aspetti?"}
	fake.Respond(aitest.Structured(bad), aitest.Structured(good), aitest.Structured(bad), aitest.Structured(bad))
	in := shopmodules.AIInput{Model: shopmodules.Qwen4, Conversation: &shopmodules.ConversationInput{Locale: "it", Message: "Idee per la fiera?"}}
	out, err := converse(c.Context(), in, endpoint, "fixture")
	if err != nil || out.Advice == nil || *out.Advice != good {
		t.Fatal(out, err)
	}
	out, err = converse(c.Context(), in, endpoint, "fixture")
	if err != shopmodules.ErrInferenceInvalid || out.Advice != nil {
		t.Fatal(out, err)
	}
	fake.AssertPromptedCount(4)
	in.Conversation.Catalogue = []string{"Tazze"}
	bad.Families = "Tazze"
	fake.Respond(aitest.Structured(bad), aitest.Structured(bad))
	out, err = converse(c.Context(), in, endpoint, "fixture")
	if err != nil || out.Advice == nil || out.Advice.Families != "Tazze" || out.Advice.Reply == bad.Reply {
		t.Fatal(out, err)
	}
	bad.Search = "Tazze 5000 pezzi"
	fake.Respond(aitest.Structured(bad), aitest.Structured(bad))
	if _, err = converse(c.Context(), in, endpoint, "fixture"); err != shopmodules.ErrInferenceInvalid {
		t.Fatal(err)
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

func TestLocalColorEstimatesValidateEachNumberAndHex(t *testing.T) {
	c := laraveltest.New(t, laravel.Options{Env: config.NewEnv(map[string]string{"APP_ENV": "testing"})})
	fake := aitest.New(c).PreventStrayPrompts()
	input := shopmodules.ColorInput{Rows: []shopmodules.ColorName{{Number: 1, Name: "Salvia"}, {Number: 2, Name: "X"}}}
	in := shopmodules.AIInput{Model: shopmodules.Qwen4, Colors: &input}
	if !in.Valid() {
		t.Fatal("valid colour request rejected")
	}
	mixed := in
	mixed.Product = "Other"
	if mixed.Valid() {
		t.Fatal("mixed prompt accepted")
	}
	good := shopmodules.ColorPlan{Colors: []shopmodules.ColorEstimate{{Number: 1, HexCodes: []string{"#A3B18A"}}, {Number: 2, HexCodes: []string{}}}}
	fake.Respond(aitest.Structured(good))
	out, err := estimateColors(c.Context(), in, endpoint, "fixture")
	if err != nil || out.Colors == nil || out.Colors.Colors[0].HexCodes[0] != "#A3B18A" {
		t.Fatal(out, err)
	}
	for _, invalid := range []shopmodules.ColorEstimate{
		{Number: 1, HexCodes: []string{"#123456"}},
		{Number: 2, HexCodes: []string{"#xyz"}},
		{Number: 2, HexCodes: []string{"#ffffff", "/catalog-media/8/original"}},
		{Number: 2, HexCodes: []string{"#ffffff", "#000000", "#223344", "#334455"}},
	} {
		bad := shopmodules.ColorPlan{Colors: []shopmodules.ColorEstimate{good.Colors[0], invalid}}
		if input.Accepts(bad) {
			t.Fatalf("invalid response accepted: %+v", bad)
		}
	}
	fake.Respond(aitest.Structured(shopmodules.ColorPlan{Colors: good.Colors[:1]}))
	if _, err := estimateColors(c.Context(), in, endpoint, "fixture"); err != shopmodules.ErrInferenceInvalid {
		t.Fatal("invalid batch", err)
	}
	malformed := shopmodules.ColorEstimate{Number: 2, HexCodes: []string{"#FF0000", "#FFFF00','#00FF00"}}
	fake.Respond(aitest.Structured(shopmodules.ColorPlan{Colors: []shopmodules.ColorEstimate{good.Colors[0], malformed}}))
	out, err = estimateColors(c.Context(), in, endpoint, "fixture")
	if err != nil || out.Colors == nil || !input.Accepts(*out.Colors) || out.Colors.Colors[0].HexCodes[0] != "#A3B18A" || len(out.Colors.Colors[1].HexCodes) != 0 {
		t.Fatal("invalid estimate must be isolated", out, err)
	}
}

func TestAutomaticColorConfidence(t *testing.T) {
	reference := []string{"#0000ff", "#ffffff"}
	for _, tc := range []struct {
		codes             []string
		certain, reliable bool
	}{
		{[]string{"#1122EE", "#fffEFA"}, true, true},
		{[]string{"#1122EE", "#fffEFA"}, false, false},
		{[]string{"#ff0000", "#ffffff"}, true, false},
		{[]string{"#1122ee"}, true, false},
		{[]string{"#1122ee", "#xxxxxx"}, true, false},
		{[]string{}, true, false},
	} {
		color := shopmodules.ColorEstimate{HexCodes: tc.codes, Certain: tc.certain}
		if color.Reliable(reference) != tc.reliable {
			t.Errorf("unexpected confidence for %+v", color)
		}
	}
	if (shopmodules.ColorEstimate{HexCodes: []string{"#abcdef", "#ABCDEF"}, Certain: true}).Reliable(nil) {
		t.Error("repeated colour")
	}
}
