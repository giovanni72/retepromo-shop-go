package shopmodules

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"app/internal/koalaprotocol"
)

const (
	koalaRequestLimit = 12 << 10
	koalaRowsLimit    = 256 << 20
	koalaErrorHeader  = "X-RetePromo-Koala-Error"
)

type KoalaClient struct {
	token      string
	descriptor Descriptor
	client     *http.Client
}

type koalaCatalogRequest struct {
	Language   int64                  `json:"language,omitempty"`
	Database   koalaprotocol.Database `json:"database"`
	BrandID    int64                  `json:"brand_id,omitempty"`
	Cursor     int64                  `json:"cursor,omitempty"`
	WithImages bool                   `json:"with_images,omitempty"`
}

type koalaImageRequest struct {
	Server koalaprotocol.FileServer `json:"server"`
	Path   string                   `json:"path"`
}

var koalaErrors = map[string]error{
	"missing_config": koalaprotocol.ErrNotConfigured,
	"languages":      koalaprotocol.ErrLanguages,
	"brand_limit":    koalaprotocol.ErrBrandLimit,
	"category_limit": koalaprotocol.ErrCategoryLimit,
	"color_limit":    koalaprotocol.ErrColorLimit,
	"file_missing":   koalaprotocol.ErrFTPFileMissing,
	"image_invalid":  koalaprotocol.ErrFTPImageInvalid,
}

func NewKoalaClient(root string, entry Entry) (*KoalaClient, error) {
	token, err := Token(root, Koala)
	if err != nil {
		return nil, err
	}
	return &KoalaClient{
		token:      token,
		descriptor: Descriptor{ID: Koala, Version: entry.Version, Protocol: Protocol, Capability: CatalogSource},
		client:     unixClient(Socket(root, Koala), 70*time.Second),
	}, nil
}

func (c *KoalaClient) Version() string { return c.descriptor.Version }

func (c *KoalaClient) Ready(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	body, err := c.call(ctx, http.MethodGet, "/health", nil, koalaprotocol.ErrUnavailable)
	if err != nil {
		return err
	}
	defer body.Close()
	var descriptor Descriptor
	if decodeJSON(body, 1024, &descriptor) != nil || descriptor != c.descriptor {
		return koalaprotocol.ErrUnavailable
	}
	return nil
}

func (c *KoalaClient) BrandRows(ctx context.Context, database koalaprotocol.Database, withLogos bool) ([]koalaprotocol.Brand, error) {
	return koalaRows[koalaprotocol.Brand](ctx, c, "/brands", koalaCatalogRequest{Database: database, WithImages: withLogos}, 1000)
}

var errKoalaRouteMissing = errors.New("il modulo Koala installato non offre questa lettura")

const koalaNextCursor = "X-Koala-Next-Cursor"
const koalaHasMore = "X-Koala-Has-More"

func (c *KoalaClient) Page(ctx context.Context, database koalaprotocol.Database, brand, cursor int64, withImages bool) (koalaprotocol.ProductPage, error) {
	input := koalaCatalogRequest{Database: database, BrandID: brand, Cursor: cursor, WithImages: withImages}
	response, err := c.callResponse(ctx, http.MethodPost, "/products", input, koalaprotocol.ErrUnavailable)
	if err != nil {
		return koalaprotocol.ProductPage{}, err
	}
	defer response.Body.Close()
	rows, err := decodeKoalaRows[koalaprotocol.Product](response.Body, koalaprotocol.PageSize)
	if err != nil {
		return koalaprotocol.ProductPage{}, err
	}
	return koalaProductPage(rows, cursor, response.Header)
}

func koalaProductPage(rows []koalaprotocol.Product, cursor int64, header http.Header) (koalaprotocol.ProductPage, error) {
	last := cursor
	for _, row := range rows {
		if row.ID <= last {
			return koalaprotocol.ProductPage{}, koalaprotocol.ErrUnavailable
		}
		last = row.ID
	}
	page := koalaprotocol.ProductPage{Rows: rows, NextCursor: last, HasMore: len(rows) == koalaprotocol.PageSize}
	next, more := header.Get(koalaNextCursor), header.Get(koalaHasMore)
	if next == "" && more == "" {
		return page, nil
	}
	nextID, idErr := strconv.ParseInt(next, 10, 64)
	hasMore, moreErr := strconv.ParseBool(more)
	if idErr != nil || moreErr != nil || nextID != last || (hasMore && len(rows) == 0) {
		return koalaprotocol.ProductPage{}, koalaprotocol.ErrUnavailable
	}
	page.HasMore = hasMore
	return page, nil
}

