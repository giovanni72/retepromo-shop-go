package shops

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"app/internal/shopmodules"
)

// Only the node knows the inference binding. The administrative application
// authenticates the operator and validates the prompt before any inference.
func (n *Network) backoffice(w http.ResponseWriter, r *http.Request, t *traffic, next http.Handler, settings func(context.Context) (AISettings, error)) {
	w.Header().Set("Cache-Control", "private, no-store")
	ctx, cancel := context.WithTimeout(r.Context(), 52*time.Second)
	defer cancel()
	if n.SearchClient == nil {
		w.WriteHeader(404)
		return
	}
	current, err := settings(ctx)
	if err != nil || (current.Model != "" && !(shopmodules.AIInput{Model: current.Model}).Valid()) {
		w.WriteHeader(404)
		return
	}
	client := n.SearchClient(ctx)
	if client == nil {
		w.WriteHeader(503)
		return
	}
	if r.URL.Path != "/admin/remo/interpret" || r.Method != "POST" {
		t.serve(w, r, next)
		return
	}
	r.Header.Del("Accept-Encoding")
	r.Header.Set("Accept", "application/json")
	rec := httptest.NewRecorder()
	t.serve(rec, r.WithContext(ctx), next)
	for _, cookie := range rec.Header().Values("Set-Cookie") {
		w.Header().Add("Set-Cookie", cookie)
	}
	var prompt shopmodules.AdminPrompt
	if rec.Code != 200 {
		if rec.Code >= 400 {
			w.WriteHeader(rec.Code)
		} else {
			w.WriteHeader(403)
		}
		return
	}
	if json.Unmarshal(rec.Body.Bytes(), &prompt) != nil || !prompt.Valid() {
		w.WriteHeader(422)
		return
	}
	model := current.Model
	if prompt.Model != "" {
		model = prompt.Model
	}
	if model == "" {
		w.WriteHeader(409)
		return
	}
	out, err := client.Generate(ctx, shopmodules.AIInput{Admin: &prompt, Model: model, Scope: current.Scope, Policy: current.Policy})
	if err != nil {
		w.WriteHeader(503)
		return
	}
	after, err := settings(ctx)
	if err != nil || after != current || n.SearchClient(ctx) != client {
		w.WriteHeader(409)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out.Plan.Grounded(prompt.Question))
}

func backofficePath(r *http.Request) bool {
	return strings.HasPrefix(r.URL.Path, "/admin/remo/")
}
