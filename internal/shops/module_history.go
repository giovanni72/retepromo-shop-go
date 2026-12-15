package shops

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

type ModuleEvent struct {
	ID                 int64     `json:"id"`
	At                 time.Time `json:"at"`
	Actor              int64     `json:"actor"`
	Added              []string  `json:"added"`
	Removed            []string  `json:"removed"`
	CredentialsChanged bool      `json:"credentialsChanged"`
}

func (n *Network) ModuleHistory(ctx context.Context, domain, ref string, before int64) ([]ModuleEvent, error) {
	n.mu.RLock()
	s, ok := n.stores[domain]
	n.mu.RUnlock()
	if !ok || s.Reference != ref || before < 0 {
		return nil, ErrDomain
	}
	conn, err := pgx.Connect(ctx, n.provision.String())
	if err != nil {
		return nil, err
	}
	defer conn.Close(context.Background())
	rows, err := conn.Query(ctx, `SELECT id,changed_at,actor,added,removed,credentials_changed FROM public.managed_module_history
 WHERE shop_id=$1 AND ($2::bigint=0 OR id<$2) ORDER BY id DESC LIMIT 20`, s.ID, before)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ModuleEvent])
}
