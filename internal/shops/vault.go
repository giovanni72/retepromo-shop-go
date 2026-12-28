package shops

import (
	"app/internal/storagebox"
	"archive/tar"
	"cmp"
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"sync"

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

func (n *Network) streamShop(ctx context.Context, v vault, s Store, kind, name string, done func()) (string, int64, error) {
	dsn := n.environment(s).String("DATABASE_URL")
	return v.Save(ctx, s.ID, kind, name, func(w io.Writer) error {
		if done != nil {
			defer done()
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
			add := func(path string) error {
				return storagebox.AddTree(ctx, t, filepath.Join(n.root, path), filepath.ToSlash(path))
			}
			if e := storagebox.AddTree(ctx, t, filepath.Join(n.root, s.ID, "media"), "media"); e != nil {
				return e
			}
			if e := n.sharedPaths(ctx, dsn, add); e != nil {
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
	if kind == "registry" {
		return v.Save(ctx, s.Domain, kind, storagebox.Database, func(w io.Writer) error { return storagebox.Dump(ctx, n.provision.String(), true, w) })
	}
	n.management.RLock()
	defer n.management.RUnlock()
	defer n.lockDomain(s.Domain)()
	live, conn, err := n.managed(ctx, s.Domain, s.Reference)
	if err != nil {
		return "", 0, err
	}
	defer conn.Close(context.Background())
	if live.Generation != s.Generation || live.Removal != "" || live.hold != "" {
		return "", 0, ErrDomain
	}
	if kind == "database" {
		return n.streamShop(ctx, v, live, kind, storagebox.Database, nil)
	}
	if kind == "media" {
		return n.streamShop(ctx, v, live, kind, storagebox.Media, nil)
	}
	if kind != "full" {
		return "", 0, ErrDomain
	}
	if stopped, e := n.stopStore(ctx, s.Domain); e != nil {
		return "", 0, e
	} else if !stopped {
		return "", 0, ErrDomain
	}
	resume := sync.OnceFunc(func() {
		if n.resume(live) != nil {
			slog.Error("Riavvio dopo backup fallito", "domain", s.Domain)
		}
	})
	defer resume()
	return n.streamShop(ctx, v, live, kind, storagebox.Bundle, resume)
}
func (n *Network) vaultJob(v vault, s Store, kind string, interval time.Duration) error {
	ctx, cancel := context.WithTimeout(n.life, 2*time.Hour)
	defer cancel()
	var started time.Time
	err := n.registry.QueryRow(ctx, `INSERT INTO managed_backups(domain,kind,started_at)
 SELECT $1,$2,now() WHERE $2='registry' OR EXISTS(SELECT FROM managed_shops WHERE domain=$1 AND id=$4 AND assignment_generation=$5 AND hold='' AND removal='')
 ON CONFLICT(domain,kind) DO UPDATE SET started_at=now(),finished_at=NULL
 WHERE managed_backups.started_at<now()-$3*interval '1 second'
 OR (managed_backups.finished_at IS NOT NULL AND managed_backups.finished_at<now()-interval '15 minutes'
 AND (managed_backups.verified_at IS NULL OR managed_backups.verified_at<managed_backups.started_at)) RETURNING started_at`, s.Domain, kind, interval.Seconds(), s.ID, s.Generation).Scan(&started)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	id, size, err := n.prepareCopy(ctx, v, s, kind)
	action := "Backup verificato"
	if err != nil {
		action = "Backup non verificato"
	}
	tag, e := n.registry.Exec(ctx, `UPDATE managed_backups SET finished_at=now(),verified_at=CASE WHEN $3 THEN now() ELSE verified_at END,bytes=CASE WHEN $3 THEN $4 ELSE bytes END,snapshot=CASE WHEN $3 THEN $5 ELSE snapshot END WHERE domain=$1 AND kind=$2 AND started_at=$6`, s.Domain, kind, err == nil, size, id, started)
	if e == nil && tag.RowsAffected() == 1 {
		n.Record(s.Domain, 0, action, kind+" · "+id)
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
	err := n.registry.QueryRow(ctx, "SELECT NOT EXISTS(SELECT FROM managed_backups WHERE domain=$1 AND kind='full')", domain).Scan(&missing)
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
func (n *Network) monitorVault(v vault, initial bool) {
	if !v.Valid() {
		slog.Error("Configurazione backup di rete non valida")
		return
	}
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-n.life.Done():
			return
		case now := <-ticker.C:
			ctx, cancel := context.WithTimeout(n.life, 30*time.Second)
			err := v.Command(ctx, "cat", "config").Run()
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
				if n.vaultJob(v, s, kind, d) != nil {
					slog.Error("Backup automatico fallito", "domain", s.Domain, "kind", kind)
				}
			}
			run(Store{Domain: "@registry"}, "registry", time.Hour)
			stores := n.Panel()
			if now.UTC().Hour() == 2 {
				rows, err := n.backupReports(n.life)
				if err == nil {
					orderFullBackups(stores, rows)
				} else {
					slog.Error("Priorità dei backup non disponibile")
				}
			}
			for _, s := range stores {
				if s.Status == "unavailable" || s.Removal != "" {
					continue
				}
				run(s, "database", 6*time.Hour)
				if initial && n.missingFull(s.Domain) || now.UTC().Hour() == 2 && time.Now().UTC().Hour() == 2 {
					run(s, "full", 23*time.Hour)
				}
			}
		}
	}
}
