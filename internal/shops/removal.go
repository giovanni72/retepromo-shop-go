package shops

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"

	"app/internal/diskatomic"
)

var ErrDamagedArchive = errors.New("backup mancante o modificato")
var ErrPending = errors.New("eliminazione da completare")
var ErrBackup = errors.New("backup non completato")

func (n *Network) Remove(ctx context.Context, domain, reference, mode string) (string, error) {
	n.management.RLock()
	defer n.management.RUnlock()
	defer n.lockDomain(domain)()
	s, conn, err := n.managed(ctx, domain, reference)
	if err != nil {
		return "", err
	}
	defer conn.Close(context.Background())
	if n.FleetEnabled() {
		var unsafe bool
		if !lockArchiveDomain(ctx, conn, domain) || conn.QueryRow(ctx, `SELECT EXISTS(SELECT FROM public.managed_transfers WHERE domain=$1 AND step<>'done') OR EXISTS(SELECT FROM public.managed_placements WHERE domain=$1 AND node_id<>'local')`, domain).Scan(&unsafe) != nil || unsafe || !n.gateway.Assigned(domain, "") && !n.gateway.Assigned(domain, "local") {
			return "", ErrDomain
		}
	}
	if s.Removal != "" && mode != "resume" || s.Removal == "" && mode != "none" && mode != "database" && mode != "full" {
		return "", ErrDomain
	}
	dir := filepath.Join(n.root, s.ID)
	info, err := os.Lstat(dir)
	if err != nil && !os.IsNotExist(err) || err == nil && !info.IsDir() {
		return "", ErrDomain
	}
	var safe bool
	err = conn.QueryRow(ctx, `SELECT current_database()<>$1 AND NOT EXISTS(SELECT FROM pg_database WHERE datname=$1 AND pg_get_userbyid(datdba)<>$1)
 AND NOT EXISTS(SELECT FROM pg_roles WHERE rolname=$1 AND (rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication))`, s.ID).Scan(&safe)
	if err != nil || !safe {
		return "", ErrDomain
	}
	if s.Removal != "" && s.Removal != "none" && s.Removal != "purge" {
		if filepath.Base(s.Removal) != s.Removal || !strings.HasPrefix(s.Removal, s.ID+"-") {
			return "", ErrPending
		}
		if remoteName.MatchString(s.Removal) {
			if n.verifyRemote(ctx, s.Removal) != nil {
				return "", ErrDamagedArchive
			}
		} else {
			digest, e := archiveDigest(ctx, filepath.Join(n.root, "deleted-backups", s.Removal))
			if e != nil || !strings.HasSuffix(s.Removal, "-"+digest) {
				return "", ErrDamagedArchive
			}
		}
	}
	if s.Removal == "" {
		original := s
		live, drainErr := n.stopStore(ctx, domain)
		if drainErr != nil {
			return "", drainErr
		}
		s.Removal = "purge"
		if mode != "none" {
			s.Removal, err = n.eventBackup(ctx, s, mode, "pre-delete-"+mode)
			if err != nil {
				if live {
					n.resume(original)
				}
				return "", ErrBackup
			}
		}
		// From this point on the shop must stay offline, including across restarts.
		commit, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer cancel()
		tag, e := conn.Exec(commit, "UPDATE public.managed_shops SET removal=$1 WHERE id=$2 AND domain=$3 AND removal=''", s.Removal, s.ID, domain)
		if e != nil || tag.RowsAffected() != 1 {
			// Do not reopen on an ambiguous commit. Reconcile against the registry first.
			var recorded string
			if conn.QueryRow(commit, "SELECT removal FROM public.managed_shops WHERE id=$1", s.ID).Scan(&recorded) == nil {
				if recorded == "" && live {
					n.resume(original)
				}
				if recorded != "" {
					s.Removal = recorded
					n.publish(s, nil)
					return "", ErrPending
				}
			}
			return "", ErrDomain
		}
		n.publish(s, nil)
	}
	if n.FleetEnabled() {
		// Keep the remaining gateway work discoverable even for pre-fleet shops.
		if _, err = conn.Exec(ctx, "INSERT INTO managed_placements(domain,node_id) VALUES($1,'local') ON CONFLICT(domain) DO NOTHING", domain); err != nil {
			return "", ErrPending
		}
	}
	if s.Removal == "purge" {
		if err = n.eraseShopCopies(ctx, conn, s); err != nil {
			return "", ErrPending
		}
	}
	if err = finishRemoval(ctx, conn, s, dir); err != nil {
		return "", ErrPending
	}
	n.mu.Lock()
	delete(n.stores, domain)
	delete(n.retries, domain)
	n.mu.Unlock()
	if n.FleetEnabled() && n.releasePlacement(ctx, conn, domain, "local") != nil {
		return "", ErrPlacement
	}
	if s.Removal == "none" || s.Removal == "purge" {
		return "", nil
	}
	if remoteName.MatchString(s.Removal) {
		return "storage-box/" + s.Removal, nil
	}
	return "deleted-backups/" + s.Removal, nil
}

