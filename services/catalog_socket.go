package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"time"

	"app/internal/shopmodules"
	"app/support/catalogimport"
)

var ErrCatalogBusy = errors.New("catalogo centrale occupato")

const MaxCentralPageSize = 500

// Each socket belongs to one shop. The parent fixes both database contexts;
// requests only select public catalog operations, never paths or credentials.
type catalogRequest struct {
	Linked                 []int64
	Digest                 string
	Action, Search, Status string
	ID, Brand, After       int64
	PerPage, Markup        int
	Sync                   *catalogimport.SyncOptions
}

func (q catalogRequest) validOffers() bool {
	return q.Action == "offers" && q.PerPage > 0 && q.PerPage <= MaxCentralPageSize &&
		q.After >= 0 && len(q.Search) <= 240 && (q.Status == "pending" || q.Status == "imported")
}

func (s *Services) CatalogHandler(scope func(context.Context) context.Context) http.Handler {
	slots := make(chan struct{}, 2)
	// Keep the per-shop backlog bounded independently of the lazy-loaded thumbnails.
	admitted := make(chan struct{}, cap(slots)+100)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case admitted <- struct{}{}:
			defer func() { <-admitted }()
		default:
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		var q catalogRequest
		if r.Method != "POST" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q) != nil {
			w.WriteHeader(400)
			return
		}
		timer := time.NewTimer(3 * time.Second)
		defer timer.Stop()
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		case <-r.Context().Done():
			return
		case <-timer.C:
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if !s.CentralEnabled() && !((q.Action == "search_aliases" || q.Action == "categories" || q.Action == "menu" || q.Action == "information_templates" || q.Action == "home_templates") && s.Managed && s.Central != nil) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		ctx := scope(r.Context())
		var result any
		var err error
		switch {
		case q.Action == "search_aliases":
			result, err = s.Central.SearchAliases(ctx)
		case q.Action == "home_templates":
			result, err = s.Central.HomeTemplates(ctx)
		case q.Action == "information_templates":
			result, err = s.Central.InformationTemplates(ctx)
		case q.Action == "menu":
			result, err = s.Central.Menu(ctx)
		case q.Action == "categories":
			result, err = s.Central.Categories(ctx)
		case q.validOffers():
			result, err = s.Offers(ctx, q.Search, q.Status, q.Brand, q.After, q.PerPage)
		case q.Action == "thumbnail" && q.ID > 0:
			result, err = s.Central.Thumbnail(ctx, q.ID)
		case q.Action == "offer" && q.ID > 0 && q.Markup >= -100 && q.Markup <= 1000:
			result, err = s.Offer(ctx, q.ID, q.Markup, q.Sync)
		default:
			w.WriteHeader(400)
			return
		}
		if err != nil {
			w.WriteHeader(404)
			return
		}
		_ = json.NewEncoder(w).Encode(result)
	})
}

func RemoteCatalog(socket string) *CentralCatalog {
	return &CentralCatalog{remote: &http.Client{Timeout: 35 * time.Second, Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}}}
}
func (c *CentralCatalog) call(ctx context.Context, q catalogRequest, result any) error {
	body, err := json.Marshal(q)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", "http://catalog/", bytes.NewReader(body))
	if err != nil {
		return err
	}
	res, err := c.remote.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusServiceUnavailable {
		return ErrCatalogBusy
	}
	if res.StatusCode != 200 {
		return shopmodules.ErrCentral
	}
	return json.NewDecoder(res.Body).Decode(result)
}
