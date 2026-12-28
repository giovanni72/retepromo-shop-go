package shops

import (
	"app/internal/storagebox"
	"archive/tar"
	"cmp"
	"context"
	"errors"
	"hash/fnv"
	"io"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"

	"time"

	"github.com/jackc/pgx/v5"
)

type vault = storagebox.Repository
type BackupReport struct {
	Domain   string     `json:"domain"`
	Kind     string     `json:"kind"`
	Started  time.Time  `json:"started"`
	Finished *time.Time `json:"finished"`
	Verified *time.Time `json:"verified"`
	Bytes    int64      `json:"bytes"`
	Snapshot string     `json:"snapshot"`
}

func (n *Network) backupReports(ctx context.Context) ([]BackupReport, error) {
	rows, err := n.registry.Query(ctx, "SELECT domain,kind,started_at,finished_at,verified_at,bytes,snapshot FROM managed_backups ORDER BY domain,kind")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[BackupReport])
}

func (n *Network) streamShop(ctx context.Context, v vault, s Store, kind, name string, live bool) (string, int64, error) {
	dsn := n.environment(s).String("DATABASE_URL")
	lock, e := v.Acquire(ctx)
	if e != nil {
		return "", 0, e
	}
	defer lock.Close()
	var catalog *catalogVersion
	var dependency string
	if v.Split && (kind == "full" || kind == "media") {
		catalog, e = n.ensureCatalog(ctx, lock)
		if e != nil {
			return "", 0, e
		}
		dependency = catalog.id
	}
	return lock.SaveLinked(ctx, s.ID, kind, name, dependency, func(w io.Writer) error {
		if live {
			return n.captureFull(ctx, s, dsn, w, catalog)
		}
		if name != storagebox.Database {
			t := tar.NewWriter(w)
			if name == storagebox.Bundle {
				data, e := n.snapshotMetadata(ctx, s, storagebox.Database, nil)
				if e != nil {
					return e
				}
				if e = storagebox.AddBytes(t, "shop.json", data); e != nil {
					return e
				}
			}
			var paths []string
			add := func(path string) error { paths = append(paths, path); return nil }
			if e := storagebox.AddTree(ctx, t, filepath.Join(n.root, s.ID, "media"), "media"); e != nil {
				return e
			}
			if e := n.sharedPaths(ctx, dsn, add); e != nil {
				return e
			}
			if e := catalog.write(ctx, t, n.root, paths); e != nil {
				return e
			}
			if e := t.Close(); e != nil {
				return e
			}
		}
		if name == storagebox.Media {
			return nil
		}
		return storagebox.Dump(ctx, dsn, false, w)
	})
}

