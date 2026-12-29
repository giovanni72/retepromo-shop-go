package shops

import (
	"app/internal/shopmodules"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSearchPreservesMissingProduct(t *testing.T) {
	query := "zaini neri sotto i 15 euro"
	cases := []struct {
		filters shopmodules.SearchFilters
		want    string
	}{
		{shopmodules.SearchFilters{Partial: true, Color: "black"}, query},
		{shopmodules.SearchFilters{Partial: true, Brand: "Russell", Color: "black"}, query},
		{shopmodules.SearchFilters{Partial: true, Term: "trousers", Color: "black"}, "trousers"},
		{shopmodules.SearchFilters{Color: "blue"}, ""},
		{shopmodules.SearchFilters{Category: "Borse", Partial: true}, ""},
	}
	for _, tc := range cases {
		if got := searchTerm(query, tc.filters); got != tc.want {
			t.Errorf("%+v: %q", tc.filters, got)
		}
	}
}

func TestSearchRestrictsModelOutputToStoreVocabulary(t *testing.T) {
	in := shopmodules.SearchInput{Terms: []string{"trousers"}, Brands: []string{"Russell"}, Categories: []string{"Pantaloni"}}
	for _, f := range []shopmodules.SearchFilters{{}, {Term: "backpack"}, {Brand: "Inventato"}, {Category: "Altro"}, {Color: "opaque"}} {
		if in.Accepts(f) {
			t.Fatal(f)
		}
	}
	if !in.Accepts(shopmodules.SearchFilters{Brand: "Russell", Term: "trousers", Color: "black", Available: true}) {
		t.Fatal("filtri validi rifiutati")
	}
}

func TestAssistantAmounts(t *testing.T) {
	for _, c := range []struct {
		q                          string
		first, second, want, other int
	}{
		{"Ne vorrei 50 oppure 100", 100, 0, 50, 100},
		{"50 M e 50 L", 100, 50, 0, 50},
		{"12 pezzi", 120, 500, 0, 0},
		{"200", 200, 200, 200, 0},
		{"CAM-120XL", 120, 0, 0, 0},
	} {
		f := shopmodules.SearchFilters{Quantity: c.first, Compare: c.second}
		normalizeAmounts(c.q, &f)
		if f.Quantity != c.want || f.Compare != c.other {
			t.Errorf("%s: %+v", c.q, f)
		}
	}
}

func TestGroupedAssistantAmounts(t *testing.T) {
	for _, c := range []struct{ q, locale, want string }{
		{"1.000 magliette", "it", "1000 magliette"}, {"1.000 o 2.000 pezzi", "it", "1000 o 2000 pezzi"},
		{"1,000 or 2,000", "en", "1000 or 2000"}, {"1 200 M", "fr", "1200 M"}, {"SKU-1.000", "it", "SKU-1.000"}, {"1.000.000", "it", "1.000.000"},
	} {
		if got := shopmodules.GroupedAmounts(c.q, c.locale); got != c.want {
			t.Error(got)
		}
	}
	f := shopmodules.SearchFilters{Quantity: 25, Compare: 1}
	normalizeAmounts("1.25 cm", &f)
	if f.Quantity != 0 || f.Compare != 0 {
		t.Fatal(f)
	}
}

func TestAIStatusQuotaByShopAndNetwork(t *testing.T) {
	r := httptest.NewRequest("GET", "/ai-search", nil)
	r.RemoteAddr = "127.0.0.1:1234"
	now := time.Now()
	a, b := newTraffic(0), newTraffic(0)
	for i := range 60 {
		r.Header.Set("X-Forwarded-For", "2001:db8::1")
		if !a.allowAIStatus(r, true, now) {
			t.Fatal(i)
		}
	}
	r.Header.Set("X-Forwarded-For", "2001:db8::2")
	if a.allowAIStatus(r, true, now) || !b.allowAIStatus(r, true, now) {
		t.Fatal("tenant quota")
	}
	r.Header.Set("X-Forwarded-For", "192.0.2.3")
	if !a.allowAIStatus(r, true, now) {
		t.Fatal("other ip")
	}
	r.RemoteAddr = "192.0.2.8:1234"
	for range 60 {
		a.allowAIStatus(r, false, now)
	}
	r.Header.Set("X-Forwarded-For", "192.0.2.10")
	if a.allowAIStatus(r, false, now) || !a.allowAIStatus(r, false, now.Add(time.Minute)) {
		t.Fatal("spoof or reset")
	}
}

func TestSearchCacheEvictsOnlyOldestAtCapacity(t *testing.T) {
	var cache searchCache
	start := time.Now()
	for i := range 513 {
		key := [32]byte{byte(i), byte(i >> 8)}
		cache.store(key, shopmodules.SearchFilters{Term: "penne"}, start.Add(time.Duration(i)*time.Millisecond))
	}
	if _, ok := cache.items[[32]byte{}]; ok || len(cache.items) != 512 {
		t.Fatal("expected only the oldest interpretation to be evicted")
	}
	cache.store([32]byte{1}, shopmodules.SearchFilters{Term: "t-shirt"}, start.Add(time.Minute))
	if entry := cache.items[[32]byte{1}]; len(cache.items) != 512 || entry.filters.Term != "t-shirt" || !entry.expires.Equal(start.Add(6*time.Minute)) {
		t.Fatal("refresh must renew the five-minute lifetime without evicting another entry")
	}
}
