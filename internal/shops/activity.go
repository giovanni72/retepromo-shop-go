package shops

import (
	"context"
	"github.com/jackc/pgx/v5"
	"log/slog"
	"time"
)

type Activity struct {
	ID     int64     `json:"id"`
	At     time.Time `json:"at"`
	Domain string    `json:"domain"`
	Actor  int64     `json:"actor"`
	Action string    `json:"action"`
	Detail string    `json:"detail"`
}

func (n *Network) Record(domain string, actor int64, action, detail string) {
	if err := n.writeActivity(domain, actor, action, detail); err != nil {
		slog.Error("Storico SaaS non aggiornato", "domain", domain, "action", action, "actor", actor)
	}
}

func (n *Network) writeActivity(domain string, actor int64, action, detail string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := n.registry.Exec(ctx, `INSERT INTO public.managed_activity(domain,actor,action,detail) VALUES($1,$2,$3,$4)`, domain, actor, action, detail)
	return err
}
func (n *Network) Activity(ctx context.Context, domain string, before int64) ([]Activity, error) {
	rows, err := n.registry.Query(ctx, `SELECT id,occurred_at,domain,actor,action,detail FROM public.managed_activity WHERE ($1='' OR domain=$1) AND ($2::bigint=0 OR id<$2) ORDER BY id DESC LIMIT 50`, domain, before)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Activity])
}
