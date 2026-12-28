package shops

import (
	"app/database/migrations"
	"app/internal/deploymentdb"
	"app/internal/diskatomic"
	"app/internal/shopmodules"
	"app/internal/storagebox"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type snapshot struct {
	point                     string
	metadata                  []byte
	AI                        AISettings       `json:"ai,omitempty"`
	History                   []ContractRecord `json:",omitempty"`
	Hold                      string
	Generation                int64
	Revision                  int64
	Contract                  Contract
	CreatedAt                 time.Time
	DeliveredAt               *time.Time
	SSRMode                   string            `json:"ssrMode"`
	Storefront                string            `json:"storefront"`
	ID                        string            `json:"id"`
	Domain                    string            `json:"domain"`
	Name                      string            `json:"name"`
	Email                     string            `json:"email"`
	Owner                     int64             `json:"assisted_owner_id"`
	Modules                   []string          `json:"modules"`
	Packages                  map[string]string `json:"packages"`
	Release                   string            `json:"release"`
	Schema                    int               `json:"schema"`
	Database                  string            `json:"database"`
	PayPal                    []byte            `json:",omitempty"`
	Stripe, Initial, Previous []byte
	dir                       string
}

func (n *Network) packages(ids []string) (map[string]string, error) {
	result := map[string]string{}
	if len(ids) == 0 {
		return result, nil
	}
	entries, err := shopmodules.Load(n.moduleRoot)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		for _, e := range entries {
			if id == e.ID {
				result[id] = e.Version + "@" + e.Digest
			}
		}
	}
	return result, nil
}
func (n *Network) signature(id, digest string) string {
	mac := hmac.New(sha256.New, n.secret(id, "tenant-backup-v1"))
	mac.Write([]byte(digest))
	return hex.EncodeToString(mac.Sum(nil))
}
func (n *Network) Snapshot(ctx context.Context, domain, ref string, actor int64) (string, error) {
	n.management.RLock()
	defer n.management.RUnlock()
	defer n.lockDomain(domain)()
	s, conn, err := n.managed(ctx, domain, ref)
	if err != nil {
		return "", err
	}
	defer conn.Close(context.Background())
	if s.Removal != "" {
		return "", ErrDomain
	}
	if v := n.destination(); v.URL != "" {
		id, _, err := n.streamShop(ctx, v, s, "manual", storagebox.Bundle, true)
		if err != nil {
			return "", err
		}
		name := n.remoteReference(s.ID, "full", id)
		n.Record(domain, actor, "Backup completo", name)
		return name, nil
	}
	if stopped, e := n.stopStore(ctx, domain); e != nil {
		return "", e
	} else if !stopped {
		return "", ErrDomain
	}
	name, err := n.eventBackup(ctx, s, "full", "manual")
	restartErr := n.resume(s)
	if err == nil {
		n.Record(domain, actor, "Backup completo", name)
	}
	if err == nil && restartErr != nil {
		return name, ErrRestart
	}
	return name, err
}
func (n *Network) Restore(ctx context.Context, domain, name string, actor int64) error {
	return n.restoreFrom(ctx, domain, name, actor, n, "")
}
func (n *Network) restoreFrom(ctx context.Context, domain, name string, actor int64, signer *Network, op string) error {
	parts := strings.Split(name, "-")
	var dir, point string
	var raw []byte
	var err error
	if op == "" && remoteName.MatchString(name) {
		_, mode, id, e := n.parseRemote(name)
		if e != nil || mode != "full" {
			return ErrDamagedArchive
		}
		point = id
		raw, err = n.remoteMetadata(ctx, id)
	} else {
		if len(parts) != 4 || !identifier.MatchString(parts[0]) || parts[1] != "full" || !digestPattern.MatchString(parts[3]) || !hmac.Equal([]byte(parts[2]), []byte(signer.signature(parts[0], parts[3]))) {
			return ErrDamagedArchive
		}
		root := "deleted-backups"
		if op != "" {
			root = transferDir
		}
		dir = filepath.Join(n.root, root, name)
		digest, err := archiveDigest(ctx, dir)
		if err != nil || digest != parts[3] {
			return ErrDamagedArchive
		}
		raw, err = os.ReadFile(filepath.Join(dir, "shop.json"))
	}
	var m snapshot
	if err != nil || json.Unmarshal(raw, &m) != nil || m.Domain != domain || m.ID != parts[0] || m.Schema > len(migrations.All) || !strings.HasSuffix(m.Database, ".dump") || filepath.Base(m.Database) != m.Database {
		return ErrDamagedArchive
	}
	versions, err := n.packages(m.Modules)
	if err != nil || len(versions) != len(m.Modules) || !maps.Equal(m.Packages, versions) {
		return ErrBackup
	}
	if m.Hold != op {
		return ErrDamagedArchive
	}
	if op != "" {
		if m.Generation < 1 || m.Release != n.release || actor < 1 {
			return ErrBackup
		}
		s := Store{ID: m.ID, stripe: m.Stripe, paypal: m.PayPal, assistedSecret: m.Initial, previousKeys: m.Previous}
		if err = signer.rewrap(&s, n, false); err != nil {
			return err
		}
		m.PayPal = s.paypal
		m.Stripe, m.Initial, m.Previous = s.stripe, s.assistedSecret, s.previousKeys
	}
	m.dir = dir
	m.point = point
	m.metadata = raw
	key := rand.Text()
	if err = n.reserve(domain, actor, key); err != nil {
		return err
	}
	defer func() { n.mu.Lock(); delete(n.provisions, key); n.mu.Unlock() }()
	select {
	case n.openings <- struct{}{}:
		defer func() { <-n.openings }()
	case <-ctx.Done():
		return ctx.Err()
	}
	_, _, err = n.Local().provisionShop(ctx, Store{SSRMode: m.SSRMode, Storefront: m.Storefront, Domain: domain, Name: m.Name, Email: m.Email, Modules: m.Modules}, nil, "", &m)
	if err == nil {
		n.Record(domain, actor, "Negozio ripristinato", name)
	}
	return err
}
func (n *Network) loadSnapshot(ctx context.Context, s Store, m *snapshot) error {
	if m.point != "" {
		return n.loadRemote(ctx, s, m)
	}
	if err := copyTree(ctx, filepath.Join(m.dir, "media"), filepath.Join(n.root, s.ID, "media")); err != nil {
		return err
	}
	images, err := filepath.Glob(filepath.Join(m.dir, "shared-catalog", "v1", "*", "*"))
	if err != nil {
		return err
	}
	for _, src := range images {
		hash := filepath.Base(src)
		if !digestPattern.MatchString(hash) {
			return ErrBackup
		}
		dst := filepath.Join(n.root, "shared-catalog", "v1", hash[:2], hash)
		if _, err := os.Lstat(dst); os.IsNotExist(err) {
			if err = os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
				return err
			}
			stage, e := os.MkdirTemp(filepath.Dir(dst), ".restore-")
			if e != nil {
				return e
			}
			defer os.RemoveAll(stage)
			if copyTree(ctx, src, stage) != nil || diskatomic.RenameNew(stage, dst) != nil {
				return ErrBackup
			}
		}
		original, e := os.ReadFile(filepath.Join(dst, "original"))
		sum := sha256.Sum256(original)
		if e != nil || hex.EncodeToString(sum[:]) != hash {
			return ErrBackup
		}
	}
	file, err := os.Open(filepath.Join(m.dir, m.Database))
	if err != nil {
		return err
	}
	defer file.Close()
	return n.restoreDatabase(ctx, s, file)
}
func (n *Network) restoreDatabase(ctx context.Context, s Store, file io.Reader) error {
	dsn := n.environment(s).String("DATABASE_URL")
	address, err := deploymentdb.Address(dsn, "tenant-restore")
	if err != nil {
		return err
	}
	if err = deploymentdb.PostgresCommand(ctx, address, file, nil, "pg_restore", "--dbname="+s.ID, "--no-owner", "--no-acl", "--no-password", "--single-transaction", "--exit-on-error"); err != nil {
		return err
	}
	db, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer db.Close(context.Background())
	_, err = db.Exec(ctx, `TRUNCATE sessions,shop_sessions,cache,shop_cache,cache_locks,shop_cache_locks,admin_assisted_resets;
 UPDATE users SET remember_token=NULL;UPDATE customers SET remember_token=NULL`)
	return err
}
