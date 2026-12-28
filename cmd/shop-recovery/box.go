package main

import (
	"archive/tar"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"app/internal/deploymentdb"
	"app/internal/diskatomic"
	"app/internal/storagebox"
	"github.com/joho/godotenv"
)

func restoreBox(ctx context.Context, args []string) error {
	f := flag.NewFlagSet("box", flag.ContinueOnError)
	kind := f.String("repository", "data", "data, database o registry")
	verify := f.Bool("verify", false, "Verifica senza scrivere")
	id := f.String("snapshot", "", "ID completo verificato")
	name := f.String("source", "", "database.dump, files.tar o complete.rp")
	env := f.String("env", "", "configurazione di destinazione vuota")
	out := f.String("output", "", "nuova directory per estrazione")
	file := f.String("file", "", "singolo file da estrarre")
	timeout := f.Duration("timeout", 2*time.Hour, "durata massima")
	if e := f.Parse(args); e != nil {
		return e
	}
	repo := storagebox.FromSettings(os.Getenv)
	if *kind != "data" && (!repo.Split || (*kind != "database" && *kind != "registry")) {
		return errors.New(usage)
	}
	repo = repo.For(*kind)
	if !repo.Valid() || !storagebox.ID.MatchString(*id) || f.NArg() != 0 || *timeout <= 0 || (!*verify && (*out == "") == (*env == "")) || (*verify && (*out != "" || *env != "")) || (*file != "" && (*out == "" || !fs.ValidPath(*file))) || !slices.Contains([]string{storagebox.Bundle, storagebox.Database, storagebox.Media}, *name) {
		return errors.New(usage)
	}
	ctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()
	v, e := repo.Acquire(ctx)
	if e != nil {
		return e
	}
	defer v.Close()
	raw, e := v.Command(ctx, "snapshots", "--json", *id).Output()
	var points []struct {
		ID, Hostname string
		Tags         []string
	}
	if e != nil || json.Unmarshal(raw, &points) != nil || len(points) != 1 || points[0].ID != *id || points[0].Hostname != v.Node || !slices.Contains(points[0].Tags, "verified") || slices.Contains(points[0].Tags, "pending") {
		return storagebox.ErrBackup
	}
	if *verify {
		return v.Read(ctx, *id, *name, func(r io.Reader) error { return storagebox.Verify(ctx, *name, r) })
	}
	if *out != "" {
		if *name == storagebox.Database {
			return errors.New(usage)
		}
		return extractBox(ctx, v, *id, *name, *out, *file)
	}
	if *name == storagebox.Media || (*name == storagebox.Bundle && !slices.Contains(points[0].Tags, "@central")) {
		return errors.New(usage)
	}
	target, e := readSettings(*env)
	if e != nil {
		return e
	}
	db, e := openOffline(ctx, target.db)
	if e != nil {
		return e
	}
	defer closeConnection(db)
	if e = deploymentdb.CheckEmpty(ctx, db); e != nil {
		return e
	}
	if e = v.Read(ctx, *id, *name, func(r io.Reader) error { return storagebox.Verify(ctx, *name, r) }); e != nil {
		return e
	}
	return v.Read(ctx, *id, *name, func(r io.Reader) error {
		if *name == storagebox.Bundle {
			if !absent(target.media) {
				return storagebox.ErrBackup
			}
			t := tar.NewReader(r)
			data, e := storagebox.Metadata(t, "configuration.env")
			if e != nil {
				return e
			}
			values, e := godotenv.UnmarshalBytes(data)
			if e != nil || checkKeys(values, target.values) != nil {
				return storagebox.ErrBackup
			}
			stage, e := os.MkdirTemp(filepath.Dir(target.media), ".restore-*")
			if e != nil {
				return e
			}
			defer os.RemoveAll(stage)
			root, e := os.OpenRoot(stage)
			if e != nil {
				return e
			}
			defer root.Close()
			for {
				h, e := t.Next()
				if e == io.EOF {
					break
				}
				if e != nil || !strings.HasPrefix(h.Name, "media/") || storagebox.Extract(root, h, t) != nil {
					return storagebox.ErrBackup
				}
			}
			if e = publishMedia(ctx, filepath.Join(stage, "media"), target.media); e != nil {
				return e
			}
		}
		if e := deploymentdb.CheckOffline(ctx, db); e != nil {
			return e
		}
		if e := deploymentdb.CheckEmpty(ctx, db); e != nil {
			return e
		}
		return deploymentdb.PostgresCommand(ctx, target.db, r, nil, "pg_restore", "--dbname="+target.db.Path[1:], "--single-transaction", "--exit-on-error", "--no-owner", "--no-privileges", "--no-password")
	})
}

func extractBox(ctx context.Context, v *storagebox.Access, id, name, out, file string) error {
	dst, e := canonicalPath(out)
	if e != nil || !absent(dst) {
		return storagebox.ErrBackup
	}
	stage, e := os.MkdirTemp(filepath.Dir(dst), ".box-*")
	if e != nil {
		return e
	}
	defer os.RemoveAll(stage)
	root, e := os.OpenRoot(stage)
	if e != nil {
		return e
	}
	defer root.Close()
	found := false
	e = v.Read(ctx, id, name, func(r io.Reader) error {
		t := tar.NewReader(r)
		for {
			h, e := t.Next()
			if e == io.EOF {
				break
			}
			if e != nil {
				return e
			}
			if file != "" && (h.Name != file || h.Typeflag != tar.TypeReg) {
				continue
			}
			if e = storagebox.Extract(root, h, t); e != nil {
				return e
			}
			found = true
		}
		_, e := io.Copy(io.Discard, r)
		return e
	})
	if e != nil || !found {
		return storagebox.ErrBackup
	}
	return diskatomic.RenameNew(stage, dst)
}
