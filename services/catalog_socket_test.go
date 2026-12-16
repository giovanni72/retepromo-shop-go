package services

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"app/internal/shopmodules"
)

type thumbnailTransport struct {
	release chan struct{}
	started chan struct{}
}

func (t thumbnailTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	t.started <- struct{}{}
	<-t.release
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`"cG5n"`))}, nil
}

func (t thumbnailTransport) handler() http.Handler {
	svc := Services{
		Managed:       true,
		ModuleCentral: &shopmodules.CentralClient{},
		Central:       &CentralCatalog{remote: &http.Client{Transport: t}},
	}
	return svc.CatalogHandler(func(ctx context.Context) context.Context { return ctx })
}

func requestThumbnail(handler http.Handler) int {
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest("POST", "/", strings.NewReader(`{"Action":"thumbnail","ID":1}`)))
	return w.Code
}

func TestCatalogThumbnailBurst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		transport := thumbnailTransport{make(chan struct{}), make(chan struct{}, 25)}
		handler := transport.handler()
		results := make(chan int, 25)
		for range 25 {
			go func() { results <- requestThumbnail(handler) }()
		}
		synctest.Wait()
		if len(transport.started) != 2 || len(results) != 0 {
			t.Errorf("started %d, returned early %d", len(transport.started), len(results))
		}
		close(transport.release)
		for range 25 {
			if code := <-results; code != 200 {
				t.Fatalf("thumbnail: HTTP %d", code)
			}
		}
	})
}

func TestCatalogBusyTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		transport := thumbnailTransport{make(chan struct{}), make(chan struct{}, 3)}
		defer close(transport.release)
		handler := transport.handler()
		go requestThumbnail(handler)
		go requestThumbnail(handler)
		synctest.Wait()
		start := time.Now()
		if code := requestThumbnail(handler); code != 503 || time.Since(start) != 3*time.Second {
			t.Fatalf("HTTP %d after %s", code, time.Since(start))
		}
	})
}

func TestCatalogQueueReleasesCancelledRequests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		transport := thumbnailTransport{make(chan struct{}), make(chan struct{}, 103)}
		defer close(transport.release)
		handler := transport.handler()
		go requestThumbnail(handler)
		go requestThumbnail(handler)
		synctest.Wait()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		for range 100 {
			go func() {
				req := httptest.NewRequestWithContext(ctx, "POST", "/", strings.NewReader(`{"Action":"thumbnail","ID":1}`))
				handler.ServeHTTP(httptest.NewRecorder(), req)
			}()
		}
		synctest.Wait()
		start := time.Now()
		if code := requestThumbnail(handler); code != 503 || time.Since(start) != 0 {
			t.Fatalf("full queue: HTTP %d after %s", code, time.Since(start))
		}
		cancel()
		synctest.Wait()
		if code := requestThumbnail(handler); code != 503 || time.Since(start) != 3*time.Second {
			t.Fatalf("after cancellation: HTTP %d after %s", code, time.Since(start))
		}
	})
}
