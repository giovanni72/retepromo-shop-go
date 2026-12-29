package shops

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"app/internal/releasefeed"
	"app/internal/shopmodules"
)

const ConversationPath = "/assistant/conversation"

// A colour alone must not replace a missing product ("black backpacks").
func searchTerm(query string, filters shopmodules.SearchFilters) string {
	if filters.Partial && filters.Term == "" && filters.Category == "" {
		return query
	}
	return filters.Term
}

type cachedSearch struct {
	filters shopmodules.SearchFilters
	expires time.Time
}
type searchCache struct {
	mu    sync.Mutex
	items map[[32]byte]cachedSearch
}

func (c *searchCache) interpret(ctx context.Context, client *shopmodules.AIClient, scope, locale string, settings AISettings, input shopmodules.SearchInput) (shopmodules.SearchFilters, error) {
	data, _ := json.Marshal([]any{scope, locale, settings, client.Version(), input})
	key := sha256.Sum256(data)
	c.mu.Lock()
	hit, ok := c.items[key]
	c.mu.Unlock()
	if ok && time.Now().Before(hit.expires) {
		return hit.filters, nil
	}
	out, err := client.Generate(ctx, shopmodules.AIInput{Scope: settings.Scope, Policy: settings.Policy, Model: settings.Model, Search: &input})
	if err != nil {
		return shopmodules.SearchFilters{}, err
	}
	c.store(key, *out.Filters, time.Now())
	return *out.Filters, nil
}

func (c *searchCache) store(key [32]byte, filters shopmodules.SearchFilters, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.items == nil {
		c.items = make(map[[32]byte]cachedSearch)
	}
	if _, exists := c.items[key]; !exists && len(c.items) >= 512 {
		var oldest [32]byte
		var first time.Time
		for k, item := range c.items {
			if first.IsZero() || item.expires.Before(first) {
				oldest, first = k, item.expires
			}
		}
		delete(c.items, oldest)
	}
	c.items[key] = cachedSearch{filters, now.Add(5 * time.Minute)}
}

func (n *Network) assistantEnabled(s Store) bool {
	return n.searchEnabled(s) && slices.Contains(s.Modules, shopmodules.Configurator)
}

func (n *Network) searchEnabled(s Store) bool {
	return slices.Contains(s.Modules, shopmodules.Assistant)
}

func (n *Network) searchSettings(ctx context.Context, s Store) (AISettings, error) {
	var current AISettings
	err := n.registry.QueryRow(ctx, `SELECT ai_model,ai_version,module_revision,ai_policy FROM public.managed_shops
 WHERE id=$1 AND domain=$2 AND module_revision=$3 AND node_id='local' AND hold='' AND removal=''
 AND 'ai-assistant'=ANY(modules) AND ai_model<>''`, s.ID, s.Domain, s.Revision).Scan(&current.Model, &current.Version, &current.Revision, &current.Policy)
	current.Scope = s.ID
	current.Policy = current.Policy.Defaults()
	return current, err
}

type searchTarget struct {
	key, origin string
	assistant   bool
	settings    func(context.Context) (AISettings, error)
}

type storefrontRequest struct {
	Conversation       *shopmodules.ConversationInput
	Quantity           int `json:"quantity"`
	Input              shopmodules.SearchInput
	Locale             string
	Categories, Brands map[string]string
}

func (v storefrontRequest) valid(conversation bool) bool {
	if conversation {
		return v.Conversation != nil && v.Conversation.Valid()
	}
	return v.Conversation == nil && v.Input.Valid()
}

func (n *Network) assistantReady(ctx context.Context, settings func(context.Context) (AISettings, error)) bool {
	if n.SearchClient == nil {
		return false
	}
	current, err := settings(ctx)
	return err == nil && (shopmodules.AIInput{Model: current.Model}).Valid() && n.SearchClient(ctx) != nil
}

func (n *Network) catalogAssistantReady(ctx context.Context) bool {
	return n.CatalogConfigurator != nil && n.CatalogConfigurator(ctx) && n.assistantReady(ctx, n.CatalogAISettings)
}

func (n *Network) catalogSearch(w http.ResponseWriter, r *http.Request, t *traffic, next http.Handler) {
	if CurrentCatalogOperator(r.Context()) == nil {
		http.NotFound(w, r)
		return
	}
	n.searchRequest(w, r, searchTarget{
		key: CatalogAI, origin: n.surfaces.scheme + "catalogo." + n.surfaces.base,
		assistant: n.CatalogConfigurator != nil && n.CatalogConfigurator(r.Context()),
		settings:  n.CatalogAISettings,
	}, t, next)
}

