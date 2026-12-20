package shops

import (
	"context"
	"crypto/rand"
	"github.com/jackc/pgx/v5"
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
	name, err := n.writeArchive(ctx, s, "full", &Network{key: key})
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

func (n LocalNode) ArchiveDir(name string) (string, error) {
	if !regexp.MustCompile("^shop_[0-9a-f]{24}-full-[0-9a-f]{64}-[0-9a-f]{64}$").MatchString(name) {
		return "", ErrBackup
	}
	return filepath.Join(n.root, "deleted-backups", name), nil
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
	tag, err := conn.Exec(ctx, `UPDATE public.managed_operations SET sealed=true WHERE operation=$1 AND shop_id=$2 AND generation=$3 AND finished_at IS NULL`, op, s.ID, s.Generation)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrDomain
	}
	return nil
}
