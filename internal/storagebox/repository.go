// Package storagebox streams backups through Restic without staging the payload.
package storagebox

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"app/internal/deploymentdb"
)

type Repository struct {
	URL, PasswordFile, Node string
	Scratch, SSHConfig      string
	Bandwidth               int
	Split                   bool
}

func FromSettings(get func(string) string) Repository {
	return Repository{
		URL:          get("SHOPS_RESTIC_REPOSITORY"),
		Split:        get("SHOPS_BOX_LAYOUT") == SplitLayout,
		PasswordFile: get("SHOPS_RESTIC_PASSWORD_FILE"),
		Node:         get("SHOPS_BACKUP_NODE"),
		Scratch:      get("SHOPS_RESTIC_TMPDIR"),
		SSHConfig:    get("SHOPS_RESTIC_SSH_CONFIG"),
	}
}

var ID = regexp.MustCompile("^[0-9a-f]{64}$")
var alias = regexp.MustCompile("^[a-z][a-z0-9-]{0,47}$")
var ErrBackup = errors.New("copia remota non verificata")

func (v Repository) validSSH() bool {
	if v.SSHConfig == "" {
		return true
	}
	info, e := os.Lstat(v.SSHConfig)
	return e == nil && info.Mode().IsRegular() && info.Mode().Perm()&0077 == 0 && safePath.MatchString(v.SSHConfig) && filepath.Clean(v.SSHConfig) == v.SSHConfig && strings.HasPrefix(v.URL, "sftp:rp-vault:")
}
func (v Repository) Valid() bool {
	info, e := os.Lstat(v.PasswordFile)
	return v.validSSH() && e == nil && info.Mode().IsRegular() && info.Mode().Perm()&0077 == 0 && filepath.IsAbs(v.PasswordFile) && alias.MatchString(v.Node) && (filepath.IsAbs(v.URL) || strings.HasPrefix(v.URL, "sftp:"))
}
func (v Repository) Command(ctx context.Context, args ...string) *exec.Cmd {
	connections := "sftp.connections=1"
	// Restic requires two backend slots to repack data when pruning.
	if len(args) > 0 && (args[0] == "prune" || (args[0] == "forget" && slices.Contains(args[1:], "--prune"))) {
		connections = "sftp.connections=2"
	}
	if v.Bandwidth > 0 {
		args = append([]string{"--limit-upload", strconv.Itoa(v.Bandwidth), "--limit-download", strconv.Itoa(v.Bandwidth)}, args...)
	}
	if v.Scratch != "" {
		args = append([]string{"--pack-size", "4"}, args...)
	}
	if v.SSHConfig != "" {
		args = append([]string{"-o", "sftp.command=ssh -F " + v.SSHConfig + " -s rp-vault sftp"}, args...)
	}
	cmd := exec.CommandContext(ctx, "restic", append([]string{"--no-cache", "-o", connections}, args...)...)
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 15 * time.Second
	if v.Disconnected() || !v.validSSH() {
		cmd.Err = ErrBackup
	}
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "RESTIC_REPOSITORY=" + v.URL, "RESTIC_PASSWORD_FILE=" + v.PasswordFile}
	if v.Scratch != "" {
		if !privateTmpfs(v.Scratch) {
			cmd.Err = errors.New("area temporanea Restic non disponibile")
		}
		cmd.Env = append(cmd.Env, "TMPDIR="+v.Scratch)
	} else if tmp := os.Getenv("TMPDIR"); filepath.IsAbs(tmp) {
		cmd.Env = append(cmd.Env, "TMPDIR="+tmp)
	}
	return cmd
}
func (v Repository) Read(ctx context.Context, id, name string, consume func(io.Reader) error) error {
	if !ID.MatchString(id) || !v.Valid() {
		return ErrBackup
	}
	access, err := v.Acquire(ctx)
	if err != nil {
		return err
	}
	defer access.Close()
	return access.Read(ctx, id, name, consume)
}

