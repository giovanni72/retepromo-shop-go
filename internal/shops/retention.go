package shops

import (
	"context"
	"github.com/jackc/pgx/v5"
	"os"
	"path/filepath"
)

// Retention lists expired copies or purges a single named copy on this node.
// Preserve the domain tombstone even after removing the private metadata.
func Retention(ctx context.Context, dsn, root string, days int, purge string) ([]string, error) {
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
 AND ($2='' OR resource=$2)
 AND NOT EXISTS(SELECT FROM public.managed_transfers WHERE domain=r.record->>'domain' AND step<>'done')
 ORDER BY retained_at`, days, purge)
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
	path := filepath.Join(root, purge)
	_, statErr := os.Lstat(path)
	missing := os.IsNotExist(statErr)
	if !missing && !privateDir(path) {
		return nil, ErrDomain
	}
	var safe bool
	e = db.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM pg_roles WHERE rolname=$1 AND (rolcanlogin OR rolsuper))
 AND NOT EXISTS(SELECT FROM pg_database WHERE datname=$1 AND pg_get_userbyid(datdba)<>$1)
 AND NOT EXISTS(SELECT FROM public.managed_shops WHERE id=$1)`, purge).Scan(&safe)
	if e != nil || !safe {
		return nil, ErrDomain
	}
	// Only a retry for the same directory may proceed after file removal.
	tag, e := db.Exec(ctx, `UPDATE public.managed_retained SET record=record||jsonb_build_object('purge_root',$2::text)
 WHERE resource=$1 AND (record->>'purge_root'=$2 OR (NOT $3::boolean AND NOT (record ? 'purge_root')))`, purge, root, missing)
	if e != nil || tag.RowsAffected() != 1 {
		return nil, ErrDomain
	}
	// DROP DATABASE cannot run inside a transaction. Missing resources allow a retry.
	id := pgx.Identifier{purge}.Sanitize()
	for _, q := range []string{"DROP DATABASE IF EXISTS " + id, "DROP ROLE IF EXISTS " + id} {
		if _, e = db.Exec(ctx, q); e != nil {
			return nil, e
		}
	}
	if e = os.RemoveAll(path); e != nil {
		return nil, e
	}
	tag, e = db.Exec(ctx, `UPDATE public.managed_retained SET record=jsonb_build_object('domain',record->>'domain','purged_at',now()) WHERE resource=$1`, purge)
	if e != nil || tag.RowsAffected() != 1 {
		return nil, ErrDomain
	}
	return names, nil
}
