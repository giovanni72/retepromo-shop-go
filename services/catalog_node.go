package services

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"app/internal/shopmodules"
	"app/support/catalog"
	"app/support/catalogimport"
	"app/support/homepage"
	"app/support/media"
	"app/support/storecontent"
)

func imageSet(p catalogimport.CentralProduct) map[string]bool {
	set := map[string]bool{}
	add := func(key *string) {
		if key != nil {
			if hash := media.SharedHash(*key); hash != "" {
				set[hash] = true
			}
		}
	}
	add(p.Item.ImageKey)
	if p.Item.Gallery != nil {
		for _, key := range *p.Item.Gallery {
			add(&key)
		}
	}
	for _, v := range p.Item.Variants {
		add(v.ImageKey)
	}
	return set
}

func (c *CentralCatalog) fetch(ctx context.Context, id int64, opts *catalogimport.SyncOptions, p *catalogimport.CentralProduct) error {
	q := catalogRequest{Action: "product", ID: id, Sync: opts}
	if e := c.Upstream.call(ctx, q, p); e != nil {
		return e
	}
	if p.ID != id {
		return shopmodules.ErrCentral
	}
	for hash := range imageSet(*p) {
		if c.Source.Archive.HasOriginal(hash) {
			continue
		}
		q.Action, q.Digest = "original", hash
		var raw []byte
		if e := c.Upstream.call(ctx, q, &raw); e != nil {
			return e
		}
		if e := c.Source.Archive.Receive(ctx, hash, raw); e != nil {
			return e
		}
	}
	return nil
}

// Dedicated socket for trusted node supervisors. No access to tenant operations.
func (c *CentralCatalog) PublicFeed() http.Handler {
	slots := make(chan struct{}, 8)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			w.WriteHeader(503)
			return
		}
		var q catalogRequest
		if r.Method != "POST" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&q) != nil {
			w.WriteHeader(400)
			return
		}
		var result any
		var err error
		ctx, done := c.read(r.Context())
		defer done()
		switch {
		case q.Action == "search_aliases":
			var dict catalog.SearchDictionary
			dict, err = catalog.Dictionary(ctx)
			result = dict.Entries.V
		case q.Action == "home_templates":
			result, err = homepage.Templates(ctx)
		case q.Action == "information_templates":
			result, err = storecontent.LatestTemplates(ctx)
		case q.Action == "menu":
			result, err = catalog.MenuTemplate(ctx)
		case q.Action == "categories":
			result, err = catalog.CentralCategories(ctx)
		case q.validOffers():
			result, err = c.publicPage(ctx, q)
		case q.Action == "thumbnail" && q.ID > 0:
			result, err = c.Thumbnail(ctx, q.ID)
		case (q.Action == "product" || q.Action == "original") && q.ID > 0:
			var p catalogimport.CentralProduct
			if q.Sync == nil {
				p, err = c.Source.Export(ctx, q.ID)
			} else {
				p, err = c.Source.ExportForSync(ctx, q.ID, *q.Sync)
			}
			if err == nil && q.Action == "original" {
				if !imageSet(p)[q.Digest] {
					w.WriteHeader(404)
					return
				}
				result, err = os.ReadFile(filepath.Join(c.Source.Archive.Root, "v1", q.Digest[:2], q.Digest, "original"))
			} else {
				result = p
			}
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

func (c *CentralCatalog) ListenFeed(path string) (func(), error) {
	if info, e := os.Lstat(path); e == nil && info.Mode()&os.ModeSocket != 0 {
		if e = os.Remove(path); e != nil {
			return nil, e
		}
	}
	l, e := net.Listen("unix", path)
	if e != nil {
		return nil, e
	}
	if e = os.Chmod(path, 0600); e != nil {
		l.Close()
		return nil, e
	}
	server := &http.Server{Handler: c.PublicFeed(), ReadTimeout: 10 * time.Second, WriteTimeout: 40 * time.Second}
	go server.Serve(l)
	return func() { server.Close(); l.Close() }, nil
}
