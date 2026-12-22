package shops

import (
	"context"
	"github.com/jackc/pgx/v5"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

// Retention lists expired copies or purges a single named copy on this node.
// Preserve the domain tombstone even after removing the private metadata.
func Retention(ctx context.Context, dsn, root string, days int, purge string) ([]string, error) {
	return retention(ctx, dsn, root, days, purge, "")
}
func retention(ctx context.Context, dsn, root string, days int, purge, domain string) ([]string, error) {
	if days < 7 || days > 3650 || dsn == "" || !filepath.IsAbs(root) || !privateDir(root) {
		return nil, ErrDomain
	}
	db, e := pgx.Connect(ctx, dsn)
	if e != nil {
		return nil, e
	}
	defer db.Close(context.Background())
	if purge != "" {
		var locked bool
		if e = db.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtextextended('shop-retention',0))").Scan(&locked); e != nil || !locked {
			return nil, ErrDomain
		}
	}
	rows, e := db.Query(ctx, `SELECT resource,operation FROM public.managed_retained r JOIN public.managed_operations o USING(operation)
 WHERE sealed AND finished_at IS NOT NULL AND retained_at<=now()-make_interval(days=>$1)
 AND record->>'id'=shop_id AND record->>'hold'=operation AND record->>'domain'<>''
 AND ($3='' OR record->>'domain'=$3) AND ($2='' OR resource=$2)
 AND NOT EXISTS(SELECT FROM public.managed_transfers WHERE domain=r.record->>'domain' AND step<>'done')
 ORDER BY retained_at`, days, purge, domain)
	if e != nil {
		return nil, e
	}
	var names []string
	var name, op string
	_, e = pgx.ForEachRow(rows, []any{&name, &op}, func() error {
		if !operationID.MatchString(op) || name != "retained_"+provisionKey(op)[:32] {
			return ErrDomain
		}
		names = append(names, name)
		return nil
	})
	if e != nil || purge == "" {
		return names, e
	}
	if len(names) != 1 || names[0] != purge {
		return nil, ErrDomain
	}
	if err := purgeRetained(ctx, db, root, purge); err != nil {
		return nil, err
	}
	return names, nil
}

