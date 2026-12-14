package tenancy_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"go.laravel.com/web"

	"app/support/tenancy"
)

func TestBoundStore(t *testing.T) {
	a := tenancy.TenantContext{ID: "a", Origin: "https://a.example.test"}
	b := tenancy.TenantContext{ID: "b", Origin: "https://b.example.test"}
	for _, store := range []tenancy.TenantContext{a, b} {
		t.Run(store.ID, func(t *testing.T) {
			t.Parallel()
			req := web.NewRequest(httptest.NewRequest(http.MethodGet, store.Origin+"/", nil))
			for range 50 {
				result := store.Handle(req, func(r *web.Request) *web.Response {
					got, ok := tenancy.Current(r)
					if !ok || got != store {
						t.Fatalf("got %+v", got)
					}
					return store.Handle(r, func(*web.Request) *web.Response { return web.NoContent() })
				})
				if result.Status != http.StatusNoContent {
					t.Fatal(result.Status)
				}
				if _, ok := tenancy.Current(req); ok {
					t.Fatal("tenant leaked to parent")
				}
			}
		})
	}
}

func TestRefuseMismatchedStore(t *testing.T) {
	a := tenancy.TenantContext{ID: "a", Origin: "https://a.example.test"}
	req := web.NewRequest(httptest.NewRequest(http.MethodGet, "https://a.example.test/admin", nil))
	req.Header.Set("X-Forwarded-Host", "b.example.test")
	unreachable := func(*web.Request) *web.Response { t.Fatal("reached downstream handler"); return nil }
	for _, bad := range []tenancy.TenantContext{{}, {ID: "b"}, {ID: "b", Origin: "https://b.example.test"}} {
		if res := bad.Handle(req, unreachable); res.Status != http.StatusNotFound {
			t.Fatal(res.Status)
		}
	}
	res := a.Handle(req, func(r *web.Request) *web.Response {
		return tenancy.TenantContext{ID: "b", Origin: a.Origin}.Handle(r, unreachable)
	})
	if res.Status != http.StatusMisdirectedRequest {
		t.Fatal(res.Status)
	}
}
