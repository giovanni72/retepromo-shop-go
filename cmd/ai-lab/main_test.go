package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDecision(t *testing.T) {
	good := copyText{"Penna blu", "Penna", "Penna a scatto", []string{}}
	if check(good, "proposal") != "" || check(good, "blocked") == "" {
		t.Fatal("proposta classificata male")
	}
	good.Title = "<b>titolo</b>"
	if check(good, "proposal") != "markup" {
		t.Fatal("markup accettato")
	}
	blocked := copyText{Warnings: []string{"Dati mancanti"}}
	if check(blocked, "blocked") != "" || check(blocked, "proposal") == "" {
		t.Fatal("blocco classificato male")
	}
}

func TestLocalLab(t *testing.T) {
	calls := 0
	h := labHandler("local", []sample{{ID: "penna"}}, func(*http.Request, sample) []result { calls++; return []result{} })
	for _, c := range []struct {
		origin, token, id string
		status            int
	}{
		{"https://example.com", "local", "penna", 403},
		{"http://admin.retepromo.localhost:8000", "local", "penna", 200},
		{"http://demo.localhost:8000", "local", "penna", 403},
		{"http://localhost:8000", "wrong", "penna", 403},
		{"http://localhost:8000", "local", "unknown", 404},
		{"http://127.0.0.1:8000", "local", "penna", 200},
	} {
		r := httptest.NewRequest("POST", "http://127.0.0.1:8211/compare/"+c.id, nil)
		r.Header.Set("Authorization", "Bearer "+c.token)
		r.Header.Set("Origin", c.origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.status {
			t.Errorf("%v: %d", c, w.Code)
		}
	}
	if calls != 2 {
		t.Fatal("invocazioni inattese", calls)
	}
}

func TestRejectOtherDestinations(t *testing.T) {
	for _, url := range []string{"https://example.com/v1/chat/completions", "http://127.0.0.1:8200/admin"} {
		req := httptest.NewRequest("POST", url, nil)
		if _, err := (localOnly{}).RoundTrip(req); err == nil {
			t.Fatal("destinazione accettata", url)
		}
	}
}
