package releasefeed

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"
)

var ErrUnavailable = errors.New("feed degli aggiornamenti non raggiungibile")

func FeedURL(value string) (*url.URL, error) {
	address, err := url.Parse(value)
	if err != nil || address.Scheme != "https" || address.Hostname() == "" || address.User != nil ||
		address.Opaque != "" || address.Path == "" || address.RawQuery != "" || address.Fragment != "" || address.ForceQuery {
		return nil, errors.New("serve un URL HTTPS del feed senza credenziali o parametri")
	}
	return address, nil
}

func Fetch(ctx context.Context, address *url.URL, transport http.RoundTripper) ([]byte, error) {
	client := &http.Client{Transport: transport, Timeout: 8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address.String(), nil)
	if err != nil {
		return nil, ErrUnavailable
	}
	request.Header.Set("Accept", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return nil, ErrUnavailable
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, ErrUnavailable
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, MaxDocument+1))
	if err != nil {
		return nil, ErrUnavailable
	}
	if len(raw) > MaxDocument {
		return nil, ErrFormat
	}
	return raw, nil
}