func (v *Access) readRaw(ctx context.Context, id, name string, consume func(io.Reader) error) error {
	if v.file == nil || !ID.MatchString(id) || !v.Valid() {
		return ErrBackup
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if _, err := v.file.Stat(); err != nil {
		return err
	}
	cmd := v.Command(ctx, "dump", id, "/"+name)
	r, e := cmd.StdoutPipe()
	if e != nil {
		return e
	}
	if e = cmd.Start(); e != nil {
		return e
	}
	e = consume(r)
	if e != nil {
		cancel()
	}
	_ = r.Close()
	return errors.Join(e, cmd.Wait())
}

const Database = "database.dump"
const Bundle = "complete.rp"
const Media = "files.tar"

func Dump(ctx context.Context, dsn string, registry bool, w io.Writer) error {
	return DumpAt(ctx, dsn, registry, w, "")
}
func DumpAt(ctx context.Context, dsn string, registry bool, w io.Writer, snapshot string) error {
	addr, e := deploymentdb.Address(dsn, "rp-storage")
	if e != nil {
		return e
	}
	args := []string{"--format=custom", "--quote-all-identifiers", "--no-password"}
	if snapshot != "" {
		args = append(args, "--snapshot="+snapshot)
	}
	if registry {
		args = append(args, "--table=public.managed_*")
	}
	return deploymentdb.PostgresCommand(ctx, addr, nil, w, "pg_dump", args...)
}

// A bundle is a POSIX tar ending in two zero blocks followed by a custom pg_dump.
func Verify(ctx context.Context, name string, r io.Reader) error {
	if name == Bundle || name == Media {
		t := tar.NewReader(r)
		for {
			_, e := t.Next()
			if e == io.EOF {
				break
			}
			if e != nil {
				return e
			}
			if _, e = io.Copy(io.Discard, t); e != nil {
				return e
			}
		}
	}
	if name == Bundle || name == Database {
		if e := deploymentdb.PostgresCommand(ctx, nil, r, nil, "pg_restore", "--file="+os.DevNull); e != nil {
			return e
		}
	}
	_, e := io.Copy(io.Discard, r)
	return e
}

func (v Repository) Save(ctx context.Context, scope, kind, name string, produce func(io.Writer) error) (string, int64, error) {
	lock, e := v.Acquire(ctx)
	if e != nil {
		return "", 0, failure{"accesso", errors.Join(e, ctx.Err())}
	}
	defer lock.Close()
	return lock.SaveLinked(ctx, scope, kind, name, "", produce)
}

func (v *Access) SaveLinked(ctx context.Context, scope, kind, name, catalog string, produce func(io.Writer) error) (point string, size int64, err error) {
	stage := "accesso"
	defer func() {
		if err != nil {
			err = failure{stage, errors.Join(err, ctx.Err())}
		}
	}()
	if _, e := v.file.Stat(); e != nil {
		return "", 0, e
	}
	tags := []string{"backup", "--json", "--quiet", "--host", v.Node, "--tag", scope, "--tag", kind, "--tag", "rp-v1", "--tag", "pending"}
	promotion := "verified"
	if scope == "@shared-catalog" {
		promotion = "verified,protected"
	}
	if catalog != "" {
		if !ID.MatchString(catalog) {
			return "", 0, ErrBackup
		}
		tags = append(tags, "--tag", "uses-"+catalog)
	}
	stage = "scrittura Restic"
	Progress(ctx, stage)
	cmd := v.Command(ctx, append(tags, "--stdin", "--stdin-filename", name)...)
	var output bytes.Buffer
	cmd.Stdout = &output
	w, e := cmd.StdinPipe()
	if e != nil {
		return "", 0, e
	}
	if e = cmd.Start(); e != nil {
		return "", 0, e
	}
	sum := sha256.New()
	e = produce(io.MultiWriter(w, sum))
	// Let Restic release the repository lock even on a failed producer.
	// A partial snapshot can only retain the pending tag.
	e = errors.Join(e, w.Close(), cmd.Wait())
	if e != nil {
		return "", 0, e
	}
	var result struct {
		ID   string `json:"snapshot_id"`
		Size int64  `json:"total_bytes_processed"`
	}
	if json.Unmarshal(output.Bytes(), &result) != nil || !ID.MatchString(result.ID) || result.Size <= 0 {
		return "", 0, ErrBackup
	}
	stage = "rilettura e integrità"
	Progress(ctx, stage)
	check := sha256.New()
	e = v.readRaw(ctx, result.ID, name, func(r io.Reader) error { return Verify(ctx, name, io.TeeReader(r, check)) })
	if e != nil || !bytes.Equal(sum.Sum(nil), check.Sum(nil)) {
		return "", 0, errors.Join(ErrBackup, e)
	}
	// Only promote after producer success and an authenticated, byte-for-byte read.
	stage = "conferma snapshot"
	Progress(ctx, stage)
	raw, e := v.Command(ctx, "tag", "--json", "--remove", "pending", "--add", promotion, result.ID).Output()
	if e != nil {
		return "", 0, e
	}
	var change struct {
		Old string `json:"old_snapshot_id"`
		New string `json:"new_snapshot_id"`
	}
	if json.NewDecoder(bytes.NewReader(raw)).Decode(&change) != nil || change.Old != result.ID || !ID.MatchString(change.New) {
		// Older releases do not emit the changed record. Resolve the exact predecessor.
		raw, e = v.Command(ctx, "snapshots", "--json", "--host", v.Node, "--tag", "verified").Output()
		var list []struct{ ID, Original string }
		if e == nil && json.Unmarshal(raw, &list) == nil {
			for _, item := range list {
				if item.Original == result.ID && ID.MatchString(item.ID) {
					return item.ID, result.Size, nil
				}
			}
		}
		return "", 0, ErrBackup
	}
	return change.New, result.Size, nil
}

func AddBytes(t *tar.Writer, name string, b []byte) error {
	if e := t.WriteHeader(&tar.Header{Name: name, Mode: 0600, Size: int64(len(b))}); e != nil {
		return e
	}
	_, e := t.Write(b)
	return e
}

func AddTree(ctx context.Context, t *tar.Writer, dir, prefix string) error {
	info, e := os.Lstat(dir)
	if e != nil || !info.IsDir() {
		return ErrBackup
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		return e
	}
	defer root.Close()
	return fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !d.IsDir() && !d.Type().IsRegular() {
			return ErrBackup
		}
		return addEntry(root, t, prefix, path, d.IsDir(), nil)
	})
}

