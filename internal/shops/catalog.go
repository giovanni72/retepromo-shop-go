package shops

import (
	"context"
	"errors"
	"slices"

	"app/internal/shopmodules"
)

func (n *Network) SetCatalog(ctx context.Context, domain, reference string, enabled bool) error {
	n.management.Lock()
	defer n.management.Unlock()
	n.mu.RLock()
	store, ok := n.stores[domain]
	site := n.sites[domain]
	n.mu.RUnlock()
	if !ok || store.Reference != reference || store.Removal != "" || site == nil || site.SetCatalog == nil {
		return ErrDomain
	}
	if slices.Contains(store.Modules, shopmodules.CentralCatalog) == enabled {
		return nil
	}
	_, conn, err := n.managed(ctx, domain, reference)
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())
	updated := slices.DeleteFunc(slices.Clone(store.Modules), func(id string) bool { return id == shopmodules.CentralCatalog })
	if enabled {
		updated = append(updated, shopmodules.CentralCatalog)
	}
	tag, err := conn.Exec(ctx, "UPDATE public.managed_shops SET modules=$1 WHERE id=$2 AND modules=$3 AND removal=''", updated, store.ID, store.Modules)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errors.New("assegnazione aggiornata da un altro operatore")
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	store = n.stores[domain]
	store.Modules = updated
	n.stores[domain] = store
	site.SetCatalog(enabled)
	return nil
}