func finishRemoval(ctx context.Context, conn *pgx.Conn, s Store, dir string) error {
	id := pgx.Identifier{s.ID}.Sanitize()
	for _, q := range []string{"DROP DATABASE IF EXISTS " + id, "DROP ROLE IF EXISTS " + id} {
		if _, err := conn.Exec(ctx, q); err != nil {
			return err
		}
	}
	if err := removeShopFiles(dir, s.Removal != "purge"); err != nil {
		return err
	}
	tag, err := conn.Exec(ctx, "DELETE FROM public.managed_shops WHERE id=$1 AND domain=$2 AND removal=$3", s.ID, s.Domain, s.Removal)
	if err != nil || tag.RowsAffected() != 1 {
		return ErrPending
	}
	return nil
}

func removeShopFiles(dir string, keepMigrationBackups bool) error {
	info, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() || !identifier.MatchString(filepath.Base(dir)) {
		return ErrDomain
	}
	if !keepMigrationBackups {
		return os.RemoveAll(dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	keepBackups := false
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		if entry.Name() == "backups" && entry.IsDir() {
			// Migration archives survive deletion. Only remove an empty directory.
			if err := os.Remove(path); errors.Is(err, syscall.ENOTEMPTY) {
				keepBackups = true
			} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			continue
		}
		if err := os.RemoveAll(path); err != nil {
			return err
		}
	}
	if keepBackups {
		return nil
	}
	return os.Remove(dir)
}

func (n *Network) archive(ctx context.Context, s Store, mode string) (string, error) {
	return n.writeArchive(ctx, s, mode, nil)
}
func (n *Network) writeArchive(ctx context.Context, s Store, mode string, transport *Network) (string, error) {
	if !n.diskReady() {
		return "", ErrCapacity
	}
	return n.writeArchiveAt(ctx, s, mode, transport, filepath.Join(n.root, "deleted-backups"))
}
func (n *Network) writeArchiveAt(ctx context.Context, s Store, mode string, transport *Network, root string) (string, error) {
	if err := os.Mkdir(root, 0700); err != nil && !os.IsExist(err) {
		return "", err
	}
	if info, err := os.Lstat(root); err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return "", ErrBackup
	}
	tmp, err := os.MkdirTemp(root, ".partial-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	dsn := n.environment(s).String("DATABASE_URL")
	dump, err := BackupDatabase(ctx, dsn, tmp)
	if err != nil {
		return "", err
	}
	if mode == "full" {
		if err = n.copyStorage(ctx, s, dsn, tmp); err != nil {
			return "", err
		}
		data, err := n.snapshotMetadata(ctx, s, dump, transport)
		if err != nil {
			return "", err
		}
		meta, err := os.OpenFile(filepath.Join(tmp, "shop.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return "", err
		}
		defer meta.Close()
		if _, err = meta.Write(data); err != nil {
			return "", err
		}
		if err = meta.Sync(); err != nil {
			return "", err
		}
	}
	if err = diskatomic.SyncTreeDirectories(tmp); err != nil {
		return "", err
	}
	digest, err := archiveDigest(ctx, tmp)
	if err != nil {
		return "", err
	}
	name := s.ID + "-" + mode + "-" + filepath.Base(tmp)[len(".partial-"):] + "-" + digest
	if mode == "full" {
		if transport == nil {
			transport = n
		}
		name = s.ID + "-full-" + transport.signature(s.ID, digest) + "-" + digest
	}
	if err = diskatomic.RenameNew(tmp, filepath.Join(root, name)); err != nil {
		return "", err
	}
	return name, diskatomic.SyncDir(root)
}

var digestPattern = regexp.MustCompile("^[0-9a-f]{64}$")

func (n *Network) copyStorage(ctx context.Context, s Store, dsn, tmp string) error {
	if err := copyTree(ctx, filepath.Join(n.root, s.ID, "media"), filepath.Join(tmp, "media")); err != nil {
		return err
	}
	return n.sharedPaths(ctx, dsn, func(path string) error { return copyTree(ctx, filepath.Join(n.root, path), filepath.Join(tmp, path)) })
}
func (n *Network) sharedPaths(ctx context.Context, dsn string, visit func(string) error) error {
	db, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer db.Close(context.Background())
	var grants, links bool
	if err = db.QueryRow(ctx, "SELECT to_regclass('public.catalog_image_grants') IS NOT NULL,to_regclass('public.catalog_central_links') IS NOT NULL").Scan(&grants, &links); err != nil || !links && !grants {
		return err
	}
	if !grants {
		return ErrBackup
	}
	rows, err := db.Query(ctx, "SELECT DISTINCT digest FROM public.catalog_image_grants")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var hash string
		if err = rows.Scan(&hash); err != nil || !digestPattern.MatchString(hash) {
			return ErrBackup
		}
		path := filepath.Join("shared-catalog", "v1", hash[:2], hash)
		if info, e := os.Lstat(filepath.Join(n.root, path, "original")); e != nil || !info.Mode().IsRegular() {
			return ErrBackup
		}
		if err = visit(path); err != nil {
			return err
		}
	}
	return rows.Err()
}

func copyTree(ctx context.Context, src, dst string) error {
	source, err := os.OpenRoot(src)
	if err != nil {
		return err
	}
	defer source.Close()
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0700)
		}
		if !d.Type().IsRegular() || rel == "." {
			return ErrBackup
		}
		in, err := source.Open(rel)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		defer out.Close()
		if _, err = io.Copy(out, in); err != nil {
			return err
		}
		return out.Sync()
	})
}

