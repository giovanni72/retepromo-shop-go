package shops

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
)

type Sample struct {
	At   time.Time `json:"at"`
	CPU  *float64  `json:"cpu"`
	RAM  *float64  `json:"ram"`
	Disk *float64  `json:"disk"`
}

func occupied(total, free uint64) *float64 {
	if total == 0 || free > total {
		return nil
	}
	used := float64(total-free) * 100 / float64(total)
	return &used
}
func (n *Network) monitorResources() {
	timer := time.NewTicker(time.Minute)
	defer timer.Stop()
	for {
		ctx, cancel := context.WithTimeout(n.life, 10*time.Second)
		n.sampleWAL(ctx)
		err := n.saveSamples(ctx)
		cancel()
		if err != nil && n.life.Err() == nil {
			slog.Warn("Campioni risorse VPS non salvati")
		}
		select {
		case <-n.life.Done():
			return
		case <-timer.C:
		}
	}
}
func (n *Network) saveSamples(ctx context.Context) error {
	nodes, e := n.Nodes(ctx)
	if e != nil {
		return e
	}
	c, e := pgx.Connect(ctx, n.provision.String())
	if e != nil {
		return e
	}
	defer c.Close(context.Background())
	return pgx.BeginFunc(ctx, c, func(tx pgx.Tx) error {
		if _, e := tx.Exec(ctx, "DELETE FROM public.managed_samples WHERE measured_at<now()-interval '168 hours'"); e != nil {
			return e
		}
		for _, node := range nodes {
			if e := n.thresholds.record(ctx, tx, node); e != nil {
				return e
			}
			if !node.Online {
				continue
			}
			r := node.Resources
			_, err := tx.Exec(ctx, `INSERT INTO public.managed_samples(node_id,measured_at,cpu,ram,disk)
 VALUES($1,date_trunc('minute',now()),$2,$3,$4) ON CONFLICT DO NOTHING`, node.ID, r.CPU, occupied(r.TotalRAM, r.AvailableRAM), occupied(r.DiskMiB, uint64(node.FreeMiB)))
			if err != nil {
				return err
			}
		}
		return nil
	})
}

func (n *Network) Samples(ctx context.Context, node string, hours int) ([]Sample, error) {
	if !nodeAlias.MatchString(node) || (hours != 24 && hours != 168) {
		return nil, ErrNode
	}
	minutes := 15
	if hours == 168 {
		minutes = 60
	}
	rows, e := n.registry.Query(ctx, `WITH periods AS (
 SELECT date_bin($2::int * interval '1 minute',now(),timestamptz '2000-01-01 UTC') AS last,
 $2::int * interval '1 minute' AS width
 ), bins AS (SELECT generate_series(last-($3::int-1)*width,last,width) AS at,width FROM periods)
 SELECT at,avg(cpu),avg(ram),avg(disk) FROM bins LEFT JOIN public.managed_samples
 ON node_id=$1 AND measured_at>=at AND measured_at<at+width GROUP BY at ORDER BY at`, node, minutes, hours*60/minutes)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Sample])
}