// The caller holds the retention lock and has checked the sealed operation.
func purgeRetained(ctx context.Context, db *pgx.Conn, root, purge string) error {
	path := filepath.Join(root, purge)
	_, statErr := os.Lstat(path)
	missing := os.IsNotExist(statErr)
	if !missing && !privateDir(path) {
		return ErrDomain
	}
	var safe bool
	e := db.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM pg_roles WHERE rolname=$1 AND (rolcanlogin OR rolsuper))
 AND NOT EXISTS(SELECT FROM pg_database WHERE datname=$1 AND pg_get_userbyid(datdba)<>$1)
 AND NOT EXISTS(SELECT FROM public.managed_shops WHERE id=$1)`, purge).Scan(&safe)
	if e != nil || !safe {
		return ErrDomain
	}
	// Only a retry for the same directory may proceed after file removal.
	tag, e := db.Exec(ctx, `UPDATE public.managed_retained SET record=record||jsonb_build_object('purge_root',$2::text)
 WHERE resource=$1 AND (record->>'purge_root'=$2 OR (NOT $3::boolean AND NOT (record ? 'purge_root')))`, purge, root, missing)
	if e != nil || tag.RowsAffected() != 1 {
		return ErrDomain
	}
	// DROP DATABASE cannot run inside a transaction. Missing resources allow a retry.
	id := pgx.Identifier{purge}.Sanitize()
	for _, q := range []string{"DROP DATABASE IF EXISTS " + id, "DROP ROLE IF EXISTS " + id} {
		if _, e = db.Exec(ctx, q); e != nil {
			return e
		}
	}
	if e = os.RemoveAll(path); e != nil {
		return e
	}
	tag, e = db.Exec(ctx, `UPDATE public.managed_retained SET record=jsonb_build_object('domain',record->>'domain','purged_at',now()) WHERE resource=$1`, purge)
	if e != nil || tag.RowsAffected() != 1 {
		return ErrDomain
	}
	return nil
}

type ArchiveInfo struct {
	Resource   string    `json:"resource"`
	Domain     string    `json:"domain"`
	Generation int64     `json:"generation"`
	Expires    time.Time `json:"expires"`
	Eligible   bool      `json:"eligible"`
	Bytes      int64     `json:"bytes"`
}

func (n LocalNode) archives(ctx context.Context) ([]ArchiveInfo, error) {
	db, e := pgx.Connect(ctx, n.provision.String())
	if e != nil {
		return nil, e
	}
	defer db.Close(context.Background())
	rows, e := db.Query(ctx, `SELECT resource,record->>'domain',generation,retained_at+interval '30 days',
 retained_at<=now()-interval '30 days',coalesce(pg_database_size(d.oid),0)
 FROM managed_retained r JOIN managed_operations o USING(operation) LEFT JOIN pg_database d ON d.datname=r.resource
 WHERE sealed AND finished_at IS NOT NULL AND record->>'hold'=operation AND record->>'id'=shop_id ORDER BY retained_at`)
	if e != nil {
		return nil, e
	}
	list, e := pgx.CollectRows(rows, pgx.RowToStructByPos[ArchiveInfo])
	if e != nil {
		return nil, e
	}
	for i, item := range list {
		if !archiveName.MatchString(item.Resource) {
			return nil, ErrDomain
		}
		e = filepath.WalkDir(filepath.Join(n.root, item.Resource), func(_ string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.Type().IsRegular() {
				info, err := d.Info()
				if err != nil {
					return err
				}
				list[i].Bytes += info.Size()
			}
			return ctx.Err()
		})
		if e != nil && !os.IsNotExist(e) {
			return nil, e
		}
	}
	return list, nil
}

var archiveName = regexp.MustCompile("^retained_[a-f0-9]{32}$")

func (n *Network) Archives(ctx context.Context, node string) ([]ArchiveInfo, error) {
	if node == "local" {
		return n.Local().archives(ctx)
	}
	p, e := n.peer(node)
	if e != nil {
		return nil, e
	}
	r, e := p.Call(ctx, Command{Action: "archives"}, nil, nil)
	return r.Archives, e
}

func lockArchiveDomain(ctx context.Context, c *pgx.Conn, domain string) bool {
	var ok bool
	return c.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtextextended('archive:'||$1,0))", domain).Scan(&ok) == nil && ok
}

func (n *Network) PurgeArchive(ctx context.Context, node, domain, resource string, actor int64) error {
	if actor <= 0 || !archiveName.MatchString(resource) || !n.FleetEnabled() {
		return ErrNode
	}
	c, err := pgx.Connect(ctx, n.provision.String())
	if err != nil {
		return err
	}
	defer c.Close(context.Background())
	if !lockArchiveDomain(ctx, c, domain) {
		return ErrNode
	}
	var active string
	if e := n.registry.QueryRow(ctx, `SELECT node_id FROM managed_placements WHERE domain=$1 AND NOT EXISTS(SELECT FROM managed_transfers WHERE domain=$1 AND step<>'done')`, domain).Scan(&active); e != nil {
		return e
	}
	target, e := n.peer(active)
	if e != nil || !n.gateway.Assigned(domain, active) {
		return ErrNode
	}
	state, e := target.Call(ctx, Command{Action: "state", Domain: domain}, nil, nil)
	if e != nil || !state.Active || state.Hold != "" {
		return ErrNode
	}
	p, e := n.peer(node)
	if e != nil {
		return e
	}
	_, e = p.Call(ctx, Command{Action: "purge", Domain: domain, Reference: resource, Actor: actor}, nil, nil)
	if e == nil {
		n.Record(domain, actor, "Copia eliminata", node+" "+resource)
	}
	return e
}
