package shops

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"io"
	"regexp"
	"slices"

	"app/internal/storagebox"
)

type upgradeDestination struct{}

func (n *Network) destination() vault {
	v := n.currentVault()
	if p, e := n.BackupPolicy(); e == nil {
		v.Bandwidth = p.Bandwidth
	}
	return v
}

// The deployment process gets this value, never the isolated tenant environment.
func MigrationBackup(ctx context.Context, id, dsn, dir string) (string, error) {
	v, ok := ctx.Value(upgradeDestination{}).(vault)
	if !ok {
		return BackupDatabase(ctx, dsn, dir)
	}
	if !identifier.MatchString(id) {
		return "", ErrBackup
	}
	snapshot, _, e := v.Save(ctx, id, "pre-update", storagebox.Database, func(w io.Writer) error { return storagebox.Dump(ctx, dsn, false, w) })
	if e != nil {
		return "", e
	}
	return "restic:" + snapshot, nil
}

var remoteName = regexp.MustCompile(`^(shop_[a-f0-9]{24})-box(full|database)-([a-f0-9]{64})-([a-f0-9]{64})$`)

func (n *Network) remoteReference(id, mode, point string) string {
	return id + "-box" + mode + "-" + n.signature(id, "box:"+mode+":"+point) + "-" + point
}
func (n *Network) parseRemote(ref string) (string, string, string, error) {
	m := remoteName.FindStringSubmatch(ref)
	if m == nil || !hmac.Equal([]byte(ref), []byte(n.remoteReference(m[1], m[2], m[4]))) {
		return "", "", "", ErrDamagedArchive
	}
	return m[1], m[2], m[4], nil
}
func (n *Network) eventBackup(ctx context.Context, s Store, mode, kind string) (string, error) {
	if n.currentVault().URL == "" {
		return n.archive(ctx, s, mode)
	}
	name := storagebox.Bundle
	if mode == "database" {
		name = storagebox.Database
	} else if mode != "full" {
		return "", ErrBackup
	}
	if kind == "pre-transfer" {
		s.hold = ""
	}
	id, _, e := n.streamShop(ctx, n.destination(), s, kind, name, false)
	if e != nil {
		return "", ErrBackup
	}
	return n.remoteReference(s.ID, mode, id), nil
}
func (n *Network) verifyRemote(ctx context.Context, ref string) error {
	_, mode, id, e := n.parseRemote(ref)
	if e != nil {
		return e
	}
	name := storagebox.Bundle
	if mode == "database" {
		name = storagebox.Database
	}
	return n.destination().Read(ctx, id, name, func(r io.Reader) error { return storagebox.Verify(ctx, name, r) })
}

// This is the explicit "nessun backup" operation, not routine rotation.
func (n *Network) eraseRemote(ctx context.Context, id string) error {
	v := n.destination()
	if v.URL == "" {
		return nil
	}
	if !identifier.MatchString(id) {
		return ErrBackup
	}
	for _, part := range v.Repositories() {
		if err := eraseSnapshots(ctx, part, id); err != nil {
			return err
		}
	}
	return nil
}
func eraseSnapshots(ctx context.Context, v vault, id string) error {
	lock, e := v.Acquire(ctx)
	if e != nil {
		return e
	}
	defer lock.Close()
	raw, e := v.Command(ctx, "snapshots", "--json", "--host", v.Node, "--tag", id).Output()
	var points []struct {
		ID, Hostname string
		Tags         []string
	}
	if e != nil || json.Unmarshal(raw, &points) != nil {
		return ErrBackup
	}
	for _, p := range points {
		if !storagebox.ID.MatchString(p.ID) || p.Hostname != v.Node || !slices.Contains(p.Tags, id) {
			return ErrBackup
		}
		if v.Command(ctx, "forget", p.ID).Run() != nil {
			return ErrBackup
		}
	}
	// Also retry a prune interrupted after the last reference was forgotten.
	return v.Command(ctx, "prune").Run()
}
