package shops

import (
	"context"
	"errors"
	"fmt"

	"app/internal/buildidentity"
	"github.com/jackc/pgx/v5"
)

// The registry belongs to the provisioning role, not the tenant migration runner.
var registryMigrations = []string{
	`CREATE TABLE IF NOT EXISTS public.managed_shops(
 domain text PRIMARY KEY, id text UNIQUE NOT NULL, name text NOT NULL, email text NOT NULL,
 modules text[] NOT NULL, created_at timestamptz NOT NULL DEFAULT now());
 ALTER TABLE public.managed_shops ADD COLUMN IF NOT EXISTS assisted_owner_id bigint NOT NULL DEFAULT 0;
 ALTER TABLE public.managed_shops ADD COLUMN IF NOT EXISTS removal text NOT NULL DEFAULT '';`,
	historySchema,
	`CREATE TABLE public.managed_provisioning (
 token_hash text PRIMARY KEY, domain text NOT NULL, actor bigint NOT NULL,
 state text NOT NULL, started_at timestamptz NOT NULL DEFAULT now(), finished_at timestamptz);
 CREATE UNIQUE INDEX managed_provisioning_active ON public.managed_provisioning(domain) WHERE finished_at IS NULL;
 ALTER TABLE public.managed_shops ADD COLUMN assisted_secret bytea;`,
	`ALTER TABLE public.managed_shops ADD COLUMN previous_keys bytea;
 CREATE TABLE public.managed_key_state(singleton boolean PRIMARY KEY CHECK(singleton), fingerprint bytea NOT NULL, generation bigint NOT NULL);`,
	`ALTER TABLE public.managed_provisioning ADD COLUMN shop_id text, ADD COLUMN step text NOT NULL DEFAULT 'queued';`,
	`ALTER TABLE public.managed_shops ADD COLUMN delivered_at timestamptz;`,
	`CREATE TABLE public.managed_activity(id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 occurred_at timestamptz NOT NULL DEFAULT clock_timestamp(),domain text NOT NULL,actor bigint NOT NULL,action text NOT NULL, detail text NOT NULL DEFAULT '');
 CREATE INDEX managed_activity_domain ON public.managed_activity(domain,id DESC);`,
	`ALTER TABLE public.managed_shops ADD COLUMN storefront text NOT NULL DEFAULT '' CHECK (storefront IN ('','suspended','maintenance'));`,
	`ALTER TABLE public.managed_shops ADD COLUMN contract jsonb NOT NULL DEFAULT '{}';`,
	`CREATE TABLE public.managed_nodes (
 id text PRIMARY KEY CHECK(id ~ '^[a-z][a-z0-9-]{0,47}$'), name text NOT NULL,
 status text NOT NULL DEFAULT 'active' CHECK(status IN ('active','draining','maintenance','disabled')),
 monthly_cents integer NOT NULL DEFAULT 0 CHECK(monthly_cents>=0),
 max_shops integer NOT NULL DEFAULT 0 CHECK(max_shops>=0),
 db_budget integer NOT NULL DEFAULT 0 CHECK(db_budget>=0),
 release text NOT NULL DEFAULT '', last_seen timestamptz);
 INSERT INTO public.managed_nodes(id,name) VALUES ('local','Nodo locale');
 ALTER TABLE public.managed_shops ADD COLUMN node_id text NOT NULL DEFAULT 'local' REFERENCES public.managed_nodes(id),
 ADD COLUMN assignment_generation bigint NOT NULL DEFAULT 1 CHECK(assignment_generation>0);`,
	`ALTER TABLE public.managed_shops ADD COLUMN hold text NOT NULL DEFAULT '';
 CREATE TABLE public.managed_operations (
 operation text PRIMARY KEY, shop_id text NOT NULL, generation bigint NOT NULL, actor bigint NOT NULL,
 started_at timestamptz NOT NULL DEFAULT now(), finished_at timestamptz);
 CREATE UNIQUE INDEX managed_operations_pending ON public.managed_operations(shop_id) WHERE finished_at IS NULL;`,
	`ALTER TABLE public.managed_operations ADD COLUMN sealed boolean NOT NULL DEFAULT false;`,
	`ALTER TABLE public.managed_nodes ADD COLUMN free_mib bigint NOT NULL DEFAULT 0, ADD COLUMN domains text[] NOT NULL DEFAULT '{}';`,
	`CREATE TABLE public.managed_placements(domain text PRIMARY KEY,node_id text NOT NULL REFERENCES public.managed_nodes(id));
 INSERT INTO public.managed_placements SELECT domain,node_id FROM public.managed_shops;
 CREATE TABLE public.managed_transfers(id text PRIMARY KEY, domain text NOT NULL,source text NOT NULL REFERENCES public.managed_nodes(id),target text NOT NULL REFERENCES public.managed_nodes(id),actor bigint NOT NULL,step text NOT NULL,paused boolean NOT NULL DEFAULT false,started_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now(),CHECK(source<>target));
 CREATE UNIQUE INDEX managed_transfer_pending ON public.managed_transfers(domain) WHERE step<>'done';`,
	`CREATE TABLE public.managed_retained(operation text PRIMARY KEY REFERENCES public.managed_operations(operation),resource text UNIQUE NOT NULL,record jsonb NOT NULL,retained_at timestamptz NOT NULL DEFAULT now());
 CREATE INDEX managed_retained_domain ON public.managed_retained((record->>'domain'));`,
	`ALTER TABLE public.managed_transfers ADD COLUMN estimate_mib bigint NOT NULL DEFAULT 0, ADD COLUMN archive_bytes bigint NOT NULL DEFAULT 0;`,
	`ALTER TABLE public.managed_nodes ADD COLUMN resources jsonb NOT NULL DEFAULT '{}';`,
	`CREATE TABLE public.managed_samples(node_id text NOT NULL REFERENCES public.managed_nodes(id) ON DELETE CASCADE,
 measured_at timestamptz NOT NULL,cpu double precision,ram double precision,disk double precision,
 PRIMARY KEY(node_id,measured_at));
 CREATE INDEX managed_samples_time ON public.managed_samples(measured_at);`,
	`ALTER TABLE public.managed_nodes ADD COLUMN alerts text[] NOT NULL DEFAULT '{}';`,
	`ALTER TABLE public.managed_nodes ADD COLUMN inventory jsonb NOT NULL DEFAULT '[]';`,
	`CREATE TABLE public.managed_backups(domain text NOT NULL,kind text NOT NULL,started_at timestamptz NOT NULL,finished_at timestamptz,verified_at timestamptz,bytes bigint NOT NULL DEFAULT 0,snapshot text NOT NULL DEFAULT '', PRIMARY KEY(domain,kind));
 ALTER TABLE public.managed_nodes ADD COLUMN backups jsonb NOT NULL DEFAULT '[]';`,
	`ALTER TABLE public.managed_shops ADD COLUMN paypal_credentials bytea;`,
	`CREATE TABLE public.managed_landing (
 id integer PRIMARY KEY CHECK(id=1), revision bigint NOT NULL DEFAULT 0,
 draft jsonb, published jsonb, changed_by bigint, changed_at timestamptz, published_at timestamptz);
 INSERT INTO public.managed_landing(id) VALUES(1);`,
	planSchema,
	subscriptionSchema,
	`CREATE TABLE public.managed_plan_changes(
 id bigint GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
 shop_id text NOT NULL, version bigint NOT NULL, revision bigint NOT NULL,
 actor bigint NOT NULL, target jsonb NOT NULL, request jsonb NOT NULL,
 step text NOT NULL, updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(shop_id,version,revision))`,
	// A table-only registry dump would omit the function referenced by this trigger.
	`DROP TRIGGER IF EXISTS managed_contract_log ON public.managed_shops;
 DROP FUNCTION IF EXISTS public.managed_log_contract();`,
	`ALTER TABLE public.managed_placements ADD COLUMN attempt text NOT NULL DEFAULT '';
 ALTER TABLE public.managed_transfers ADD COLUMN cancelled boolean NOT NULL DEFAULT false;
 CREATE TABLE public.managed_aborted_operations(operation text PRIMARY KEY,domain text NOT NULL,created_at timestamptz NOT NULL DEFAULT now());`,
	`ALTER TABLE public.managed_transfers ADD COLUMN cleanup_at timestamptz;
 CREATE INDEX managed_transfer_cleanup ON public.managed_transfers(cleanup_at) WHERE cleanup_at IS NOT NULL;`,
	`ALTER TABLE public.managed_shops ADD COLUMN ssr_mode text NOT NULL DEFAULT '' CHECK(ssr_mode IN ('','on','off'));`,
	`ALTER TABLE public.managed_shops ADD COLUMN ai_model text NOT NULL DEFAULT '', ADD COLUMN ai_version bigint NOT NULL DEFAULT 0;`,
	`CREATE TABLE public.managed_catalog_ai(singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton), model text NOT NULL DEFAULT '', version bigint NOT NULL DEFAULT 0);
 INSERT INTO public.managed_catalog_ai DEFAULT VALUES;`,
	`ALTER TABLE public.managed_shops ADD COLUMN ai_policy jsonb NOT NULL DEFAULT '{}';
 ALTER TABLE public.managed_catalog_ai ADD COLUMN ai_policy jsonb NOT NULL DEFAULT '{}';`,
	manualSchema,
}

