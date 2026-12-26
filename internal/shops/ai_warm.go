package shops

import (
	"context"
	"log/slog"
	"os"
	"time"

	"app/internal/shopmodules"
)

// Warm only assigned models, once per backend and worker lifetime. A failed
// probe stays eligible for the next pass. No customer data enters the prompt.
func (n *Network) StartAIWarmup() {
	if n.SearchClient == nil || n.registry == nil || n.moduleRoot == "" || n.life == nil {
		return
	}
	n.tasks.Go(func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		var socket os.FileInfo
		warmed := map[warmKey]bool{}
		for {
			current, err := os.Stat(shopmodules.Socket(n.moduleRoot, shopmodules.Assistant))
			if err != nil {
				socket = nil
			} else {
				if socket == nil || !os.SameFile(socket, current) {
					clear(warmed)
				}
				socket = current
				if client := n.SearchClient(n.life); client != nil {
					if settings, err := n.warmAssignments(n.life); err == nil {
						warmed = warmModels(n.life, warmed, settings, func(ctx context.Context, in shopmodules.AIInput) bool {
							if !n.warmCurrent(ctx, in) {
								return false
							}
							result, err := client.Generate(ctx, in)
							if err != nil || result.Text == "" {
								if ctx.Err() == nil {
									slog.Warn("Precaricamento AI rinviato", "inference", in.Scope, "model", in.Model)
								}
								return false
							}
							return n.SearchClient(ctx) == client && n.warmCurrent(ctx, in)
						})
					}
				}
			}
			select {
			case <-n.life.Done():
				return
			case <-ticker.C:
			}
		}
	})
}

type warmKey struct{ Backend, Model, Scope string }

func warmModels(ctx context.Context, previous map[warmKey]bool, assignments []AISettings, probe func(context.Context, shopmodules.AIInput) bool) map[warmKey]bool {
	next := make(map[warmKey]bool)
	for _, s := range assignments {
		if ctx.Err() != nil {
			break
		}
		in := shopmodules.AIInput{Scope: s.Scope, Policy: s.Policy.Defaults(), Model: s.Model}
		if !shopmodules.ValidScope(in.Scope) || !in.Valid() {
			continue
		}
		key := warmKey{Backend: in.Policy.Backend, Model: in.Model}
		if key.Backend != "local" {
			key.Scope = in.Scope
		}
		if _, ok := next[key]; !ok {
			next[key] = previous[key] || probe(ctx, in)
		}
	}
	return next
}

func (n *Network) warmAssignments(ctx context.Context) ([]AISettings, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var list []AISettings
	if !n.satellite {
		catalog, err := n.CatalogAISettings(ctx)
		if err != nil {
			return nil, err
		}
		list = append(list, catalog)
	}
	rows, err := n.registry.Query(ctx, `SELECT id,ai_model,ai_policy FROM public.managed_shops
 WHERE node_id='local' AND hold='' AND removal='' AND 'ai-assistant'=ANY(modules) AND ai_model<>'' ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var s AISettings
		if err := rows.Scan(&s.Scope, &s.Model, &s.Policy); err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, rows.Err()
}

func (n *Network) warmCurrent(ctx context.Context, in shopmodules.AIInput) bool {
	if in.Scope == CatalogAI {
		s, e := n.CatalogAISettings(ctx)
		return e == nil && s.Model == in.Model && s.Policy == in.Policy
	}
	var policy shopmodules.InferencePolicy
	err := n.registry.QueryRow(ctx, `SELECT ai_policy FROM public.managed_shops
 WHERE id=$1 AND ai_model=$2 AND node_id='local' AND hold='' AND removal='' AND 'ai-assistant'=ANY(modules)`, in.Scope, in.Model).Scan(&policy)
	return err == nil && policy.Defaults() == in.Policy
}
