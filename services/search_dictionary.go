package services

import (
	"context"
	"sync"
	"time"

	"go.laravel.com/date"

	"app/internal/shopmodules"
	"app/support/catalog"
)

func (c *CentralCatalog) SearchAliases(ctx context.Context) ([]catalog.SearchAlias, error) {
	if c == nil {
		return nil, shopmodules.ErrCentral
	}
	if c.Upstream != nil {
		return c.Upstream.SearchAliases(ctx)
	}
	if c.remote != nil {
		var entries []catalog.SearchAlias
		err := c.call(ctx, catalogRequest{Action: "search_aliases"}, &entries)
		if err == nil && !catalog.ValidAliases(entries) {
			return nil, shopmodules.ErrCentral
		}
		return entries, err
	}
	if c.Context == nil {
		return nil, shopmodules.ErrCentral
	}
	central, done := c.read(ctx)
	defer done()
	dict, err := catalog.Dictionary(central)
	return dict.Entries.V, err
}

// Cache only shared aliases, per shop process. A disconnected shop keeps the last known list.
type sharedAliases struct {
	mu      sync.Mutex
	entries []catalog.SearchAlias
	next    time.Time
	offline bool
}

func (s *Services) SharedSearchAliases(ctx context.Context) ([]catalog.SearchAlias, bool) {
	if !s.Managed {
		return nil, false
	}
	cache := s.sharedAliases
	cache.mu.Lock()
	defer cache.mu.Unlock()
	now := date.Now(ctx)
	if !now.Before(cache.next) {
		request, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
		defer cancel()
		list, err := s.Central.SearchAliases(request)
		// Cancelling a typeahead request says nothing about the central feed.
		if err != nil && ctx.Err() != nil {
			return cache.entries, cache.offline
		}
		cache.offline = err != nil
		if err == nil {
			cache.entries = list
		}
		cache.next = now.Add(time.Minute)
	}
	return cache.entries, cache.offline
}
