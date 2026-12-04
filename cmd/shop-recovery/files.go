package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func canonicalPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", errors.New("Percorso non valido.")
	}
	parent, suffix := filepath.Dir(abs), filepath.Base(abs)
	for {
		resolved, err := filepath.EvalSymlinks(parent)
		if err == nil {
			return filepath.Join(resolved, suffix), nil
		}
		higher := filepath.Dir(parent)
		if !errors.Is(err, fs.ErrNotExist) || higher == parent || !absent(parent) {
			return "", errors.New("Impossibile risolvere la directory superiore.")
		}
		suffix, parent = filepath.Join(filepath.Base(parent), suffix), higher
	}
}

func separate(a, b string) bool {
	within := func(path, parent string) bool {
		relative, err := filepath.Rel(parent, path)
		if err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return true
		}
		directory, err := os.Lstat(parent)
		if err != nil {
			return false
		}
		for {
			if candidate, err := os.Lstat(path); err == nil && os.SameFile(directory, candidate) {
				return true
			}
			higher := filepath.Dir(path)
			if path == higher {
				return false
			}
			path = higher
		}
	}
	return !within(a, b) && !within(b, a)
}

func absent(path string) bool {
	_, err := os.Lstat(path)
	return errors.Is(err, fs.ErrNotExist)
}

type contextReader struct {
	ctx context.Context
	io.Reader
}

func (r contextReader) Read(buffer []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(buffer)
}

func newFile(path string, write func(*os.File) error) (err error) {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	if err := write(file); err != nil {
		return err
	}
	return file.Sync()
}

func copyFile(ctx context.Context, source *os.Root, name, target string) error {
	input, err := source.Open(name)
	if err != nil {
		return err
	}
	defer input.Close()
	info, err := input.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("Atteso un file regolare.")
	}
	return newFile(target, func(output *os.File) error {
		_, err := io.Copy(output, contextReader{ctx, input})
		return err
	})
}

func openDirectory(path string) (*os.Root, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		return nil, errors.New("Attesa una directory senza collegamenti simbolici.")
	}
	return os.OpenRoot(path)
}

func copyTree(ctx context.Context, root, target string) error {
	source, err := openDirectory(root)
	if err != nil {
		return err
	}
	defer source.Close()
	return fs.WalkDir(source.FS(), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		dest := filepath.Join(target, filepath.FromSlash(path))
		if entry.IsDir() {
			return os.Mkdir(dest, 0o700)
		}
		if !entry.Type().IsRegular() {
			return errors.New("L’archivio può contenere solo directory e file regolari.")
		}
		return copyFile(ctx, source, path, dest)
	})
}

func fingerprint(ctx context.Context, root *os.Root, path string) (entry, error) {
	file, err := root.Open(path)
	if err != nil {
		return entry{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return entry{}, errors.New("Atteso un file regolare.")
	}
	hash := sha256.New()
	size, err := io.Copy(hash, contextReader{ctx, file})
	return entry{SHA256: hex.EncodeToString(hash.Sum(nil)), Size: size}, err
}
