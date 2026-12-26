package shops

import (
	"app/internal/shopmodules"
	"context"
	"testing"
)

func TestWarmAssignedModels(t *testing.T) {
	a := AISettings{Scope: CatalogAI, Model: shopmodules.Qwen4}
	b := AISettings{Scope: "shop_aaaaaaaaaaaaaaaaaaaaaaaa", Model: a.Model}
	c := AISettings{Scope: "shop_bbbbbbbbbbbbbbbbbbbbbbbb", Model: a.Model, Policy: shopmodules.InferencePolicy{}.Defaults()}
	c.Policy.Backend = "private"
	calls := 0
	probe := func(_ context.Context, in shopmodules.AIInput) bool {
		calls++
		if in.Search != nil || in.Product != "" {
			t.Fatal("warm-up data")
		}
		return calls > 1
	}
	list := []AISettings{a, b, c, {}}
	warm := warmModels(t.Context(), nil, list, probe)
	if calls != 2 {
		t.Fatal(calls)
	}
	warm = warmModels(t.Context(), warm, list, probe)
	if calls != 3 {
		t.Fatal("retry", calls)
	}
	warm = warmModels(t.Context(), warm, list, probe)
	if calls != 3 || len(warm) != 2 {
		t.Fatal("duplicates")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	warmModels(ctx, nil, list, probe)
	if calls != 3 {
		t.Fatal("shutdown")
	}
}
