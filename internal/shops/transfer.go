package shops

import (
	"app/internal/diskatomic"
	"context"
	"crypto/rand"
	"github.com/jackc/pgx/v5"
	"os"
	"path/filepath"
	"regexp"
)

// Pass this ticket only over the authenticated management channel, never in the archive.
type Ticket struct {
	Domain, Operation, Archive, Transport string
}

var operationID = regexp.MustCompile("^[a-zA-Z0-9_-]{16,128}$")

func (n LocalNode) Export(ctx context.Context, domain, op string) (Ticket, error) {
	n.management.RLock()
	defer n.management.RUnlock()
	defer n.lockDomain(domain)()
	n.mu.RLock()
	s := n.stores[domain]
	active := n.sites[domain] != nil
	n.mu.RUnlock()
	if !operationID.MatchString(op) || s.hold != op || active {
		return Ticket{}, ErrDomain
	}
	key := rand.Text()
	if !n.diskReady() {
		return Ticket{}, ErrCapacity
	}
	if n.currentVault().URL != "" {
		ref, e := n.eventBackup(ctx, s, "full", "pre-transfer")
		if e != nil {
			return Ticket{}, e
		}
		n.Record(domain, 0, "Backup prima del trasferimento", ref)
	}
	name, err := n.writeArchiveAt(ctx, s, "full", &Network{key: key}, filepath.Join(n.root, transferDir))
	if err != nil {
		return Ticket{}, err
	}
	return Ticket{domain, op, name, key}, nil
}

func (n LocalNode) Stage(ctx context.Context, t Ticket, actor int64) error {
	if !operationID.MatchString(t.Operation) || len(t.Transport) < 26 {
		return ErrDomain
	}
	return n.restoreFrom(ctx, t.Domain, t.Archive, actor, &Network{key: t.Transport}, t.Operation)
}

const transferDir = ".move-archives"

var transferName = regexp.MustCompile("^shop_[0-9a-f]{24}-full-[0-9a-f]{64}-[0-9a-f]{64}$")

func (n LocalNode) ArchiveDir(name string) (string, error) {
	if !transferName.MatchString(name) {
		return "", ErrBackup
	}
	return filepath.Join(n.root, transferDir, name), nil
}

// Seal permanently excludes this local copy before enabling writes elsewhere.
func (n LocalNode) Seal(ctx context.Context, domain, op string) error {
	n.management.RLock()
	defer n.management.RUnlock()
	defer n.lockDomain(domain)()
	n.mu.RLock()
	s := n.stores[domain]
	active := n.sites[domain] != nil
	n.mu.RUnlock()
	if s.hold != op || active || !operationID.MatchString(op) {
		return ErrDomain
	}
	conn, err := pgx.Connect(ctx, n.provision.String())
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())
	if blockedOperation(ctx, conn, op) {
		return ErrDomain
	}
	tag, err := conn.Exec(ctx, `UPDATE public.managed_operations SET sealed=true WHERE operation=$1 AND shop_id=$2 AND generation=$3 AND finished_at IS NULL`, op, s.ID, s.Generation)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrDomain
	}
	return nil
}

// Retain the old physical copy under a non-routable name. Only a sealed source
// may be detached. A retry can finish after a rename or a lost commit response.
func (n LocalNode) retain(ctx context.Context, domain, op string) error {
	if !operationID.MatchString(op) {
		return ErrDomain
	}
	n.management.RLock()
	defer n.management.RUnlock()
	defer n.lockDomain(domain)()
	n.mu.RLock()
	s, known := n.stores[domain]
	active := n.sites[domain] != nil
	n.mu.RUnlock()
	if active || known && (s.hold != op || !identifier.MatchString(s.ID)) {
		return ErrDomain
	}
	saved := "retained_" + provisionKey(op)[:32]
	conn, e := pgx.Connect(ctx, n.provision.String())
	if e != nil {
		return e
	}
	defer conn.Close(context.Background())
	e = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		var done bool
		if err := tx.QueryRow(ctx, `SELECT finished_at IS NOT NULL FROM public.managed_operations WHERE operation=$1 AND sealed FOR UPDATE`, op).Scan(&done); err != nil {
			return err
		}
		if done {
			return nil
		}
		if !known {
			return ErrDomain
		}
		tag, err := tx.Exec(ctx, `INSERT INTO public.managed_retained(operation,resource,record) SELECT $1,$2,to_jsonb(s) FROM public.managed_shops s WHERE hold=$1 AND id=$3 AND domain=$4`, op, saved, s.ID, domain)
		if err != nil || tag.RowsAffected() != 1 {
			return ErrDomain
		}
		id := pgx.Identifier{s.ID}.Sanitize()
		name := pgx.Identifier{saved}.Sanitize()
		for _, sql := range []string{"ALTER ROLE " + id + " NOLOGIN", "ALTER DATABASE " + id + " RENAME TO " + name, "ALTER ROLE " + id + " RENAME TO " + name} {
			if _, err = tx.Exec(ctx, sql); err != nil {
				return err
			}
		}
		old, dst := filepath.Join(n.root, s.ID), filepath.Join(n.root, saved)
		if privateDir(old) {
			if err = diskatomic.RenameNew(old, dst); err != nil {
				return err
			}
		} else if _, err = os.Lstat(old); !os.IsNotExist(err) || !privateDir(dst) {
			return ErrDomain
		}
		if err = diskatomic.SyncDir(n.root); err != nil {
			return err
		}
		tag, err = tx.Exec(ctx, `DELETE FROM public.managed_shops WHERE id=$1 AND hold=$2`, s.ID, op)
		if err != nil || tag.RowsAffected() != 1 {
			return ErrDomain
		}
		_, err = tx.Exec(ctx, `UPDATE public.managed_operations SET finished_at=now() WHERE operation=$1 AND sealed`, op)
		return err
	})
	if e == nil && known {
		n.mu.Lock()
		delete(n.stores, domain)
		delete(n.retries, domain)
		n.mu.Unlock()
	}
	return e
}
