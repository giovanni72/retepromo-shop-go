package main

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sync"
	"time"

	"go.laravel.com"
)

func serve(app *laravel.App, key string, cases []sample) error {
	token := rand.Text()
	fmt.Fprintln(os.Stderr, "Codice temporaneo del laboratorio:", token)
	handler := labHandler(token, cases, func(r *http.Request, c sample) []result {
		ctx := app.Context(r.Context())
		var pair []result
		for _, model := range models {
			if ctx.Err() != nil {
				break
			}
			pair = append(pair, measure(ctx, model, key, c, 1))
		}
		return pair
	})
	server := http.Server{Addr: "127.0.0.1:8211", Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 5 * time.Minute}
	return server.ListenAndServe()
}

func labHandler(token string, cases []sample, compare func(*http.Request, sample) []result) http.Handler {
	var busy sync.Mutex
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if r.Host != "127.0.0.1:8211" || (origin != "http://127.0.0.1:8000" && origin != "http://localhost:8000" && origin != "http://admin.retepromo.localhost:8000") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodOptions {
			w.Header().Set("Access-Control-Allow-Headers", "Authorization")
			w.Header().Set("Access-Control-Allow-Methods", "POST")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		for _, c := range cases {
			if r.URL.Path != "/compare/"+c.ID {
				continue
			}
			if !busy.TryLock() {
				w.WriteHeader(http.StatusConflict)
				return
			}
			defer busy.Unlock()
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(compare(r, c))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
}
