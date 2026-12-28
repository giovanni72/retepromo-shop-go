package shops

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Keep the local removal marker until every configured node acknowledges the
// same immutable shop ID. A lost reply can be retried after either side restarts.
func (n *Network) eraseShopCopies(ctx context.Context, c *pgx.Conn, s Store) error {
	var missing bool
	if err := c.QueryRow(ctx, `SELECT EXISTS(SELECT FROM managed_nodes WHERE status<>'disabled' AND id<>'local' AND id<>ALL(coalesce($1::text[],'{}')))`, slices.Collect(maps.Keys(n.activePeers()))).Scan(&missing); err != nil || missing {
		return ErrNode
	}
	for _, peer := range n.activePeers() {
		if _, err := peer.Call(ctx, Command{Action: "erase-copies", Domain: s.Domain, Reference: s.ID}, nil, nil); err != nil {
			return err
		}
	}
	return n.eraseCopies(ctx, c, s.Domain, s.ID)
}

func (n LocalNode) eraseInactiveCopies(ctx context.Context, domain, id string) error {
	if d, err := Domain(domain); err != nil || d != domain || !identifier.MatchString(id) {
		return ErrDomain
	}
	n.management.RLock()
	defer n.management.RUnlock()
	defer n.lockDomain(domain)()
	c, err := pgx.Connect(ctx, n.provision.String())
	if err != nil {
		return err
	}
	defer c.Close(context.Background())
	if !lockArchiveDomain(ctx, c, domain) {
		return ErrNode
	}
	var safe, known bool
	err = c.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtextextended('shop:'||$1,0))
 AND NOT EXISTS(SELECT FROM managed_shops WHERE domain=$1 OR id=$2)
 AND NOT EXISTS(SELECT FROM pg_database WHERE datname=$2)
 AND NOT EXISTS(SELECT FROM pg_roles WHERE rolname=$2)
 AND NOT EXISTS(SELECT FROM managed_shop_history WHERE shop_id=$2 AND domain<>$1),
 EXISTS(SELECT FROM managed_shop_history WHERE shop_id=$2 AND domain=$1)`, domain, id).Scan(&safe, &known)
	if err != nil || !safe {
		return ErrDomain
	}
	if !known {
		// A node that has never hosted this shop (or already acknowledged it)
		// must not delete unrelated files supplied by an inconsistent request.
		return n.confirmCopiesAbsent(ctx, c, id)
	}
	if err = removeShopFiles(filepath.Join(n.root, id), false); err != nil {
		return err
	}
	return n.eraseCopies(ctx, c, domain, id)
}

func (n *Network) confirmCopiesAbsent(ctx context.Context, c *pgx.Conn, id string) error {
	var present bool
	if err := c.QueryRow(ctx, `SELECT EXISTS(SELECT FROM managed_operations WHERE shop_id=$1) OR EXISTS(SELECT FROM managed_retained WHERE record->>'id'=$1)`, id).Scan(&present); err != nil || present {
		return ErrNode
	}
	if _, err := os.Lstat(filepath.Join(n.root, id)); !os.IsNotExist(err) {
		return ErrNode
	}
	for _, folder := range []string{"deleted-backups", transferDir} {
		if err := shopArchives(filepath.Join(n.root, folder), id, false); err != nil {
			return err
		}
	}
	return nil
}

func (n *Network) eraseCopies(ctx context.Context, c *pgx.Conn, domain, id string) error {
	var safe bool
	err := c.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtextextended('shop-retention',0))
 AND NOT EXISTS(SELECT FROM managed_transfers WHERE domain=$1 AND (step<>'done' OR cleanup_at IS NOT NULL))
 AND NOT EXISTS(SELECT FROM managed_operations WHERE shop_id=$2 AND finished_at IS NULL)`, domain, id).Scan(&safe)
	if err != nil || !safe {
		return ErrNode
	}
	rows, err := c.Query(ctx, `SELECT resource,operation,shop_id=$1 AND sealed AND record->>'domain'=$2 AND
 (record ? 'purged_at' OR (record->>'id'=shop_id AND record->>'hold'=operation)),record ? 'purged_at'
 FROM managed_retained JOIN managed_operations USING(operation) WHERE shop_id=$1 OR record->>'id'=$1`, id, domain)
	if err != nil {
		return err
	}
	var name, op string
	var valid, purged bool
	var copies []string
	_, err = pgx.ForEachRow(rows, []any{&name, &op, &valid, &purged}, func() error {
		if !valid || !operationID.MatchString(op) || name != "retained_"+provisionKey(op)[:32] {
			return ErrDomain
		}
		if !purged {
			copies = append(copies, name)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err = n.eraseRemote(ctx, id); err != nil {
		return err
	}
	for _, name := range copies {
		if err := purgeRetained(ctx, c, n.root, name); err != nil {
			return err
		}
	}
	for _, folder := range []string{"deleted-backups", transferDir} {
		if err := shopArchives(filepath.Join(n.root, folder), id, true); err != nil {
			return err
		}
	}
	return pgx.BeginFunc(ctx, c, func(tx pgx.Tx) error {
		// Fence delayed stage messages before deleting the original transfer records.
		if _, err := tx.Exec(ctx, `INSERT INTO managed_aborted_operations(operation,domain)
 SELECT operation,$2 FROM managed_operations WHERE shop_id=$1 AND actor=0 ON CONFLICT DO NOTHING`, id, domain); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM managed_transfers t USING managed_operations o
 WHERE t.id=o.operation AND t.domain=$2 AND o.shop_id=$1 AND t.step='done' AND t.cleanup_at IS NULL`, id, domain); err != nil {
			return err
		}
		for _, query := range []string{
			`DELETE FROM managed_retained r USING managed_operations o WHERE r.operation=o.operation AND o.shop_id=$1 AND r.record ? 'purged_at'`,
			`DELETE FROM managed_operations WHERE shop_id=$1 AND finished_at IS NOT NULL`,
			`DELETE FROM managed_plan_changes WHERE shop_id=$1`,
			`DELETE FROM managed_contract_history WHERE shop_id=$1`,
			`DELETE FROM managed_module_history WHERE shop_id=$1`,
			`DELETE FROM managed_provisioning WHERE shop_id=$1`,
			`DELETE FROM managed_shop_history WHERE shop_id=$1`,
		} {
			if _, err := tx.Exec(ctx, query, id); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM managed_manual_backup WHERE domain=$1 AND state<>'running'`, domain); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM managed_backups WHERE domain=$1 AND kind IN ('database','full','media')`, domain)
		return err
	})
}

func shopArchives(root, id string, erase bool) error {
	if _, err := os.Lstat(root); os.IsNotExist(err) {
		return nil
	}
	if !privateDir(root) || !identifier.MatchString(id) {
		return ErrDomain
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), id+"-") {
			if !erase {
				return ErrNode
			}
			if err := os.RemoveAll(filepath.Join(root, entry.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}
