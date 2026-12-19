package shops

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
	"time"
)

// Isolates host routing and admission from database and page rendering costs.
func BenchmarkDomainRouting(b *testing.B) {
	for _, count := range []int{1, 10, 100, 1000} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			n := Network{central: &url.URL{Scheme: "https", Host: "central.test"}, stores: map[string]Store{}, sites: map[string]*Instance{}}
			hosts := make([]string, count)
			for i := range hosts {
				host := fmt.Sprintf("shop%d.test", i)
				hosts[i] = host
				n.stores[host] = Store{Domain: host}
				n.sites[host] = &Instance{traffic: newTraffic(16), Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.Host != host {
						w.WriteHeader(421)
						return
					}
					w.WriteHeader(204)
				})}
			}
			h := n.Handler(http.NotFoundHandler())
			samples := make([]time.Duration, min(b.N, 65536))
			r := httptest.NewRequest(http.MethodGet, "https://central.test/products", nil)
			b.ResetTimer()
			for i := range b.N {
				r.Host = hosts[i%count]
				out := httptest.NewRecorder()
				start := time.Now()
				h.ServeHTTP(out, r)
				samples[i%len(samples)] = time.Since(start)
				if out.Code != 204 {
					b.Fatal(out.Code)
				}
			}
			b.StopTimer()
			slices.Sort(samples)
			b.ReportMetric(float64(samples[(len(samples)*99-1)/100]), "p99-ns")
		})
	}
}

func BenchmarkNetworkPanel(b *testing.B) {
	for _, count := range []int{10, 100, 1000} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			n := Network{stores: map[string]Store{}, sites: map[string]*Instance{}}
			for i := range count {
				domain := fmt.Sprintf("shop%d.test", i)
				n.stores[domain] = Store{Domain: domain, Contract: Contract{Version: 1, Starts: "2026-01-01", Ends: "2030-01-01"}}
				n.sites[domain] = &Instance{Completed: func() bool { return true }, health: healthSample{at: "2026-01-01T00:00:00Z", smtp: true}}
			}
			samples := make([]time.Duration, min(b.N, 65536))
			b.ResetTimer()
			for i := range b.N {
				start := time.Now()
				stores := n.Panel()
				samples[i%len(samples)] = time.Since(start)
				if len(stores) != count || !stores[0].SMTPReady {
					b.Fatal("campione incompleto")
				}
			}
			b.StopTimer()
			slices.Sort(samples)
			b.ReportMetric(float64(samples[(len(samples)*99-1)/100]), "p99-ns")
		})
	}
}
