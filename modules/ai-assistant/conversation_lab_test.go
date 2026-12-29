package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.laravel.com"
	"go.laravel.com/config"

	"app/internal/shopmodules"
)

type dialogueCase struct {
	ID       string   `json:"id"`
	Locale   string   `json:"locale"`
	Messages []string `json:"messages"`
	Want     []string `json:"want"`
	Search   string   `json:"search"`
	Avoid    string   `json:"avoid"`
}

type dialogueResult struct {
	Model   string              `json:"model"`
	ID      string              `json:"id"`
	Turn    int                 `json:"turn"`
	Message string              `json:"message"`
	Advice  *shopmodules.Advice `json:"advice,omitempty"`
	Millis  int64               `json:"ms"`
	Input   uint64              `json:"input"`
	Output  uint64              `json:"output"`
	Error   string              `json:"error,omitempty"`
	Misses  []string            `json:"misses,omitempty"`
}

func TestRemoCommercialDialogues(t *testing.T) {
	raw, err := os.ReadFile("../../docs/modulo-ai/conversazioni.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []dialogueCase
	if err = json.Unmarshal(raw, &cases); err != nil || len(cases) != 50 {
		t.Fatal(err, len(cases))
	}
	seen := map[string]bool{}
	for _, c := range cases {
		if c.ID == "" || seen[c.ID] || len(c.Messages) != 3 || len(c.Want) == 0 {
			t.Fatal(c.ID)
		}
		seen[c.ID] = true
		for _, s := range c.Messages {
			if !(shopmodules.ConversationInput{Locale: c.Locale, Message: s}).Valid() {
				t.Fatal(c.ID, s)
			}
		}
		for _, p := range append([]string{c.Search, c.Avoid}, c.Want...) {
			regexp.MustCompile("(?i)" + p)
		}
	}
	path := os.Getenv("REMO_LAB_REPORT")
	if path == "" {
		t.Skip("impostare REMO_LAB_REPORT per la prova locale con oMLX")
	}
	models := shopmodules.AIModels()
	if model := os.Getenv("REMO_LAB_MODEL"); model != "" {
		if !slices.Contains(models, model) {
			t.Fatal("modello non configurato", model)
		}
		models = []string{model}
	}
	if id := os.Getenv("REMO_LAB_CASE"); id != "" {
		if !seen[id] {
			t.Fatal("conversazione sconosciuta", id)
		}
		cases = slices.DeleteFunc(cases, func(c dialogueCase) bool { return c.ID != id })
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("SHOP_AI_SETTINGS", filepath.Join(home, ".omlx", "settings.json"))
	app, err := laravel.New(laravel.Options{Env: config.NewEnv(map[string]string{"APP_ENV": "testing"})})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	prev := http.DefaultTransport
	http.DefaultTransport = localOnly{inferenceTransport}
	defer func() { http.DefaultTransport = prev }()
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	enc := json.NewEncoder(file)
	var lock sync.Mutex
	for _, model := range models {
		run := func(c dialogueCase) {
			var history []shopmodules.Exchange
			for i, msg := range c.Messages {
				input := shopmodules.ConversationInput{Locale: c.Locale, Message: msg, History: history}
				start := time.Now()
				out, err := generate(app.Context(context.Background()), shopmodules.AIInput{Model: model, Scope: "@catalog", Conversation: &input})
				r := dialogueResult{Model: model, ID: c.ID, Turn: i + 1, Message: msg, Advice: out.Advice, Millis: time.Since(start).Milliseconds(), Input: out.InputTokens, Output: out.OutputTokens}
				if err != nil {
					r.Error = err.Error()
				} else {
					history = append(history, shopmodules.Exchange{Customer: msg, Answer: r.Advice.Reply})
					r.Misses = checkDialogue(c, i, r.Advice)
				}
				lock.Lock()
				if err := enc.Encode(r); err != nil {
					t.Error(err)
				}
				lock.Unlock()
				if r.Error != "" || len(r.Misses) > 0 {
					t.Errorf("%s %s turno %d: %s %v", model, c.ID, i+1, r.Error, r.Misses)
				}
			}
		}
		run(dialogueCase{ID: "warmup", Locale: "it", Messages: []string{"Vorrei qualche idea per ringraziare i volontari."}})
		var wg sync.WaitGroup
		for lane := range 2 {
			wg.Go(func() {
				for i := lane; i < len(cases); i += 2 {
					run(cases[i])
				}
			})
		}
		wg.Wait()
		t.Log(model, "completato")
	}
}

func checkDialogue(c dialogueCase, i int, a *shopmodules.Advice) []string {
	var misses []string
	if strings.Count(a.Reply, "?") > 1 {
		misses = append(misses, "domande multiple")
	}
	if len([]rune(a.Reply)) < 20 {
		misses = append(misses, "risposta troppo breve")
	}
	if i == 0 && c.ID == "gadget-logo" && (a.Search != "" || !regexp.MustCompile(`(?i)bors|shopper|taccuin|penn|tazz|borracc|portachiav|blocch`).MatchString(a.Reply)) {
		misses = append(misses, "idee iniziali")
	}
	if i != 2 {
		return misses
	}
	for _, p := range c.Want {
		if !regexp.MustCompile("(?i)" + p).MatchString(a.Reply + " " + a.Search) {
			misses = append(misses, fmt.Sprintf("manca %s", p))
		}
	}
	if c.Search == "" && a.Search != "" || !regexp.MustCompile("(?i)"+c.Search).MatchString(a.Search) {
		misses = append(misses, "passaggio alla ricerca")
	}
	if c.Avoid != "" && regexp.MustCompile("(?i)"+c.Avoid).MatchString(a.Reply+" "+a.Search) {
		misses = append(misses, "esclusione o promessa")
	}
	return misses
}