func (c *KoalaClient) Categories(ctx context.Context, database koalaprotocol.Database) ([]koalaprotocol.Category, error) {
	return koalaRows[koalaprotocol.Category](ctx, c, "/categories", koalaCatalogRequest{Database: database}, 1000)
}

// BrandColors reads no colours from a module older than the colour endpoint, so brands still import.
func (c *KoalaClient) BrandColors(ctx context.Context, database koalaprotocol.Database) ([]koalaprotocol.BrandColor, error) {
	colors, err := koalaRows[koalaprotocol.BrandColor](ctx, c, "/brand-colors", koalaCatalogRequest{Database: database}, koalaprotocol.ColorLimit)
	if errors.Is(err, errKoalaRouteMissing) {
		return []koalaprotocol.BrandColor{}, nil
	}
	return colors, err
}

func (c *KoalaClient) Download(ctx context.Context, server koalaprotocol.FileServer, path string) ([]byte, error) {
	body, err := c.call(ctx, http.MethodPost, "/image", koalaImageRequest{Server: server, Path: path}, koalaprotocol.ErrFTPRead)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	content, err := io.ReadAll(io.LimitReader(body, koalaprotocol.MaxImageBytes+1))
	if err != nil {
		return nil, koalaprotocol.ErrFTPRead
	}
	if len(content) == 0 || len(content) > koalaprotocol.MaxImageBytes {
		return nil, koalaprotocol.ErrFTPImageInvalid
	}
	return content, nil
}

func (c *KoalaClient) call(ctx context.Context, method, path string, input any, fallback error) (io.ReadCloser, error) {
	response, err := c.callResponse(ctx, method, path, input, fallback)
	if err != nil {
		return nil, err
	}
	return response.Body, nil
}

func (c *KoalaClient) callResponse(ctx context.Context, method, path string, input any, fallback error) (*http.Response, error) {
	var body io.Reader
	if input != nil {
		data, err := json.Marshal(input)
		if err != nil {
			return nil, fallback
		}
		body = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, method, "http://module"+path, body)
	if err != nil {
		return nil, fallback
	}
	request.Header.Set("Authorization", "Bearer "+c.token)
	request.Header.Set(scopeHeader, c.descriptor.Version)
	request.Header.Set("Content-Type", "application/json")
	response, err := c.client.Do(request)
	if err != nil {
		return nil, fallback
	}
	if response.StatusCode == http.StatusOK {
		return response, nil
	}
	response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("%w: %w", fallback, errKoalaRouteMissing)
	}
	if response.StatusCode == http.StatusUnprocessableEntity {
		if err := koalaErrors[response.Header.Get(koalaErrorHeader)]; err != nil {
			return nil, err
		}
	}
	return nil, fallback
}

func koalaRows[T any](ctx context.Context, c *KoalaClient, path string, input koalaCatalogRequest, limit int) ([]T, error) {
	body, err := c.call(ctx, http.MethodPost, path, input, koalaprotocol.ErrUnavailable)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	return decodeKoalaRows[T](body, limit)
}