func addEntry(root *os.Root, t *tar.Writer, prefix, path string, dir bool, original fs.FileInfo) error {
	name := prefix
	if path != "." {
		name += "/" + path
	}
	if dir {
		return t.WriteHeader(&tar.Header{Name: name + "/", Typeflag: tar.TypeDir, Mode: 0700})
	}

	f, e := root.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() {
		return ErrBackup
	}
	if original != nil && (!os.SameFile(original, info) || info.Size() != original.Size() || !info.ModTime().Equal(original.ModTime())) {
		return ErrBackup
	}
	mode := int64(0600)
	if (strings.HasPrefix(prefix, "modules/") || strings.HasPrefix(prefix, "control/releases/")) && info.Mode().Perm()&0100 != 0 {
		mode = 0700
	}
	if e = t.WriteHeader(&tar.Header{Name: name, Size: info.Size(), Mode: mode}); e != nil {
		return e
	}
	sum := sha256.New()
	if _, e = io.Copy(io.MultiWriter(t, sum), f); e != nil {
		return e
	}
	if strings.HasPrefix(prefix, "shared-catalog/") && path == "original" && hex.EncodeToString(sum.Sum(nil)) != filepath.Base(prefix) {
		return ErrBackup
	}
	after, e := f.Stat()
	if e != nil || after.Size() != info.Size() || !after.ModTime().Equal(info.ModTime()) {
		return ErrBackup
	}
	return nil
}

// The private password file is shared by the node's application and release processes.
func (v Repository) Lock(ctx context.Context) (*os.File, error) {
	if !v.Valid() {
		return nil, ErrBackup
	}
	f, e := v.lockFile()
	if e != nil {
		return nil, e
	}
	for {
		e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if e == nil {
			return f, nil
		}
		if !errors.Is(e, syscall.EWOULDBLOCK) {
			f.Close()
			return nil, e
		}
		select {
		case <-ctx.Done():
			f.Close()
			return nil, ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
}