// The tenant handles CSRF, throttling and its public vocabulary. Only the
// coordinator binds the model and policy. Conversations bypass the query cache.
func (n *Network) searchRequest(w http.ResponseWriter, r *http.Request, target searchTarget, t *traffic, next http.Handler) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/json")
	conversation := r.URL.Path == ConversationPath
	if n.SearchClient == nil || conversation && !target.assistant {
		w.WriteHeader(404)
		return
	}
	if r.Method != "POST" && (conversation || r.Method != "GET") {
		w.WriteHeader(405)
		return
	}
	if r.Method == "GET" && !t.allowAIStatus(r, n.trustedProxy, time.Now()) {
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(429)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 52*time.Second)
	defer cancel()
	var vocab storefrontRequest
	if r.Method == "POST" {
		if r.Header.Get("Origin") != target.origin {
			w.WriteHeader(403)
			return
		}
		r = r.WithContext(ctx)
		limit := int64(2048)
		if conversation {
			limit = 48 << 10
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		r.Header.Del("Accept-Encoding")
		r.Header.Set("Accept", "application/json")
		rec := httptest.NewRecorder()
		t.serve(rec, r, next)
		for _, cookie := range rec.Header().Values("Set-Cookie") {
			w.Header().Add("Set-Cookie", cookie)
		}
		if rec.Code != 200 {
			if rec.Code == 429 || rec.Code == 419 {
				w.WriteHeader(rec.Code)
			} else {
				w.WriteHeader(422)
			}
			return
		}
		if json.Unmarshal(rec.Body.Bytes(), &vocab) != nil || !vocab.valid(conversation) {
			w.WriteHeader(422)
			return
		}
	}
	current, err := target.settings(ctx)
	if err != nil || !(shopmodules.AIInput{Model: current.Model}).Valid() {
		w.WriteHeader(404)
		return
	}
	client := n.SearchClient(ctx)
	if client == nil {
		w.WriteHeader(503)
		return
	}
	if r.Method == "GET" {
		json.NewEncoder(w).Encode(map[string]bool{"enabled": true, "assistant": target.assistant})
		return
	}
	if vocab.Input.Chat != "" && !target.assistant {
		w.WriteHeader(404)
		return
	}
	var f shopmodules.SearchFilters
	var response shopmodules.AIOutput
	if conversation {
		if releasefeed.CompareVersion(client.Version(), "1.10.0") < 0 {
			w.WriteHeader(http.StatusNotImplemented)
			return
		}
		if releasefeed.CompareVersion(client.Version(), "1.11.0") < 0 {
			vocab.Conversation.Catalogue = nil
		}
		response, err = client.Generate(ctx, shopmodules.AIInput{
			Scope: current.Scope, Policy: current.Policy, Model: current.Model, Conversation: vocab.Conversation,
		})
	} else {
		f, err = n.searchCache.interpret(ctx, client, target.key, vocab.Locale, current, vocab.Input)
	}
	if err != nil {
		w.WriteHeader(503)
		return
	}
	latest, err := target.settings(ctx)
	if err != nil || latest != current || n.SearchClient(ctx) != client {
		w.WriteHeader(409)
		return
	}
	if conversation {
		response.Advice.KeepQuantity(vocab.Quantity)
		if releasefeed.CompareVersion(client.Version(), "1.11.0") < 0 {
			json.NewEncoder(w).Encode(map[string]string{"reply": response.Advice.Reply, "search": response.Advice.Search})
			return
		}
		json.NewEncoder(w).Encode(response.Advice)
		return
	}
	if f.Category != "" && vocab.Categories[f.Category] == "" || f.Brand != "" && vocab.Brands[f.Brand] == "" {
		w.WriteHeader(422)
		return
	}
	if vocab.Input.Chat != "" {
		normalizeAmounts(vocab.Input.Query, &f)
		json.NewEncoder(w).Encode(map[string]any{"q": f.Term, "brand": vocab.Brands[f.Brand], "category": vocab.Categories[f.Category], "color": f.Color, "available": f.Available, "partial": f.Partial, "quantity": f.Quantity, "compare": f.Compare, "size": f.Size})
		return
	}
	json.NewEncoder(w).Encode(map[string]any{
		"q":        searchTerm(vocab.Input.Query, f),
		"inferred": f.Category != "" && !strings.Contains(strings.ToLower(vocab.Input.Query), strings.ToLower(f.Category)),
		"category": vocab.Categories[f.Category], "brand": vocab.Brands[f.Brand],
		"color": f.Color, "available": f.Available, "partial": f.Partial,
	})
}

// Do not rely on the model for numeric precision or order of alternatives.
var alternativeAmounts = regexp.MustCompile(`(?i)\b([1-9][0-9]{0,5})\s*(?:pezzi|pz|units|pcs)?\s+(?:o|oppure|or|vs|ou|oder)\s+([1-9][0-9]{0,5})\b`)
var fractionalAmounts = regexp.MustCompile(`\d+(?:[.,]\d+)+`)
var amountTokens = regexp.MustCompile(`\b[1-9][0-9]{0,5}\b`)

func normalizeAmounts(q string, f *shopmodules.SearchFilters) {
	q = fractionalAmounts.ReplaceAllString(q, " ")
	tokens := amountTokens.FindAllString(q, -1)
	if len(tokens) == 2 && (f.Quantity > 0 || f.Compare > 0) {
		if parts := alternativeAmounts.FindStringSubmatch(q); parts != nil {
			f.Quantity, _ = strconv.Atoi(parts[1])
			f.Compare, _ = strconv.Atoi(parts[2])
		}
	}
	if !slices.Contains(tokens, strconv.Itoa(f.Quantity)) {
		f.Quantity = 0
	}
	if !slices.Contains(tokens, strconv.Itoa(f.Compare)) || f.Compare == f.Quantity {
		f.Compare = 0
	}
}
