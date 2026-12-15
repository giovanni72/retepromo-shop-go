package shopmodules

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

const CentralCatalog = "central-catalog"
const CatalogImport = "catalog-import"

var ErrCentral = errors.New("modulo catalogo centrale non disponibile")

type CentralClient struct {
	descriptor Descriptor
	token      string
	client     *http.Client
}

type Pricing struct {
	Cents  []int64 `json:"cents"`
	Markup int     `json:"markup"`
}

func NewCentralClient(root string, entry Entry) (*CentralClient, error) {
	token, err := Token(root, CentralCatalog)
	if err != nil {
		return nil, err
	}
	return &CentralClient{Descriptor{ID: CentralCatalog, Protocol: Protocol, Capability: CatalogImport, Version: entry.Version}, token, unixClient(Socket(root, CentralCatalog), 2*time.Second)}, nil
}

func (c *CentralClient) Version() string { return c.descriptor.Version }

func (c *CentralClient) call(ctx context.Context, method, path string, input, output any) error {
	data, err := json.Marshal(input)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://module"+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set(scopeHeader, c.Version())
	req.Header.Set("Content-Type", "application/json")
	res, err := c.client.Do(req)
	if err != nil {
		return ErrCentral
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || decodeJSON(res.Body, 64<<10, output) != nil {
		return ErrCentral
	}
	return nil
}

func (c *CentralClient) Ready(ctx context.Context) error {
	var got Descriptor
	if c.call(ctx, "GET", "/health", nil, &got) != nil || got != c.descriptor {
		return ErrCentral
	}
	return nil
}

func (c *CentralClient) Prices(ctx context.Context, input Pricing) ([]int64, error) {
	var amounts []int64
	if c.call(ctx, "POST", "/prices", input, &amounts) != nil || len(amounts) != len(input.Cents) {
		return nil, ErrCentral
	}
	for _, amount := range amounts {
		if amount < 0 || amount > 999999999999 {
			return nil, ErrCentral
		}
	}
	return amounts, nil
}

func ServeCentral(ctx context.Context, socket, token string, d Descriptor, calculate func(Pricing) ([]int64, error)) error {
	if d.ID != CentralCatalog || d.Capability != CatalogImport || d.Protocol != Protocol {
		return ErrCentral
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(d)
	})
	mux.HandleFunc("POST /prices", func(w http.ResponseWriter, r *http.Request) {
		var input Pricing
		if decodeJSON(r.Body, 64<<10, &input) != nil {
			w.WriteHeader(400)
			return
		}
		prices, err := calculate(input)
		if err != nil {
			w.WriteHeader(422)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(prices)
	})
	return serve(ctx, socket, token, authorizeModule(token, d.Version, mux), 4*time.Second, 4*time.Second)
}
