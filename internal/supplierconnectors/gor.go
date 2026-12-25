package supplierconnectors

import (
	"app/internal/supplierconnectors/gor"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"
)

type GorRequest struct {
	Access Probe
	Image  string
}

var gorUnavailable = errors.New("Risorsa Roly o Stamina non disponibile")

func GorFetch(ctx context.Context, in GorRequest) ([]byte, error) {
	p := in.Access
	source := gor.Lookup(p.Supplier)
	if source.Endpoint == "" {
		return nil, gorUnavailable
	}
	target := in.Image
	if target == "" {
		user, pass := p.Credentials["api_user"], p.Credentials["api_password"]
		if p.Channel != "api" || p.Endpoint != source.Endpoint || user == "" || pass == "" {
			return nil, gorUnavailable
		}
		target = source.Endpoint + "?" + url.Values{"user": {user}, "pass": {pass}, "store": {"01"}}.Encode()
	} else if !gor.ImageURL(target) {
		return nil, gorUnavailable
	}
	return downloadSupplierHTTPS(ctx, target, in.Image != "")
}
func downloadSupplierHTTPS(ctx context.Context, target string, image bool) ([]byte, error) {
	// Query credentials must never be forwarded to a redirect or returned in errors.
	client := http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, e := http.NewRequestWithContext(ctx, "GET", target, nil)
	if e != nil {
		return nil, gorUnavailable
	}
	res, e := client.Do(req)
	if e != nil {
		return nil, gorUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, gorUnavailable
	}
	const limit = 16 << 20
	b, e := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if e != nil || len(b) == 0 || len(b) > limit {
		return nil, gorUnavailable
	}
	if image {
		switch http.DetectContentType(b) {
		case "image/jpeg", "image/png", "image/webp":
		default:
			return nil, gorUnavailable
		}
	}
	return b, nil
}
