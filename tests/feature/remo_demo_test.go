package feature_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"testing"

	"app/internal/shopmodules"
	"app/internal/shops"
)

// The browser opens the demo, but sends the assistant's POSTs through pipes to
// this test transaction. No public test endpoint or model switch in the shop.
func TestRemoDemo(t *testing.T) {
	if os.Getenv("REMO_DEMO_BROWSER") != "1" {
		t.Skip("requires local demo, oMLX and browser")
	}
	base, client := remoLab(t)
	for i, model := range shopmodules.AIModels() {
		if only := os.Getenv("REMO_LAB_MODEL"); only != "" && only != model {
			continue
		}
		t.Run(model, func(t *testing.T) {
			shop := base.WithIP(fmt.Sprintf("192.0.2.%d", i+1))
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			cmd := exec.CommandContext(ctx, "node", "../remo-demo.mjs", model)
			cmd.Stderr = os.Stderr
			stdin, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err = cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if cmd.ProcessState == nil {
					cancel()
					cmd.Wait()
				}
			}()
			dec, enc := json.NewDecoder(stdout), json.NewEncoder(stdin)
			for {
				var req struct {
					Path string          `json:"path"`
					Data json.RawMessage `json:"data"`
				}
				if err := dec.Decode(&req); errors.Is(err, io.EOF) {
					break
				} else if err != nil {
					t.Fatal(err)
				}
				var answer any
				switch req.Path {
				case shops.ConversationPath:
					in := shop.PostJSON(req.Path, req.Data).AssertOK().JSON[struct {
						Conversation shopmodules.ConversationInput `json:"conversation"`
						Quantity     int                           `json:"quantity"`
					}]()
					out, err := client.Generate(ctx, shopmodules.AIInput{Model: model, Scope: "@catalog", Conversation: &in.Conversation})
					if err != nil {
						t.Fatal(err)
					}
					out.Advice.KeepQuantity(in.Quantity)
					answer = out.Advice
				case "/ai-search":
					vocab := shop.PostJSON(req.Path, req.Data).AssertOK().JSON[struct {
						Input      shopmodules.SearchInput `json:"input"`
						Brands     map[string]string       `json:"brands"`
						Categories map[string]string       `json:"categories"`
					}]()
					out, err := client.Generate(ctx, shopmodules.AIInput{Model: model, Scope: "@catalog", Search: &vocab.Input})
					if err != nil {
						t.Fatal(err)
					}
					f := out.Filters
					answer = map[string]any{"q": f.Term, "brand": vocab.Brands[f.Brand], "category": vocab.Categories[f.Category], "color": f.Color, "available": f.Available, "partial": f.Partial, "quantity": f.Quantity, "compare": f.Compare, "size": f.Size}
				case "/assistant/recommendations":
					res := shop.PostJSON(req.Path, req.Data).AssertOK()
					for _, offer := range res.JSON[struct {
						Items []catalogueHit `json:"items"`
					}]().Items {
						checkRemoQuote(t, shop, offer)
					}
					answer = json.RawMessage(res.Body)
				default:
					t.Fatal("unexpected browser route", req.Path)
				}
				if err := enc.Encode(answer); err != nil {
					t.Fatal(err)
				}
			}
			if err = cmd.Wait(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
