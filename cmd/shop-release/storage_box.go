package main

import (
	"archive/tar"
	"context"
	"io"
	"os"
	"path/filepath"

	"app/internal/deploymentdb"
	"app/internal/storagebox"
	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
)

func (spec deploymentEnv) repository(root string) (storagebox.Repository, error) {
	settings := filepath.Join(filepath.Dir(root), "vault", "settings")
	_, markerErr := os.Lstat(filepath.Join(filepath.Dir(settings), "managed"))
	managed := !os.IsNotExist(markerErr)
	values := spec.values
	if _, e := os.Lstat(settings); !os.IsNotExist(e) {
		var err error
		values, err = godotenv.Read(settings)
		if err != nil || values["SHOPS_RESTIC_REPOSITORY"] == "" {
			return storagebox.Repository{}, storagebox.ErrBackup
		}
		if managed || values["SHOPS_BOX_PROFILE"] != "" {
			m := storagebox.Manager{Node: values["SHOPS_BACKUP_NODE"], Home: filepath.Dir(root)}
			p, v, e := m.Active()
			if e != nil || p == nil {
				return storagebox.Repository{}, storagebox.ErrBackup
			}
			return v, nil
		}
	} else if managed {
		return storagebox.Repository{}, storagebox.ErrBackup
	}
	get := func(key string) string {
		if v := values[key]; v != "" {
			return v
		}
		return os.Getenv(key)
	}
	v := storagebox.FromSettings(get)
	if (v.URL != "" || v.PasswordFile != "" || v.Node != "" || v.Scratch != "" || v.SSHConfig != "") && !v.Valid() {
		return v, storagebox.ErrBackup
	}
	return v, nil
}

func (spec deploymentEnv) saveRemote(ctx context.Context, v storagebox.Repository) (string, error) {
	dsn := spec.values["DB_WRITE_URL"]
	if dsn == "" {
		dsn = spec.values["DATABASE_URL"]
	}
	addr, e := deploymentdb.Address(dsn, "release-remote")
	if e != nil {
		return "", e
	}
	db, e := pgx.Connect(ctx, addr.String())
	if e != nil {
		return "", storagebox.ErrBackup
	}
	defer db.Close(context.Background())
	if e = deploymentdb.Lock(ctx, db); e != nil {
		return "", e
	}
	if e = deploymentdb.CheckOffline(ctx, db); e != nil {
		return "", e
	}
	var migrated bool
	if e = db.QueryRow(ctx, "SELECT EXISTS(SELECT FROM public.migrations)").Scan(&migrated); e != nil || !migrated {
		return "", storagebox.ErrBackup
	}
	if e = spec.checkOriginals(ctx, db); e != nil {
		return "", e
	}
	id, _, e := v.Save(ctx, "@central", "pre-update", storagebox.Bundle, func(w io.Writer) error {
		t := tar.NewWriter(w)
		if e := storagebox.AddBytes(t, "configuration.env", spec.raw); e != nil {
			return e
		}
		if e := storagebox.AddTree(ctx, t, spec.values["CATALOG_MEDIA_ROOT"], "media"); e != nil {
			return e
		}
		if e := t.Close(); e != nil {
			return e
		}
		if e := storagebox.Dump(ctx, dsn, false, w); e != nil {
			return e
		}
		if e := spec.checkOriginals(ctx, db); e != nil {
			return e
		}
		return deploymentdb.CheckOffline(ctx, db)
	})
	return id, e
}

func (spec deploymentEnv) checkOriginals(ctx context.Context, db *pgx.Conn) error {
	rows, e := db.Query(ctx, "SELECT storage_key FROM public.media_files WHERE NOT purging")
	if e != nil {
		return storagebox.ErrBackup
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		if rows.Scan(&key) != nil || !filepath.IsLocal(key) || filepath.Base(key) != key || key == "." {
			return storagebox.ErrBackup
		}
		f, e := os.Lstat(filepath.Join(spec.values["CATALOG_MEDIA_ROOT"], key, "original"))
		if e != nil || !f.Mode().IsRegular() || f.Size() == 0 {
			return storagebox.ErrBackup
		}
	}
	return rows.Err()
}
