package supplierconnectors

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestConnectionBoundaries(t *testing.T) {
	for _, c := range []Config{{API: "https://user:pass@example.org"}, {Portal: "http://example.org"}, {API: "https://127.0.0.1"}, {Sources: map[string][]string{"prices": {"portal"}}}, {Protocol: "ftp", Host: "bad", Port: 21}, {API: "https://example.org?token=a"}} {
		if c.Valid("acme") {
			t.Fatal(c)
		}
	}
	p := Probe{Supplier: "acme", Channel: "api", Endpoint: "https://other.example.org"}
	if Check(context.Background(), p, []byte(`{"acme":{"api":"https://example.org"}}`)) != Unavailable {
		t.Fatal("destination")
	}
	p.Channel, p.Endpoint = "portal", InnovaPortal
	if Check(context.Background(), p, nil) != Unavailable {
		t.Fatal("isolation")
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestPortalSession(t *testing.T) {
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	calls := 0
	http.DefaultTransport = transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != InnovaPortal {
			t.Fatal("redirect")
		}
		h := http.Header{}
		body := `<meta content="csrf" name="csrf-token">`
		if r.Method == "GET" {
			if r.Header.Get("Cookie") != "" {
				t.Fatal("shared cookie")
			}
			h.Set("Set-Cookie", "sid=isolated; Secure")
		} else {
			if r.FormValue("authenticity_token") != "csrf" || r.FormValue("user[password]") != "test" || r.Header.Get("Cookie") != "sid=isolated" {
				t.Fatal("session")
			}
			body = `<a href="/users/sign_out">logout</a>`
			if calls == 4 {
				h.Set("Location", "https://other.example.org")
				return &http.Response{StatusCode: 302, Header: h, Body: http.NoBody, Request: r}, nil
			}
		}
		return &http.Response{StatusCode: 200, Header: h, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})
	p := Probe{Supplier: "innova", Channel: "portal", Endpoint: InnovaPortal, Credentials: map[string]string{"portal_user": "me", "portal_password": "test"}}
	if Check(context.Background(), p, nil) != "ok" || Check(context.Background(), p, nil) != "failed" || calls != 4 {
		t.Fatal("login", calls)
	}
}
