package shopmodules

import (
	sc "app/internal/supplierconnectors"
	"app/internal/supplierconnectors/camac"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"
)

type SupplierClient struct {
	descriptor Descriptor
	token      string
	client     *http.Client
}

func NewSupplierClient(root string, entry Entry) (*SupplierClient, error) {
	token, err := Token(root, Suppliers)
	if err != nil {
		return nil, err
	}
	return &SupplierClient{Descriptor{ID: Suppliers, Version: entry.Version, Capability: CatalogSource, Protocol: Protocol}, token, unixClient(Socket(root, Suppliers), 250*time.Second)}, nil
}
func (c *SupplierClient) Version() string { return c.descriptor.Version }
func (c *SupplierClient) Ready(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	raw, err := c.call(ctx, "GET", "/health", nil)
	var d Descriptor
	if err != nil || json.Unmarshal(raw, &d) != nil || d != c.descriptor {
		return errors.New("modulo Fornitori non disponibile")
	}
	return nil
}
func (c *SupplierClient) Fetch(ctx context.Context, in camac.Request) ([]byte, error) {
	data, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	return c.call(ctx, "POST", "/camac", data)
}
func (c *SupplierClient) SupplierFile(ctx context.Context, r sc.FileRequest) ([]byte, error) {
	b, e := json.Marshal(r)
	if e != nil {
		return nil, e
	}
	return c.call(ctx, "POST", "/supplier-file", b)
}
func (c *SupplierClient) Gor(ctx context.Context, r sc.GorRequest) ([]byte, error) {
	b, e := json.Marshal(r)
	if e != nil {
		return nil, e
	}
	return c.call(ctx, "POST", "/gor", b)
}
func (c *SupplierClient) Innova(ctx context.Context, r sc.InnovaRequest) ([]byte, error) {
	b, e := json.Marshal(r)
	if e != nil {
		return nil, e
	}
	return c.call(ctx, "POST", "/innova", b)
}
func (c *SupplierClient) Check(ctx context.Context, p sc.Probe) string {
	data, e := json.Marshal(p)
	if e != nil {
		return sc.Unavailable
	}
	b, e := c.call(ctx, "POST", "/check", data)
	if e != nil {
		return sc.Unavailable
	}
	return string(b)
}
func (c *SupplierClient) call(ctx context.Context, method, path string, data []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, "http://module"+path, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set(scopeHeader, c.descriptor.Version)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.client.Do(req)
	if err != nil {
		return nil, errors.New("modulo Fornitori non raggiungibile")
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, camac.MaxBytes+1))
	if err != nil || len(b) > camac.MaxBytes {
		return nil, errors.New("risposta del modulo incompleta")
	}
	if res.StatusCode == 422 && len(b) < 256 {
		return nil, errors.New(string(b))
	}
	if res.StatusCode != 200 {
		return nil, errors.New("richiesta al modulo Fornitori rifiutata")
	}
	return b, nil
}
func ServeSuppliers(ctx context.Context, socket, token string, d Descriptor) error {
	if d.ID != Suppliers || d.Protocol != Protocol || d.Capability != CatalogSource {
		return errors.New("contratto Fornitori non valido")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { _ = json.NewEncoder(w).Encode(d) })
	mux.HandleFunc("POST /check", func(w http.ResponseWriter, r *http.Request) {
		var p sc.Probe
		if decodeJSON(r.Body, 256<<10, &p) != nil {
			w.WriteHeader(400)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
		defer cancel()
		policy, _ := ReadPrivate(socket+".endpoints.json", 64<<10)
		_, _ = io.WriteString(w, sc.Check(ctx, p, policy))
	})
	mux.HandleFunc("POST /supplier-file", func(w http.ResponseWriter, r *http.Request) {
		var in sc.FileRequest
		if decodeJSON(r.Body, 32768, &in) != nil {
			w.WriteHeader(400)
			return
		}
		var b []byte
		var e error
		if in.Supplier == "siggi" {
			policy, _ := ReadPrivate(socket+".endpoints.json", 64<<10)
			b, e = sc.SiggiFile(r.Context(), in.Access, policy)
		} else {
			b, e = sc.SupplierFile(r.Context(), in)
		}
		if e != nil {
			http.Error(w, "File fornitore non disponibile", 422)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(b)
	})
	mux.HandleFunc("POST /gor", func(w http.ResponseWriter, r *http.Request) {
		var in sc.GorRequest
		if decodeJSON(r.Body, 32768, &in) != nil {
			w.WriteHeader(400)
			return
		}
		b, e := sc.GorFetch(r.Context(), in)
		if e != nil {
			http.Error(w, "Risorsa Roly o Stamina non disponibile", 422)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(b)
	})
	var innova sc.Innova
	mux.HandleFunc("POST /innova", func(w http.ResponseWriter, r *http.Request) {
		var in sc.InnovaRequest
		if decodeJSON(r.Body, 32768, &in) != nil {
			w.WriteHeader(400)
			return
		}
		b, e := innova.Fetch(r.Context(), in)
		if e != nil {
			http.Error(w, "Risorsa Innova non disponibile", 422)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(b)
	})
	mux.HandleFunc("POST /camac", func(w http.ResponseWriter, r *http.Request) {
		var in camac.Request
		if decodeJSON(r.Body, 16384, &in) != nil {
			w.WriteHeader(400)
			return
		}
		b, err := camac.Fetch(r.Context(), in)
		if err != nil {
			http.Error(w, err.Error(), 422)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(b)
	})
	return serve(ctx, socket, token, authorizeModule(token, d.Version, mux), 250*time.Second, 245*time.Second)
}