func (n *Network) prepareCopy(ctx context.Context, v vault, s Store, kind string) (string, int64, error) {
	if s.Domain == "@central" {
		if kind == "node" {
			return v.Save(ctx, s.Domain, kind, storagebox.Media, func(w io.Writer) error { return n.nodeFiles(ctx, w) })
		}
		if kind == "rotation" {
			p, e := n.BackupPolicy()
			if e != nil {
				return "", 0, e
			}
			return "", 0, rotateBox(ctx, v, p)
		}
		if kind == "database" {
			return v.Save(ctx, s.Domain, kind, storagebox.Database, func(w io.Writer) error { return storagebox.Dump(ctx, n.centralDSN, false, w) })
		}
		if kind == "media" && filepath.IsAbs(n.centralMedia) {
			return v.Save(ctx, s.Domain, kind, storagebox.Media, func(w io.Writer) error {
				t := tar.NewWriter(w)
				if e := storagebox.AddTree(ctx, t, n.centralMedia, "media"); e != nil {
					return e
				}
				return t.Close()
			})
		}
		return "", 0, ErrBackup
	}
	if kind == "registry" {
		return v.Save(ctx, s.Domain, kind, storagebox.Database, func(w io.Writer) error { return storagebox.Dump(ctx, n.provision.String(), true, w) })
	}
	live, conn, err := n.accessManaged(ctx, s.Domain, s.Reference, false, true)
	if err != nil {
		return "", 0, err
	}
	defer conn.Close(context.Background())
	if live.Generation != s.Generation || live.Removal != "" || live.hold != "" {
		return "", 0, ErrDomain
	}
	if kind == "database" {
		return n.streamShop(ctx, v, live, kind, storagebox.Database, false)
	}
	if kind == "media" {
		return n.streamShop(ctx, v, live, kind, storagebox.Media, false)
	}
	if kind != "full" {
		return "", 0, ErrDomain
	}
	return n.streamShop(ctx, v, live, kind, storagebox.Bundle, true)
}
func (n *Network) vaultJob(v vault, s Store, kind string, interval time.Duration) error {
	budget := 2 * time.Hour
	if kind == "full" || kind == "media" || kind == "node" {
		budget = 12 * time.Hour
	}
	ctx, cancel := context.WithTimeout(n.life, budget)
	defer cancel()
	if kind == "rotation" {
		lease, e := v.Maintenance()
		if errors.Is(e, storagebox.ErrBusy) {
			return nil
		}
		if e != nil {
			return e
		}
		defer lease.Close()
	}
	shop := s.Domain != "@central" && kind != "registry"
	if shop {
		n.management.RLock()
		defer n.management.RUnlock()
		if kind == "database" {
			// Skip a busy shop before claiming the job so the next tick can retry.
			release, ok := n.tryReadDomain(s.Domain)
			if !ok {
				return nil
			}
			defer release()
		}
	}
	var started time.Time
	err := n.registry.QueryRow(ctx, `INSERT INTO managed_backups(domain,kind,started_at)
 SELECT $1,$2,now() WHERE $1='@central' OR $2='registry' OR EXISTS(SELECT FROM managed_shops WHERE domain=$1 AND id=$4 AND assignment_generation=$5 AND hold='' AND removal='')
 ON CONFLICT(domain,kind) DO UPDATE SET started_at=now(),finished_at=NULL
 WHERE managed_backups.started_at<now()-$3*interval '1 second'
 OR (managed_backups.finished_at IS NOT NULL AND managed_backups.finished_at<now()-interval '5 minutes'
 AND (managed_backups.verified_at IS NULL OR managed_backups.verified_at<managed_backups.started_at)) RETURNING started_at`, s.Domain, kind, interval.Seconds(), s.ID, s.Generation).Scan(&started)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if shop && kind != "database" {
		// Only queue a heavy reader when a copy is due.
		defer n.domainAccess(s.Domain, true)()
	}
	id, size, err := n.prepareCopy(ctx, v.For(kind), s, kind)
	action := "Backup verificato"
	if err != nil {
		action = "Backup non verificato"
	}
	if ctx.Err() != nil {
		err = errors.Join(err, ctx.Err())
	}
	finish, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer stop()
	tag, e := n.registry.Exec(finish, `UPDATE managed_backups SET finished_at=now(),verified_at=CASE WHEN $3 THEN now() ELSE verified_at END,bytes=CASE WHEN $3 THEN $4 ELSE bytes END,snapshot=CASE WHEN $3 THEN $5 ELSE snapshot END WHERE domain=$1 AND kind=$2 AND started_at=$6`, s.Domain, kind, err == nil, size, id, started)
	if e == nil && tag.RowsAffected() == 1 {
		reference := id
		if err != nil {
			reference = storagebox.Diagnostic(err)
		}
		if err == nil && kind == "full" {
			reference = n.remoteReference(s.ID, "full", id)
		}
		n.Record(s.Domain, 0, action, kind+" · "+reference)
	}
	if err != nil {
		return err
	}
	return e
}
func (n *Network) missingFull(domain string) bool {
	ctx, cancel := context.WithTimeout(n.life, time.Second)
	defer cancel()
	var missing bool
	err := n.registry.QueryRow(ctx, "SELECT NOT EXISTS(SELECT FROM managed_backups WHERE domain=$1 AND kind='full' AND verified_at IS NOT NULL)", domain).Scan(&missing)
	return err == nil && missing
}

// A failed attempt must not take precedence over other unverified shops forever.
func orderFullBackups(stores []Store, reports []BackupReport) {
	byDomain := make(map[string]BackupReport)
	for _, r := range reports {
		if r.Kind == "full" {
			byDomain[r.Domain] = r
		}
	}
	slices.SortFunc(stores, func(a, b Store) int {
		x, y := byDomain[a.Domain], byDomain[b.Domain]
		if x.Verified == nil && y.Verified != nil {
			return -1
		}
		if y.Verified == nil && x.Verified != nil {
			return 1
		}
		if x.Verified != nil && y.Verified != nil {
			if c := x.Verified.Compare(*y.Verified); c != 0 {
				return c
			}
		}
		return cmp.Or(x.Started.Compare(y.Started), strings.Compare(a.Domain, b.Domain))
	})
}

