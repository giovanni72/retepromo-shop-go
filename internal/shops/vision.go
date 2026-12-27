package shops

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"

	"app/internal/shopmodules"
)

// One pass for cached observations. At most one extra inference for each
// priority level (specific and general). Only the final decision is public.
func (n *Network) vision(ctx context.Context, w http.ResponseWriter, r *http.Request, t *traffic, next http.Handler, settings func(context.Context) (AISettings, error), current AISettings, client *shopmodules.AIClient) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 513))
	if err != nil || len(body) > 512 {
		w.WriteHeader(422)
		return
	}
	exchange := visionProfile(current, client)
	for pass := 0; pass < 3; pass++ {
		call := r.Clone(ctx)
		call.Body = io.NopCloser(bytes.NewReader(body))
		call.ContentLength = int64(len(body))
		call.Header.Del("Accept-Encoding")
		call.Header.Set("Accept", "application/json")
		call.Header.Set(shopmodules.VisionHeader, exchange.Encode())
		rec := httptest.NewRecorder()
		t.serve(rec, call, next)
		if rec.Code != http.StatusAccepted {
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
			after, err := settings(ctx)
			if err != nil || after != current || n.SearchClient(ctx) != client {
				w.WriteHeader(409)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Write(rec.Body.Bytes())
			return
		}
		var prompt shopmodules.VisionPrompt
		if pass == 2 || json.Unmarshal(rec.Body.Bytes(), &prompt) != nil || prompt.Ticket == "" || !prompt.Input.Valid() {
			w.WriteHeader(409)
			return
		}
		out, err := client.Generate(ctx, shopmodules.AIInput{Model: prompt.Model, Scope: current.Scope, Policy: current.Policy, Vision: &prompt.Input})
		after, e := settings(ctx)
		if e != nil || after != current || n.SearchClient(ctx) != client {
			w.WriteHeader(409)
			return
		}
		exchange.Ticket = prompt.Ticket
		exchange.Answer = nil
		if err == nil {
			exchange.Answer = out.Vision
		}
	}
}

func visionProfile(current AISettings, client *shopmodules.AIClient) shopmodules.VisionExchange {
	return shopmodules.VisionExchange{DefaultModel: current.Model, Profile: current.Scope + "|" + current.Policy.Defaults().Backend + "|" + client.Version()}
}