func decodeKoalaRows[T any](body io.Reader, limit int) ([]T, error) {
	reader := &io.LimitedReader{R: body, N: koalaRowsLimit + 1}
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	if token, err := decoder.Token(); err != nil || token != json.Delim('[') {
		return nil, koalaprotocol.ErrUnavailable
	}
	rows := []T{}
	for decoder.More() {
		var row T
		if len(rows) == limit || decoder.Decode(&row) != nil {
			return nil, koalaprotocol.ErrUnavailable
		}
		rows = append(rows, row)
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim(']') ||
		decoder.Decode(new(any)) != io.EOF || reader.N == 0 {
		return nil, koalaprotocol.ErrUnavailable
	}
	return rows, nil
}

func ServeKoala(ctx context.Context, socket, token string, descriptor Descriptor, connector koalaprotocol.Connector) error {
	if descriptor.ID != Koala || descriptor.Protocol != Protocol || descriptor.Capability != CatalogSource {
		return errors.New("contratto del modulo Koala non valido")
	}
	return serve(ctx, socket, token, koalaHandler(token, descriptor, connector), 67*time.Second, 65*time.Second)
}

func koalaHandler(token string, descriptor Descriptor, connector koalaprotocol.Connector) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(descriptor)
	})
	if texts, ok := connector.(koalaprotocol.TextConnector); ok {
		mux.HandleFunc("POST /languages", serveKoalaRows(func(ctx context.Context, q koalaCatalogRequest) ([]koalaprotocol.Language, error) {
			return texts.Languages(ctx, q.Database)
		}))
		mux.HandleFunc("POST /texts", serveKoalaRows(func(ctx context.Context, q koalaCatalogRequest) ([]koalaprotocol.ProductText, error) {
			if q.Language <= 0 || q.Cursor < 0 {
				return nil, koalaprotocol.ErrLanguages
			}
			return texts.Texts(ctx, q.Database, q.Language, q.Cursor)
		}))
	}
	mux.HandleFunc("POST /brands", serveKoalaRows(func(ctx context.Context, request koalaCatalogRequest) ([]koalaprotocol.Brand, error) {
		return connector.BrandRows(ctx, request.Database, request.WithImages)
	}))
	mux.HandleFunc("POST /products", func(w http.ResponseWriter, r *http.Request) {
		var input koalaCatalogRequest
		if decodeJSON(r.Body, koalaRequestLimit, &input) != nil || input.BrandID <= 0 || input.Cursor < 0 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		page, err := connector.Page(r.Context(), input.Database, input.BrandID, input.Cursor, input.WithImages)
		if err != nil {
			writeKoalaError(w, err)
			return
		}
		w.Header().Set(koalaNextCursor, strconv.FormatInt(page.NextCursor, 10))
		w.Header().Set(koalaHasMore, strconv.FormatBool(page.HasMore))
		writeKoalaRows(w, page.Rows)
	})
	mux.HandleFunc("POST /categories", serveKoalaRows(func(ctx context.Context, request koalaCatalogRequest) ([]koalaprotocol.Category, error) {
		return connector.Categories(ctx, request.Database)
	}))
	mux.HandleFunc("POST /brand-colors", serveKoalaRows(func(ctx context.Context, request koalaCatalogRequest) ([]koalaprotocol.BrandColor, error) {
		return connector.BrandColors(ctx, request.Database)
	}))
	mux.HandleFunc("POST /image", func(w http.ResponseWriter, r *http.Request) {
		var input koalaImageRequest
		if decodeJSON(r.Body, koalaRequestLimit, &input) != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 63*time.Second)
		defer cancel()
		content, err := connector.Download(ctx, input.Server, input.Path)
		if err != nil {
			writeKoalaError(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(content)
	})
	return authorizeModule(token, descriptor.Version, mux)
}

func serveKoalaRows[T any](read func(context.Context, koalaCatalogRequest) ([]T, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input koalaCatalogRequest
		if decodeJSON(r.Body, koalaRequestLimit, &input) != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		rows, err := read(r.Context(), input)
		if err != nil {
			writeKoalaError(w, err)
			return
		}
		writeKoalaRows(w, rows)
	}
}

func writeKoalaRows[T any](w http.ResponseWriter, rows []T) {
	w.Header().Set("Content-Type", "application/json")
	if _, err := io.WriteString(w, "["); err != nil {
		return
	}
	encoder := json.NewEncoder(w)
	for index, row := range rows {
		if index != 0 {
			if _, err := io.WriteString(w, ","); err != nil {
				return
			}
		}
		if err := encoder.Encode(row); err != nil {
			return
		}
	}
	_, _ = io.WriteString(w, "]")
}

func writeKoalaError(w http.ResponseWriter, err error) {
	for code, known := range koalaErrors {
		if errors.Is(err, known) {
			w.Header().Set(koalaErrorHeader, code)
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
	}
	w.WriteHeader(http.StatusBadGateway)
}

func (c *KoalaClient) Languages(ctx context.Context, d koalaprotocol.Database) ([]koalaprotocol.Language, error) {
	return koalaRows[koalaprotocol.Language](ctx, c, "/languages", koalaCatalogRequest{Database: d}, 100)
}
func (c *KoalaClient) Texts(ctx context.Context, d koalaprotocol.Database, language, cursor int64) ([]koalaprotocol.ProductText, error) {
	return koalaRows[koalaprotocol.ProductText](ctx, c, "/texts", koalaCatalogRequest{Database: d, Language: language, Cursor: cursor}, koalaprotocol.PageSize)
}
