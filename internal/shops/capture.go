package shops

import (
	"archive/tar"
	"context"
	"errors"
	"io"
	"path/filepath"
	"time"

	"app/internal/storagebox"
	"github.com/jackc/pgx/v5"
)

// Restic already owns the writer slot. Hold the shop only to establish
// a PostgreSQL snapshot and enumerate the corresponding media.
func (n *Network) captureFull(ctx context.Context, s Store, dsn string, w io.Writer) error {
	db, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer db.Close(context.Background())
	if stopped, e := n.stopStore(ctx, s.Domain); e != nil {
		return e
	} else if !stopped {
		return ErrDomain
	}
	var files *storagebox.Inventory
	var paths []string
	var data []byte
	var snapshot string
	err = func() (err error) {
		defer func() {
			if n.resume(s) != nil {
				err = errors.Join(err, ErrRestart)
			}
		}()
		brief, stop := context.WithTimeout(ctx, time.Minute)
		defer stop()
		tx, e := db.BeginTx(brief, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
		if e != nil {
			return e
		}
		if e = tx.QueryRow(brief, "SELECT pg_export_snapshot()").Scan(&snapshot); e != nil {
			return e
		}
		data, e = n.snapshotMetadata(brief, s, storagebox.Database, nil)
		if e != nil {
			return e
		}
		if e = n.sharedPaths(brief, dsn, func(path string) error { paths = append(paths, path); return nil }); e != nil {
			return e
		}
		files, e = storagebox.Capture(brief, filepath.Join(n.root, s.ID, "media"))
		return e
	}()
	if files != nil {
		defer files.Close()
	}
	if err != nil {
		return err
	}
	storagebox.Progress(ctx, "Negozio riaperto · trasferimento")
	t := tar.NewWriter(w)
	if err = storagebox.AddBytes(t, "shop.json", data); err != nil {
		return err
	}
	if err = files.Write(ctx, t, "media"); err != nil {
		return err
	}
	for _, path := range paths {
		if err = storagebox.AddTree(ctx, t, filepath.Join(n.root, path), filepath.ToSlash(path)); err != nil {
			return err
		}
	}
	if err = t.Close(); err != nil {
		return err
	}
	return storagebox.DumpAt(ctx, dsn, false, w, snapshot)
}
