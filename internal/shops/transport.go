package shops

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var partialTransport = regexp.MustCompile(`^\.(partial|incoming)-[0-9]+$`)

func (n LocalNode) removeTransport(name string) {
	if !transferName.MatchString(name) && !partialTransport.MatchString(name) {
		return
	}
	if err := os.RemoveAll(filepath.Join(n.root, transferDir, name)); err != nil {
		slog.Error("Archivio temporaneo non rimosso", "archivio", name)
	}
}

// Called under the exclusive registry lease before any agent can be started.
func (n LocalNode) cleanTransport() {
	root := filepath.Join(n.root, transferDir)
	if !privateDir(root) {
		return
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		slog.Error("Archivi temporanei non leggibili")
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			n.removeTransport(entry.Name())
		}
	}
}

// TransferRetention only handles legacy transport snapshots. Ordinary backups
// have no hold. Require a completed matching operation and an explicit name.
func TransferRetention(ctx context.Context, dsn, root string, days int, purge string) ([]string, error) {
	if dsn == "" || days < 7 || days > 3650 || !filepath.IsAbs(root) || !privateDir(root) || purge != "" && !transferName.MatchString(purge) {
		return nil, ErrDomain
	}
	dir := filepath.Join(root, "deleted-backups")
	if _, err := os.Lstat(dir); os.IsNotExist(err) && purge == "" {
		return nil, nil
	}
	if !privateDir(dir) {
		return nil, ErrDomain
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	c, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return nil, err
	}
	defer c.Close(context.Background())
	var names []string
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() || !transferName.MatchString(name) || purge != "" && purge != name {
			continue
		}
		path := filepath.Join(dir, name)
		if !privateDir(path) {
			continue
		}
		meta := filepath.Join(path, "shop.json")
		info, e := os.Lstat(meta)
		if e != nil || !info.Mode().IsRegular() {
			continue
		}
		raw, e := os.ReadFile(meta)
		var m snapshot
		if e != nil || json.Unmarshal(raw, &m) != nil || !operationID.MatchString(m.Hold) || !identifier.MatchString(m.ID) || !strings.HasPrefix(name, m.ID+"-full-") {
			continue
		}
		if d, e := Domain(m.Domain); e != nil || d != m.Domain {
			continue
		}
		if purge != "" && !lockArchiveDomain(ctx, c, m.Domain) {
			return nil, ErrDomain
		}
		var valid bool
		if err = c.QueryRow(ctx, `SELECT EXISTS(SELECT FROM public.managed_operations WHERE operation=$1 AND shop_id=$2 AND generation=$3 AND finished_at<=now()-make_interval(days=>$4)) AND NOT EXISTS(SELECT FROM managed_shops WHERE removal=$5 OR hold=$1) AND NOT EXISTS(SELECT FROM managed_transfers WHERE id=$1 AND (step<>'done' OR cleanup_at IS NOT NULL))`, m.Hold, m.ID, m.Generation, days, name).Scan(&valid); err != nil {
			return nil, err
		}
		if !valid {
			continue
		}
		digest, e := archiveDigest(ctx, path)
		if e != nil || !strings.HasSuffix(name, "-"+digest) {
			continue
		}
		names = append(names, name)
		if purge != "" {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return names, os.RemoveAll(path)
		}
	}
	if purge != "" {
		return nil, ErrDomain
	}
	return names, nil
}

func (n *Network) monitorTransferArchives(days int) {
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		ctx, cancel := context.WithTimeout(n.life, 30*time.Minute)
		err := n.PruneTransferArchives(ctx, days)
		cancel()
		if err != nil && n.life.Err() == nil {
			slog.Warn("Pulizia archivi di trasferimento incompleta")
		}
		select {
		case <-n.life.Done():
			return
		case <-ticker.C:
		}
	}
}

// Revalidate every candidate under its domain lock, including the archive digest.
func (n *Network) PruneTransferArchives(ctx context.Context, days int) error {
	dsn := n.provision.String()
	names, err := TransferRetention(ctx, dsn, n.root, days, "")
	if err != nil {
		return err
	}
	for _, name := range names {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if _, e := TransferRetention(ctx, dsn, n.root, days, name); e != nil {
			slog.Warn("Archivio di trasferimento conservato", "archivio", name)
			err = e
			continue
		}
		slog.Info("Archivio di trasferimento eliminato", "archivio", name, "giorni", days)
	}
	return err
}
