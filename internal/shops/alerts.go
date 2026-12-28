package shops

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

type thresholds struct{ cpu, ram, disk, shops int }

func (limits thresholds) alerts(n Node) []string {
	alerts := []string{}
	if !n.Online {
		return []string{"Nodo irraggiungibile"}
	}
	check := func(label string, value *float64, limit int) {
		msg := fmt.Sprintf("%s (soglia %d%%)", label, limit)
		if value == nil {
			for _, old := range n.Alerts {
				if strings.HasPrefix(old, label+" (soglia ") {
					alerts = append(alerts, old)
				}
			}
			return
		}
		if *value >= float64(limit) || slices.Contains(n.Alerts, msg) && *value > float64(limit-5) {
			alerts = append(alerts, msg)
		}
	}
	r := n.Resources
	if r.WAL != nil && r.WAL.Error {
		alerts = append(alerts, "PostgreSQL WAL")
	}
	if b := r.Box; b != nil {
		if b.State != "online" && b.State != "waiting" {
			alerts = append(alerts, "Storage Box · "+b.State)
		}
		if len(b.Late) > 0 {
			alerts = append(alerts, "Backup VPS in ritardo")
		}
		if b.Integrity != nil && b.Integrity.Status == "error" {
			alerts = append(alerts, "Integrità Storage Box")
		}
		check("Storage Box", occupied(b.Total, b.Free), 85)
		for _, x := range n.Backups {
			if x.Kind == "repository" || x.Finished != nil && (x.Verified == nil || x.Verified.Before(x.Started)) {
				alerts = append(alerts, "Backup VPS")
				break
			}
		}
	}
	check("CPU", r.CPU, limits.cpu)
	check("RAM", occupied(r.TotalRAM, r.AvailableRAM), limits.ram)
	check("Disco", occupied(r.DiskMiB, uint64(n.FreeMiB)), limits.disk)
	if n.MaxShops > 0 {
		usage := 100 * float64(n.Shops) / float64(n.MaxShops)
		check("Negozi", &usage, limits.shops)
	}
	return alerts
}

func (limits thresholds) record(ctx context.Context, tx pgx.Tx, n Node) error {
	next := limits.alerts(n)
	if slices.Equal(n.Alerts, next) {
		return nil
	}
	_, err := tx.Exec(ctx, `UPDATE public.managed_nodes SET alerts=$1 WHERE id=$2`, next, n.ID)
	if err != nil {
		return err
	}
	action := "Avviso capacità VPS"
	detail := strings.Join(next, ", ")
	if len(next) > 0 && len(n.Alerts) > 0 {
		action = "Aggiornamento avvisi VPS"
		detail = strings.Join(n.Alerts, ", ") + " → " + detail
	}
	if len(next) == 0 {
		action = "Rientro avviso VPS"
		detail = strings.Join(n.Alerts, ", ")
	}
	_, err = tx.Exec(ctx, `INSERT INTO public.managed_activity(domain,actor,action,detail) VALUES($1,0,$2,$3)`, n.ID, action, detail)
	return err
}
