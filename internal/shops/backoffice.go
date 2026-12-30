package shops

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"app/internal/releasefeed"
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
	if r.Method == "POST" && (r.URL.Path == "/admin/remo/print-vision" || r.URL.Path == "/admin/remo/category-vision" || r.URL.Path == "/admin/remo/instructions/vision") {
		if releasefeed.CompareVersion(client.Version(), shopmodules.InstructionWorkerVersion) < 0 {
			w.WriteHeader(426)
			return
		}
		n.vision(ctx, w, r, t, next, settings, current, client)
		return
	}
	if r.Method == "PUT" && (r.URL.Path == "/admin/remo/category-matches" || r.URL.Path == "/admin/remo/print-matches") {
		r.Header.Set(shopmodules.VisionHeader, visionProfile(current, client).Encode())
	}
	printing := r.URL.Path == "/admin/remo/print-analysis"
	analysis := printing || r.URL.Path == "/admin/remo/category-analysis"
	compile := r.URL.Path == "/admin/remo/instructions/interpret"
	colors := r.URL.Path == "/admin/remo/color-analysis"
	if (!colors && !compile && !analysis && r.URL.Path != "/admin/remo/interpret") || r.Method != "POST" {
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
	if rec.Code != 200 {
		if rec.Code >= 400 {
			w.WriteHeader(rec.Code)
		} else {
			w.WriteHeader(403)
		}
		return
	}
	input := shopmodules.AIInput{Model: current.Model, Scope: current.Scope, Policy: current.Policy}
	var prompt shopmodules.AdminPrompt
	var review shopmodules.CategoryPrompt
	var notes shopmodules.InstructionPrompt
	var swatches shopmodules.ColorPrompt
	if colors {
		if releasefeed.CompareVersion(client.Version(), shopmodules.ColorWorkerVersion) < 0 {
			w.WriteHeader(http.StatusUpgradeRequired)
			return
		}
		if json.Unmarshal(rec.Body.Bytes(), &swatches) != nil || !swatches.Input.Valid() || len(swatches.IDs) != len(swatches.Input.Rows) || len(swatches.References) != len(swatches.IDs) {
			w.WriteHeader(422)
			return
		}
		input.Colors = &swatches.Input
		prompt.Model = swatches.Model
	} else if compile {
		if releasefeed.CompareVersion(client.Version(), shopmodules.InstructionWorkerVersion) < 0 {
			w.WriteHeader(426)
			return
		}
		if json.Unmarshal(rec.Body.Bytes(), &notes) != nil || notes.Key == "" || !notes.Input.Valid() {
			w.WriteHeader(422)
			return
		}
		prompt.Model = notes.Model
	} else if analysis {
		minimum := shopmodules.CategoryWorkerVersion
		if printing {
			minimum = shopmodules.PrintWorkerVersion
		}
		if releasefeed.CompareVersion(client.Version(), minimum) < 0 {
			w.WriteHeader(http.StatusUpgradeRequired)
			return
		}
		if json.Unmarshal(rec.Body.Bytes(), &review) != nil || review.Input.Printing != printing || !review.Input.Valid() || len(review.IDs) != len(review.Input.Options) {
			w.WriteHeader(422)
			return
		}
		input.Category = &review.Input
		prompt.Model = review.Model
	} else {
		if json.Unmarshal(rec.Body.Bytes(), &prompt) != nil || !prompt.Valid() {
			w.WriteHeader(422)
			return
		}
		input.Admin = &prompt
	}
	if prompt.Model != "" {
		input.Model = prompt.Model
	}
	if input.Model == "" {
		if analysis || compile || colors {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		w.WriteHeader(409)
		return
	}
	var out shopmodules.AIOutput
	if compile {
		out.Instructions, err = compileInstructions(notes.Input, func(lines shopmodules.InstructionInput) (*shopmodules.InstructionPlan, error) {
			input.Instructions = &lines
			result, err := client.Generate(ctx, input)
			return result.Instructions, err
		})
	} else {
		out, err = client.Generate(ctx, input)
	}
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
	if colors {
		type estimate struct {
			ID       int64    `json:"id"`
			HexCodes []string `json:"hex_codes"`
			Proof    string   `json:"proof,omitempty"`
		}
		rows := make([]estimate, len(swatches.IDs))
		for i, color := range out.Colors.Colors {
			rows[i] = estimate{ID: swatches.IDs[i], HexCodes: color.HexCodes}
			if swatches.Key != "" && color.Reliable(swatches.References[i]) && swatches.Input.Rows[i].PhotoHex == "" {
				rows[i].Proof = shopmodules.ColorProof(swatches.Key, swatches.IDs[i], color.HexCodes)
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"rows": rows, "model": input.Model})
		return
	}
	if compile {
		json.NewEncoder(w).Encode(shopmodules.InstructionResult{Token: notes.Token, Plan: *out.Instructions, Proof: out.Instructions.Proof(notes.Key)})
		return
	}
	if analysis {
		var id int64
		if out.Prediction.Certain && out.Prediction.Choice > 0 {
			id = review.IDs[out.Prediction.Choice-1]
		}
		key := "category"
		if printing {
			key = "code_id"
		}
		json.NewEncoder(w).Encode(map[string]any{key: id, "evidence": out.Prediction.Evidence, "photos": len(review.Input.Photos), "partial": review.Partial})
		return
	}
	json.NewEncoder(w).Encode(out.Plan.Grounded(prompt.Question))
}

// Keep one signed plan in the original order, including mixed drafts.
func compileInstructions(in shopmodules.InstructionInput, generate func(shopmodules.InstructionInput) (*shopmodules.InstructionPlan, error)) (*shopmodules.InstructionPlan, error) {
	plan := &shopmodules.InstructionPlan{Rules: make([]shopmodules.InstructionRule, len(in.Lines))}
	other := shopmodules.InstructionInput{Section: in.Section}
	var positions []int
	for i, line := range in.Lines {
		if shopmodules.PreferMenswear(line) {
			plan.Rules[i] = shopmodules.InstructionRule{Line: i + 1, Area: "categories", Action: "prefer_menswear"}
			continue
		}
		positions = append(positions, i)
		other.Lines = append(other.Lines, line)
	}
	if len(positions) == 0 {
		return plan, nil
	}
	result, err := generate(other)
	if err != nil {
		return nil, err
	}
	if result == nil || !other.Accepts(*result) {
		return nil, shopmodules.ErrInferenceInvalid
	}
	for j, i := range positions {
		plan.Rules[i] = result.Rules[j]
		plan.Rules[i].Line = i + 1
	}
	return plan, nil
}

func backofficePath(r *http.Request) bool {
	return strings.HasPrefix(r.URL.Path, "/admin/remo/")
}
