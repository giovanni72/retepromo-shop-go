package shops

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type vault struct{ repo, passwordFile, node string }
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

func (v vault) command(ctx context.Context, dir string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "restic", append([]string{"--no-cache"}, args...)...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "RESTIC_REPOSITORY=" + v.repo, "RESTIC_PASSWORD_FILE=" + v.passwordFile}
	return cmd
}
func (v vault) valid() bool {
	info, err := os.Stat(v.passwordFile)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0077 == 0 && filepath.IsAbs(v.passwordFile) && nodeAlias.MatchString(v.node) && (filepath.IsAbs(v.repo) || strings.HasPrefix(v.repo, "sftp:"))
}

func (v vault) store(ctx context.Context, dir, domain, kind string) (string, int64, error) {
	if !v.valid() {
		return "", 0, ErrBackup
	}
	digest, err := archiveDigest(ctx, dir)
	if err != nil {
		return "", 0, err
	}
	var size int64
	if err = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if !d.IsDir() {
			i, e := d.Info()
			if e != nil {
				return e
			}
			size += i.Size()
		}
		return ctx.Err()
	}); err != nil {
		return "", 0, err
	}
	raw, err := v.command(ctx, dir, "backup", "--json", "--quiet", "--host", v.node, "--tag", domain, "--tag", kind, ".").Output()
	if err != nil {
		return "", 0, ErrBackup
	}
	var id string
	for _, line := range strings.Split(string(raw), "\n") {
		var summary struct {
			Snapshot string `json:"snapshot_id"`
		}
		if json.Unmarshal([]byte(line), &summary) == nil && digestPattern.MatchString(summary.Snapshot) {
			id = summary.Snapshot
		}
	}
	if id == "" {
		return "", 0, ErrBackup
	}
	target, err := os.MkdirTemp(filepath.Dir(dir), ".verify-")
	if err != nil {
		return id, size, err
	}
	defer os.RemoveAll(target)
	if v.command(ctx, dir, "restore", id, "--target", target, "--verify").Run() != nil {
		return id, size, ErrBackup
	}
	restored, err := archiveDigest(ctx, target)
	if err != nil || restored != digest {
		return id, size, ErrBackup
	}
	return id, size, nil
}

func (n *Network) prepareCopy(ctx context.Context, s Store, kind, dir string) error {
	if kind == "registry" {
		_, err := databaseCopy(ctx, n.provision.String(), dir, true)
		return err
	}
	n.management.RLock()
	defer n.management.RUnlock()
	defer n.lockDomain(s.Domain)()
	live, conn, err := n.managed(ctx, s.Domain, s.Reference)
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())
	if live.Generation != s.Generation || live.Removal != "" || !n.diskReady() {
		return ErrDomain
	}
	if kind == "database" {
		_, err = BackupDatabase(ctx, n.environment(live).String("DATABASE_URL"), dir)
		return err
	}
	if kind != "full" {
		return ErrDomain
	}
	if stopped, e := n.stopStore(ctx, s.Domain); e != nil {
		return e
	} else if !stopped {
		return ErrDomain
	}
	_, err = n.writeArchiveAt(ctx, live, "full", nil, dir)
	// Keep shipping a valid snapshot even if reopening needs a retry.
	_ = n.resume(live)
	return err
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
	dir, err := os.MkdirTemp(n.root, ".vault-")
	var id string
	var size int64
	if err == nil {
		defer os.RemoveAll(dir)
		if err = n.prepareCopy(ctx, s, kind, dir); err == nil {
			id, size, err = v.store(ctx, dir, s.Domain, kind)
		}
	}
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
	if !v.valid() {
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
			err := v.command(ctx, n.root, "cat", "config").Run()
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
