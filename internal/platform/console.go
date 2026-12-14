package platform

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"app/internal/sharedcatalog"
)

type consoleAssets struct{ js, css []byte }

func loadConsole() (*consoleAssets, error) {
	js, err := os.ReadFile("storage/platform/panel.js")
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	css, err := os.ReadFile("storage/platform/panel.css")
	if err != nil {
		return nil, err
	}
	return &consoleAssets{js, css}, nil
}

func (ui *consoleAssets) render(w http.ResponseWriter, r *http.Request, result report) {
	props := map[string]any{"name": "RetePromo", "errors": map[string]string{}, "report": result}
	page := map[string]any{"component": "Platform", "url": r.URL.RequestURI(), "props": props, "version": "1", "encryptHistory": true, "clearHistory": false, "flash": map[string]string{}}
	raw, err := json.Marshal(page)
	if err != nil {
		http.Error(w, "Dati non disponibili", 500)
		return
	}
	w.Header().Set("Vary", "X-Inertia")
	if r.Header.Get("X-Inertia") == "true" {
		w.Header().Set("X-Inertia", "true")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(raw)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<!doctype html><html lang="it"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><link rel="icon" href="data:,"><title>RetePromo · Amministrazione SaaS</title><link rel="stylesheet" href="/panel.css"><script type="module" src="/panel.js"></script></head><body><script data-page="app" type="application/json">%s</script><div id="app"></div></body></html>`, raw)
}

func parseCatalog(r *http.Request) (*catalogRequest, error) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(r.URL.RawQuery) > 2048 {
		return nil, errors.New("filtri non validi")
	}
	req := &catalogRequest{View: q.Get("view"), Filters: sharedcatalog.Filters{Supplier: q.Get("supplier"), Category: q.Get("category"), Search: strings.TrimSpace(q.Get("q")), Page: 1}, Digest: q.Get("digest")}
	if (req.View == "" || req.View == "products") && req.Digest == "" {
		req.Filters.Advanced = map[string]string{}
	}
	for k, v := range q {
		if len(v) != 1 || !utf8.ValidString(v[0]) || strings.ContainsRune(v[0], 0) || len(v[0]) > 500 {
			return nil, errors.New("filtro non valido")
		}
		switch k {
		case "page", "brand", "id", "revision":
			n, e := strconv.ParseInt(v[0], 10, 64)
			if e != nil || n < 1 || k == "page" && n > 1000000 {
				return nil, errors.New("numero non valido")
			}
			switch k {
			case "page":
				req.Filters.Page = int(n)
			case "brand":
				req.Filters.Brand = n
			case "id":
				req.ProductID = n
			case "revision":
				req.Revision = n
			}
		case "model", "product", "sort", "direction", "status", "type", "per_page", "price", "price_op", "stock", "stock_op", "modified_date":
			if req.Filters.Advanced == nil {
				return nil, errors.New("vista non valida")
			}
			req.Filters.Advanced[k] = v[0]
		case "supplier", "category", "q", "digest", "view":
		default:
			return nil, errors.New("parametro non valido")
		}
	}
	if (r.URL.Path == "/catalog/image") != (req.Digest != "") {
		return nil, errors.New("immagine non valida")
	}
	if !sharedcatalog.ValidFilters(req.Filters.Advanced) {
		return nil, errors.New("filtri non validi")
	}
	return req, nil
}

func (p panel) catalogHTTP(w http.ResponseWriter, r *http.Request, a action, ui *consoleAssets) {
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	if r.Method == "POST" && r.URL.Path == "/catalog" {
		if r.Header.Get("Origin") != "https://"+p.host || r.Header.Get("X-Platform-Confirm") != "publish" || r.Header.Get("Content-Type") != "application/json" || r.URL.RawQuery != "" {
			http.Error(w, "Conferma richiesta", 403)
			return
		}
		var edit sharedcatalog.Correction
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512<<10))
		dec.DisallowUnknownFields()
		if dec.Decode(&edit) != nil || dec.Decode(new(any)) != io.EOF {
			http.Error(w, "Dati non validi", 400)
			return
		}
		var id [16]byte
		rand.Read(id[:])
		a.ID = fmt.Sprintf("%x", id)
		a.Catalog = &catalogRequest{Edit: &edit}
	} else if r.Method == "GET" {
		query, err := parseCatalog(r)
		if err != nil {
			http.Error(w, "Filtri non validi", 400)
			return
		}
		a.Catalog = query
	} else {
		http.Error(w, "Metodo non ammesso", 405)
		return
	}
	result, err := p.call(r.Context(), a)
	if err != nil {
		http.Error(w, "Catalogo non disponibile", 503)
		return
	}
	if r.Method == "POST" {
		if result.Failed {
			http.Error(w, "Verifica i prezzi, i dati e la revisione corrente. Nessuna modifica applicata.", 409)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result.Message)
		return
	}
	if a.Catalog.Digest != "" {
		switch result.MIME {
		case "image/png", "image/jpeg", "image/webp", "image/gif", "image/avif":
		default:
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", result.MIME)
		_, _ = w.Write(result.Image)
		return
	}
	ui.render(w, r, result)
}
