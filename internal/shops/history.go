package shops

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"app/database/migrations"
)

const historySchema = `
ALTER TABLE public.managed_shops ADD COLUMN IF NOT EXISTS stripe_credentials bytea,
 ADD COLUMN IF NOT EXISTS module_revision bigint NOT NULL DEFAULT 0;
CREATE TABLE IF NOT EXISTS public.managed_module_history(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 shop_id text NOT NULL, changed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 actor bigint NOT NULL, added text[] NOT NULL, removed text[] NOT NULL, credentials_changed boolean NOT NULL DEFAULT false
);
CREATE INDEX IF NOT EXISTS managed_module_shop ON public.managed_module_history(shop_id,id DESC);
INSERT INTO public.managed_module_history(shop_id,actor,added,removed)
 SELECT id,0,modules,'{}' FROM public.managed_shops s WHERE cardinality(modules)>0
 AND NOT EXISTS(SELECT FROM public.managed_module_history h WHERE h.shop_id=s.id);

CREATE TABLE IF NOT EXISTS public.managed_shop_history (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 shop_id text NOT NULL,
 domain text NOT NULL,
 started_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 release text NOT NULL,
 target integer NOT NULL,
 outcome text NOT NULL DEFAULT 'incomplete',
 report jsonb
);
CREATE INDEX IF NOT EXISTS managed_shop_history_domain ON public.managed_shop_history(domain,id DESC);
CREATE INDEX IF NOT EXISTS managed_shop_history_outcome ON public.managed_shop_history(outcome,id DESC);`

type HistoryEntry struct {
	ID        int64           `json:"id"`
	Domain    string          `json:"domain"`
	StartedAt time.Time       `json:"startedAt"`
	Release   string          `json:"release"`
	Target    int             `json:"target"`
	Outcome   string          `json:"outcome"`
	Report    *DatabaseReport `json:"report"`
}

type HistoryPage struct {
	Entries []HistoryEntry `json:"entries"`
	Before  int64          `json:"before"`
}

func (n *Network) register(ctx context.Context, conn *pgx.Conn, s Store, task string, history []ContractRecord, binding AISettings) error {
	_, err := conn.Exec(ctx, `WITH created AS (
 INSERT INTO public.managed_shops(domain,id,name,email,modules,assisted_owner_id,assisted_secret,stripe_credentials,previous_keys,storefront,contract,created_at,delivered_at,hold,assignment_generation,paypal_credentials,module_revision,ssr_mode,ai_model,ai_version,ai_policy)
 VALUES($1,$2,$3,$4,$5,$6,$10,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$23,$24,$25,$26) RETURNING id,domain,modules,hold,assignment_generation
 ), reset_reports AS (
 DELETE FROM public.managed_backups b USING created WHERE b.domain=created.domain AND b.kind IN ('database','full','media')
 ), contract_log AS (
 INSERT INTO public.managed_contract_history(shop_id,recorded_at,contract)
 SELECT id,at,contract FROM created CROSS JOIN LATERAL (
 SELECT at,contract FROM jsonb_to_recordset(coalesce($22::jsonb,'[]')) AS h(at timestamptz, contract jsonb)
 WHERE NOT EXISTS(SELECT FROM public.managed_contract_history old WHERE old.shop_id=created.id AND old.recorded_at=h.at AND old.contract=h.contract)
 UNION ALL SELECT now(),$15 WHERE coalesce(($15::jsonb->>'version')::bigint,0)>0 AND (coalesce(jsonb_array_length($22::jsonb),0)=0 OR (created.hold='' AND EXISTS(SELECT FROM public.managed_contract_history old WHERE old.shop_id=created.id)))
 ) records ORDER BY at
 ), held AS (INSERT INTO public.managed_operations(operation,shop_id,generation,actor) SELECT hold,id,assignment_generation,0 FROM created WHERE hold<>''
 ), assigned AS (INSERT INTO public.managed_module_history(shop_id,actor,added,removed)
 SELECT id,coalesce((SELECT actor FROM public.managed_provisioning WHERE token_hash=$11),0),modules,'{}' FROM created WHERE cardinality(modules)>0),
 logged AS (INSERT INTO public.managed_activity(domain,actor,action,detail)
 SELECT domain,coalesce((SELECT actor FROM public.managed_provisioning WHERE token_hash=$11),0),'Negozio creato',array_to_string(modules,', ') FROM created)
 INSERT INTO public.managed_shop_history(shop_id,domain,release,target,outcome,report)
 SELECT id,domain,$7,$8,'created',$9 FROM created`,
		s.Domain, s.ID, s.Name, s.Email, s.Modules, s.AssistedOwnerID, n.release, len(migrations.All), s.Database, s.assistedSecret, task, s.stripe, s.previousKeys, s.Storefront, s.Contract, s.CreatedAt, s.DeliveredAt, s.hold, s.Generation, s.paypal, s.Revision, history, s.SSRMode, binding.Model, binding.Version, binding.Policy.Defaults())
	return err
}

func (n *Network) reopen(ctx context.Context, conn *pgxpool.Pool, s *Store) (*Instance, error) {
	// Persist the attempt before touching the tenant. A crash leaves an incomplete entry.
	var id int64
	err := conn.QueryRow(ctx, `INSERT INTO public.managed_shop_history(shop_id,domain,release,target)
 VALUES($1,$2,$3,$4) RETURNING id`, s.ID, s.Domain, n.release, len(migrations.All)).Scan(&id)
	if err != nil {
		s.Database = DatabaseReport{CheckedAt: time.Now().UTC().Format(time.RFC3339), Failure: "Impossibile registrare il controllo nel centrale."}
		return nil, err
	}
	site, openErr := n.initialize(ctx, s, false)
	outcome := "current"
	if openErr != nil {
		outcome = "failed"
	} else if s.Database.Added > 0 {
		outcome = "updated"
	}
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if tag, err := conn.Exec(finish, `UPDATE public.managed_shop_history SET outcome=$2,report=$3 WHERE id=$1`, id, outcome, s.Database); err != nil || tag.RowsAffected() != 1 {
		slog.Error("Esito del controllo non salvato", "domain", s.Domain, "id", id)
	}
	return site, openErr
}

func (n *Network) History(ctx context.Context, domain, outcome string, before int64) (HistoryPage, error) {
	const size = 20
	page := HistoryPage{Entries: make([]HistoryEntry, 0, size)}
	conn, err := pgx.Connect(ctx, n.provision.String())
	if err != nil {
		return page, errors.New("registro negozi non raggiungibile")
	}
	defer conn.Close(context.Background())
	rows, err := conn.Query(ctx, `SELECT id,domain,started_at,release,target,outcome,report
 FROM public.managed_shop_history
 WHERE ($1='' OR domain=$1) AND ($2='' OR outcome=$2) AND ($3::bigint=0 OR id<$3)
 ORDER BY id DESC LIMIT $4`, domain, outcome, before, size+1)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		if len(page.Entries) == size {
			page.Before = page.Entries[size-1].ID
			break
		}
		var entry HistoryEntry
		if err = rows.Scan(&entry.ID, &entry.Domain, &entry.StartedAt, &entry.Release, &entry.Target, &entry.Outcome, &entry.Report); err != nil {
			return page, err
		}
		page.Entries = append(page.Entries, entry)
	}
	return page, rows.Err()
}
