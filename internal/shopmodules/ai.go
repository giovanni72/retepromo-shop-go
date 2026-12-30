package shopmodules

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"
)

const (
	Assistant = "ai-assistant"
	Inference = "ai-inference"
)

//go:embed ai_models.json
var modelManifest []byte

var modelIDs = func() []string {
	var models []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(modelManifest, &models); err != nil {
		panic(err)
	}
	var ids []string
	for _, m := range models {
		if m.ID == "" || slices.Contains(ids, m.ID) {
			panic("invalid AI model manifest")
		}
		ids = append(ids, m.ID)
	}
	return ids
}()

// Stable names retained for the lab and module fixtures.
var Qwen4, Mistral = modelIDs[0], modelIDs[1]

func AIModels() []string { return slices.Clone(modelIDs) }

var ErrAI = errors.New("verifica oMLX non riuscita")

type AIInput struct {
	Colors       *ColorInput        `json:"colors,omitempty"`
	Conversation *ConversationInput `json:"conversation,omitempty"`
	Vision       *VisionInput       `json:"vision,omitempty"`
	Instructions *InstructionInput  `json:"instructions,omitempty"`
	Category     *CategoryInput     `json:"category,omitempty"`
	Admin        *AdminPrompt       `json:"admin,omitempty"`
	Scope        string             `json:"scope,omitempty"`
	Policy       InferencePolicy    `json:"policy"`
	Model        string             `json:"model"`
	Search       *SearchInput       `json:"search,omitempty"`
	Product      string             `json:"product"`
}

func (in AIInput) Valid() bool {
	if in.Colors != nil && (!in.Colors.Valid() || in.Conversation != nil || in.Vision != nil || in.Instructions != nil || in.Search != nil || in.Category != nil || in.Admin != nil || in.Product != "") {
		return false
	}
	if in.Conversation != nil && (!in.Conversation.Valid() || in.Search != nil || in.Admin != nil || in.Vision != nil || in.Instructions != nil || in.Category != nil || in.Product != "") {
		return false
	}
	if in.Vision != nil && (!in.Vision.Valid() || in.Instructions != nil || in.Category != nil || in.Admin != nil || in.Search != nil || in.Product != "") {
		return false
	}
	if in.Instructions != nil && (!in.Instructions.Valid() || in.Category != nil || in.Admin != nil || in.Search != nil || in.Product != "") {
		return false
	}
	if in.Category != nil && (in.Admin != nil || in.Search != nil || in.Product != "" || !in.Category.Valid()) {
		return false
	}
	if in.Admin != nil && (!in.Admin.Valid() || in.Search != nil || in.Product != "") {
		return false
	}
	return in.Policy.Valid() && (in.Scope == "" || ValidScope(in.Scope)) && slices.Contains(modelIDs, in.Model) && len(in.Product) <= 1200 && (in.Search == nil || (in.Product == "" && in.Search.Valid()))
}

type AIOutput struct {
	Colors       *ColorPlan          `json:"colors,omitempty"`
	Advice       *Advice             `json:"advice,omitempty"`
	Vision       *VisionResult       `json:"vision,omitempty"`
	Instructions *InstructionPlan    `json:"instructions,omitempty"`
	Prediction   *CategoryPrediction `json:"prediction,omitempty"`
	Plan         *ProductPlan        `json:"plan,omitempty"`
	InputTokens  uint64              `json:"input_tokens,omitempty"`
	OutputTokens uint64              `json:"output_tokens,omitempty"`
	Filters      *SearchFilters      `json:"filters,omitempty"`
	Text         string              `json:"text"`
	Tokens       uint64              `json:"tokens"`
}

type AIClient struct {
	descriptor Descriptor
	token      string
	client     *http.Client
}

func NewAIClient(root string, entry Entry) (*AIClient, error) {
	token, err := Token(root, Assistant)
	if err != nil {
		return nil, err
	}
	return &AIClient{Descriptor{ID: Assistant, Protocol: Protocol, Capability: Inference, Version: entry.Version}, token, unixClient(Socket(root, Assistant), 55*time.Second)}, nil
}

func (c *AIClient) call(ctx context.Context, method, path string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://module"+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set(scopeHeader, c.descriptor.Version)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.client.Do(req)
	if err != nil {
		return ErrAI
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || decodeJSON(res.Body, 16<<10, out) != nil {
		return ErrAI
	}
	return nil
}

func (c *AIClient) Ready(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var d Descriptor
	if c.call(ctx, "GET", "/health", nil, &d) != nil || d != c.descriptor {
		return ErrAI
	}
	return nil
}

func (c *AIClient) Version() string { return c.descriptor.Version }

func (in AIInput) acceptsOutput(out AIOutput) bool {
	switch {
	case in.Colors != nil:
		return out.Colors != nil && in.Colors.Accepts(*out.Colors)
	case in.Conversation != nil:
		return out.Advice != nil && in.Conversation.Accepts(*out.Advice)
	case in.Vision != nil:
		return out.Vision != nil && in.Vision.Accepts(*out.Vision)
	case in.Instructions != nil:
		return out.Instructions != nil && in.Instructions.Accepts(*out.Instructions)
	case in.Category != nil:
		return out.Prediction != nil && in.Category.Accepts(*out.Prediction)
	case in.Admin != nil:
		return out.Plan != nil
	case in.Search != nil:
		return out.Filters != nil && in.Search.Accepts(*out.Filters)
	default:
		return out.Text != ""
	}
}

func (c *AIClient) Generate(ctx context.Context, in AIInput) (AIOutput, error) {
	var out AIOutput
	if !ValidScope(in.Scope) || !in.Valid() || c.call(ctx, "POST", "/generate", in, &out) != nil || !in.acceptsOutput(out) {
		return AIOutput{}, ErrAI
	}
	return out, nil
}

func ServeAI(ctx context.Context, socket, token string, d Descriptor, generate func(context.Context, AIInput) (AIOutput, error)) error {
	if d.ID != Assistant || d.Capability != Inference || d.Protocol != Protocol {
		return ErrAI
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { json.NewEncoder(w).Encode(d) })
	queue := newInferenceQueue()
	mux.HandleFunc("GET /stats", func(w http.ResponseWriter, r *http.Request) {
		scope := r.URL.Query().Get("scope")
		if !ValidScope(scope) {
			w.WriteHeader(400)
			return
		}
		json.NewEncoder(w).Encode(queue.snapshot(scope))
	})
	mux.HandleFunc("POST /generate", func(w http.ResponseWriter, r *http.Request) {
		var in AIInput
		if decodeJSON(r.Body, 1<<20, &in) != nil || !ValidScope(in.Scope) || !in.Valid() {
			w.WriteHeader(400)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 51*time.Second)
		defer cancel()
		start := time.Now()
		release, ok := queue.acquire(ctx, in)
		if !ok {
			reason := ErrInferenceBusy
			if ctx.Err() != nil {
				reason = ctx.Err()
			}
			queue.record(in.Scope, start, AIOutput{}, reason)
			w.WriteHeader(429)
			return
		}
		defer release()
		out, err := generate(ctx, in)
		queue.record(in.Scope, start, out, err)
		if err != nil {
			w.WriteHeader(503)
			return
		}
		json.NewEncoder(w).Encode(out)
	})
	return serve(ctx, socket, token, authorizeModule(token, d.Version, mux), 54*time.Second, 52*time.Second)
}
