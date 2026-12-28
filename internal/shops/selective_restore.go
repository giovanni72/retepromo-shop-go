package shops

import (
	"archive/tar"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"

	"app/internal/deploymentdb"
	"app/internal/diskatomic"
	"app/internal/storagebox"
	"github.com/jackc/pgx/v5"
)

var selection = regexp.MustCompile(`^(database|media):([a-f0-9]{64})$`)
var recoveryName = regexp.MustCompile(`^/rp_recovery_[a-z0-9_]{1,48}$`)
var errTarget = errors.New("destinazione di recupero isolata assente o non disponibile")

func (n *Network) recoverSelection(ctx context.Context, b ManualBackup, actor int64) error {
	pair := selection.FindStringSubmatch(b.Archive)
	if pair == nil {
		return ErrBackup
	}
	kind, id := pair[1], pair[2]
	v := n.destination().For(kind)
	lock, e := v.Acquire(ctx)
	if e != nil {
		return e
	}
	defer lock.Close()
	storagebox.Progress(ctx, "Controllo punto di recupero")
	var scope string
	e = n.registry.QueryRow(ctx, `SELECT CASE WHEN b.domain='@central' THEN b.domain ELSE s.id END
 FROM managed_backups b LEFT JOIN managed_shops s ON s.domain=b.domain AND s.node_id='local' AND s.removal=''
 WHERE b.domain=$1 AND b.kind=$2 AND b.snapshot=$3 AND b.verified_at IS NOT NULL`, b.Domain, kind, id).Scan(&scope)
	if e != nil || scope == "" {
		return ErrBackup
	}
	source := storagebox.Database
	if kind == "media" {
		source = storagebox.Media
	}
	if e = verifySelection(ctx, lock, id, scope, kind, source); e != nil {
		return e
	}
	if kind == "database" {
		storagebox.Progress(ctx, "Recupero database isolato")
		e = n.recoverDatabase(ctx, lock, id)
	} else {
		storagebox.Progress(ctx, "Recupero media sul volume esterno")
		if !separateVolume(n.recoveryRoot, n.root) {
			return errTarget
		}
		e = recoverMedia(ctx, lock, id, n.recoveryRoot)
	}
	if e == nil {
		n.Record(b.Domain, actor, "Ripristino isolato", b.Archive)
	}
	return e
}

func verifySelection(ctx context.Context, v *storagebox.Access, id, scope, kind, source string) error {
	var points []struct {
		ID, Hostname string
		Tags         []string
	}
	raw, e := v.Command(ctx, "snapshots", "--json", id).Output()
	if e != nil || json.Unmarshal(raw, &points) != nil || len(points) != 1 || points[0].ID != id || points[0].Hostname != v.Node || slices.Contains(points[0].Tags, "pending") {
		return ErrBackup
	}
	for _, tag := range []string{"rp-v1", "verified", scope, kind} {
		if !slices.Contains(points[0].Tags, tag) {
			return ErrBackup
		}
	}
	return v.Read(ctx, id, source, func(r io.Reader) error { return storagebox.Verify(ctx, source, r) })
}

func (n *Network) recoverDatabase(ctx context.Context, v *storagebox.Access, id string) error {
	addr, e := deploymentdb.Address(n.recoveryDSN, "rp-isolated")
	if e != nil || !recoveryName.MatchString(addr.Path) {
		return errTarget
	}
	central, e := deploymentdb.Address(n.centralDSN, "rp-central")
	if e != nil || addr.Host == central.Host || (n.provision != nil && addr.Host == n.provision.Host) {
		return errTarget
	}
	db, e := pgx.Connect(ctx, addr.String())
	if e != nil {
		return errTarget
	}
	defer db.Close(context.Background())
	var restricted bool
	if db.QueryRow(ctx, "SELECT NOT (rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication) FROM pg_roles WHERE rolname=current_user").Scan(&restricted) != nil || !restricted || deploymentdb.CheckOffline(ctx, db) != nil || deploymentdb.CheckEmpty(ctx, db) != nil {
		return errTarget
	}
	return v.Read(ctx, id, storagebox.Database, func(r io.Reader) error {
		return deploymentdb.PostgresCommand(ctx, addr, r, nil, "pg_restore", "--dbname="+addr.Path[1:], "--single-transaction", "--exit-on-error", "--no-owner", "--no-privileges", "--no-password")
	})
}

func separateVolume(dir, root string) bool {
	if !filepath.IsAbs(dir) || dir == "/" || filepath.Clean(dir) != dir {
		return false
	}
	resolved, e := filepath.EvalSymlinks(dir)
	if e != nil || resolved != dir {
		return false
	}
	dest, e := os.Stat(dir)
	if e != nil || !dest.IsDir() || dest.Mode().Perm()&0077 != 0 {
		return false
	}
	for _, path := range []string{root, filepath.Dir(dir)} {
		info, e := os.Stat(path)
		if e != nil || dest.Sys().(*syscall.Stat_t).Dev == info.Sys().(*syscall.Stat_t).Dev {
			return false
		}
	}
	return true
}

func recoverMedia(ctx context.Context, v *storagebox.Access, id, dir string) error {
	stage, e := os.MkdirTemp(dir, ".partial-")
	if e != nil {
		return errTarget
	}
	defer os.RemoveAll(stage)
	root, e := os.OpenRoot(stage)
	if e != nil {
		return e
	}
	defer root.Close()
	e = v.Read(ctx, id, storagebox.Media, func(r io.Reader) error {
		t := tar.NewReader(r)
		for {
			h, e := t.Next()
			if e == io.EOF {
				_, e = io.Copy(io.Discard, r)
				return e
			}
			if e != nil || (!strings.HasPrefix(h.Name, "media/") && !strings.HasPrefix(h.Name, "shared-catalog/")) {
				return ErrBackup
			}
			if e = storagebox.Extract(root, h, t); e != nil {
				return e
			}
		}
	})
	if e != nil {
		return e
	}
	return diskatomic.RenameNew(stage, filepath.Join(dir, id))
}