func (n *Network) migrateRegistry(ctx context.Context, user string) error {
	build, err := buildidentity.Current()
	if err != nil {
		return err
	}
	n.release = build.DisplayVersion()
	return pgx.BeginFunc(ctx, n.lease, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS public.managed_registry_migrations(version integer PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
			return err
		}
		var last, count int
		if err := tx.QueryRow(ctx, "SELECT coalesce(max(version),0),count(*) FROM public.managed_registry_migrations").Scan(&last, &count); err != nil {
			return err
		}
		if last != count || last > len(registryMigrations) {
			return errors.New("registro negozi incompatibile")
		}
		for i := last; i < len(registryMigrations); i++ {
			if _, err := tx.Exec(ctx, registryMigrations[i]); err != nil {
				return fmt.Errorf("migrazione registro %d: %w", i+1, err)
			}
			if _, err := tx.Exec(ctx, "INSERT INTO public.managed_registry_migrations(version) VALUES($1)", i+1); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE public.managed_nodes SET release=$1,db_budget=$2,max_shops=$3,last_seen=now() WHERE id='local'`, n.release, n.limits.budget, n.limits.stores); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE public.managed_transfers SET paused=true,updated_at=now() WHERE step<>'done' AND NOT paused"); err != nil {
			return err
		}
		// Grant only registry objects owned by the provisioning role.
		rows, err := tx.Query(ctx, `SELECT relname FROM pg_class
            WHERE relnamespace='public'::regnamespace AND relowner=current_user::regrole
            AND starts_with(relname,'managed_') AND relkind IN ('r','p','S') ORDER BY relname`)
		if err != nil {
			return err
		}
		names, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, name := range names {
			if _, err := tx.Exec(ctx, "GRANT SELECT ON "+pgx.Identifier{"public", name}.Sanitize()+" TO "+pgx.Identifier{user}.Sanitize()); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `UPDATE public.managed_provisioning p SET state=CASE WHEN EXISTS(SELECT FROM public.managed_shops s WHERE s.domain=p.domain AND (p.shop_id IS NULL OR p.shop_id=s.id)) THEN 'completed' ELSE 'interrupted' END,finished_at=now() WHERE finished_at IS NULL`)
		return err
	})
}

type Node struct {
	Backups      []BackupReport `json:"backups"`
	Alerts       []string       `json:"alerts"`
	Resources    NodeResources  `json:"resources"`
	Online       bool           `json:"online"`
	FreeMiB      int64          `json:"freeMiB"`
	Domains      []string       `json:"domains"`
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	Status       string         `json:"status"`
	MonthlyCents int            `json:"monthlyCents"`
	Shops        int            `json:"shops"`
	MaxShops     int            `json:"maxShops"`
	Budget       int            `json:"budget"`
	Release      string         `json:"release"`
}

func (n *Network) Nodes(ctx context.Context) ([]Node, error) {
	rows, err := n.registry.Query(ctx, `SELECT n.backups,n.alerts,n.resources,(n.id='local' OR coalesce(n.last_seen>now()-interval '90 seconds',false)),n.free_mib,n.domains,n.id,n.name,n.status,n.monthly_cents,CASE WHEN n.id='local' THEN count(s.id) ELSE cardinality(n.domains) END,n.max_shops,n.db_budget,n.release FROM public.managed_nodes n LEFT JOIN public.managed_shops s ON s.node_id=n.id WHERE n.status<>'disabled' GROUP BY n.id ORDER BY n.id`)
	if err != nil {
		return nil, err
	}
	nodes, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Node])
	for i := range nodes {
		if nodes[i].ID == "local" {
			r, free, _ := n.resources()
			nodes[i].Backups, err = n.backupReports(ctx)
			if err != nil {
				return nil, err
			}
			n.backupHealth(&r, nodes[i].Backups, n.Panel())
			nodes[i].Resources = r
			nodes[i].FreeMiB = int64(free)
		}
	}
	return nodes, err
}