// Independent timers keep running during a full upload, readback or maintenance.
func (n *Network) monitorCritical(kind string) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		n.runCritical(kind)
		select {
		case <-n.life.Done():
			return
		case <-ticker.C:
		}
	}
}
func (n *Network) runCritical(kind string) {
	v := n.currentVault()
	if !v.Split || !v.Valid() {
		return
	}
	p, e := n.BackupPolicy()
	if e != nil {
		return
	}
	original := v
	v.Bandwidth = p.Bandwidth
	run := func(s Store, minutes int) {
		if n.life.Err() != nil || n.currentVault() != original {
			return
		}
		if err := n.vaultJob(v, s, kind, time.Duration(minutes)*time.Minute); err != nil {
			slog.Error("Backup automatico fallito", "domain", s.Domain, "kind", kind, "reason", storagebox.Diagnostic(err))
		}
	}
	if kind == "registry" {
		run(Store{Domain: "@registry"}, p.Registry)
		return
	}
	run(Store{Domain: "@central"}, p.Database)
	for _, s := range n.Panel() {
		if s.Status != "unavailable" && s.Removal == "" {
			run(s, p.Database)
		}
	}
}

func (n *Network) monitorVault(v vault, initial bool) {
	if !v.Disconnected() && !v.Valid() {
		slog.Error("Configurazione backup di rete non valida")
		return
	}
	// Stagger probes even when the entire fleet starts together.
	h := fnv.New32a()
	_, _ = h.Write([]byte(v.Node))
	select {
	case <-n.life.Done():
		return
	case <-time.After(time.Duration(h.Sum32()%60) * time.Second):
	}
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-n.life.Done():
			return
		case now := <-ticker.C:
			v = n.currentVault()
			if v.Disconnected() {
				continue
			}
			ctx, cancel := context.WithTimeout(n.life, 30*time.Second)
			err := v.Probe(ctx)
			n.probeBox(ctx, v, err == nil)
			cancel()
			if err != nil {
				if n.life.Err() != nil {
					return
				}
				_, _ = n.registry.Exec(n.life, `INSERT INTO managed_backups(domain,kind,started_at,finished_at) VALUES('@repository','repository',now(),now()) ON CONFLICT(domain,kind) DO UPDATE SET finished_at=now()`)
				slog.Error("Archivio Restic non disponibile")
				continue
			}
			_, _ = n.registry.Exec(n.life, "DELETE FROM managed_backups WHERE domain='@repository' AND kind='repository'")
			run := func(s Store, kind string, d time.Duration) {
				dest := n.currentVault()
				if dest.Disconnected() {
					return
				}
				dest.Bandwidth = v.Bandwidth
				if n.life.Err() != nil {
					return
				}
				if err := n.vaultJob(dest, s, kind, d); err != nil {
					slog.Error("Backup automatico fallito", "domain", s.Domain, "kind", kind, "reason", storagebox.Diagnostic(err))
				}
			}
			p, e := n.BackupPolicy()
			if e != nil {
				slog.Error("Strategia di backup non valida")
				continue
			}
			v.Bandwidth = p.Bandwidth
			n.catalog.Store(nil)
			minute := func(m int) time.Duration { return time.Duration(m) * time.Minute }
			central := Store{Domain: "@central"}
			stores := n.Panel()
			stores = slices.DeleteFunc(stores, func(s Store) bool { return s.Status == "unavailable" || s.Removal != "" })
			var checked time.Time
			priority := func() {
				if v.Split || time.Since(checked) < time.Minute {
					return
				}
				checked = time.Now()
				run(Store{Domain: "@registry"}, "registry", minute(p.Registry))
				run(central, "database", minute(p.Database))
				for _, s := range stores {
					if n.life.Err() != nil {
						return
					}
					run(s, "database", minute(p.Database))
				}
			}
			priority()
			heavy := func(s Store, kind string, interval time.Duration) {
				priority()
				run(s, kind, interval)
			}
			if rows, e := n.backupReports(n.life); e == nil {
				orderFullBackups(stores, rows)
			}
			for _, s := range stores {
				priority()
				if (initial && n.missingFull(s.Domain)) || (p.fullWindow(now) && p.fullWindow(time.Now())) {
					run(s, "full", 23*time.Hour)
				}
			}
			if n.backupHome != "" {
				heavy(central, "node", 24*time.Hour)
			}
			heavy(central, "media", minute(p.CentralMedia))
			for _, s := range stores {
				heavy(s, "media", minute(p.Media))
			}
			if p.Rotate && (!p.fullWindow(time.Now()) || p.Window == 24) {
				heavy(central, "rotation", 23*time.Hour)
			}
		}
	}
}