// Bind the pending operation to this exact backup, even across a process restart.
func archiveDigest(ctx context.Context, dir string) (string, error) {
	sum := sha256.New()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		io.WriteString(sum, rel+"\x00")
		if d.IsDir() {
			sum.Write([]byte{0})
			return nil
		}
		if !d.Type().IsRegular() {
			return ErrBackup
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		h := sha256.New()
		if _, err = io.Copy(h, f); err != nil {
			return err
		}
		digest := h.Sum(nil)
		if strings.HasPrefix(filepath.ToSlash(rel), "shared-catalog/v1/") && d.Name() == "original" && hex.EncodeToString(digest) != filepath.Base(filepath.Dir(path)) {
			return ErrBackup
		}
		sum.Write([]byte{1})
		sum.Write(digest)
		return nil
	})
	return hex.EncodeToString(sum.Sum(nil)), err
}

func (n *Network) snapshotMetadata(ctx context.Context, s Store, dump string, transport *Network) ([]byte, error) {
	versions, err := n.packages(s.Modules)
	if err != nil {
		return nil, err
	}
	if transport != nil {
		if err := n.rewrap(&s, transport, true); err != nil {
			return nil, err
		}
	}
	history, err := n.contractRecords(ctx, s.ID)
	if err != nil {
		return nil, err
	}
	var binding AISettings
	if err = n.registry.QueryRow(ctx, "SELECT ai_model,ai_version,ai_policy FROM public.managed_shops WHERE id=$1 AND domain=$2", s.ID, s.Domain).Scan(&binding.Model, &binding.Version, &binding.Policy); err != nil {
		return nil, err
	}
	data, err := json.MarshalIndent(snapshot{AI: binding, SSRMode: s.SSRMode, History: history, Revision: s.Revision, Hold: s.hold, Generation: s.Generation, Contract: s.Contract, CreatedAt: s.CreatedAt, DeliveredAt: s.DeliveredAt, Storefront: s.Storefront, ID: s.ID, Domain: s.Domain, Name: s.Name, Email: s.Email, Modules: s.Modules, Owner: s.AssistedOwnerID, Release: n.release, Database: dump, Stripe: s.stripe, PayPal: s.paypal, Previous: s.previousKeys, Initial: s.assistedSecret, Packages: versions, Schema: s.Database.Applied}, "", "  ")
	if err != nil {
		return nil, err
	}
	return data, nil
}
