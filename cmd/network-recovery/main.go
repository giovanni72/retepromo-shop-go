// Command network-recovery copies a stopped, dedicated PostgreSQL cluster
// together with the private state of a single SaaS network.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"app/internal/diskatomic"
)

var roots = []string{"postgres", "shops", "media", "private", "modules"}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("specificare backup, verify o restore")
	}
	f := flag.NewFlagSet(args[0], flag.ContinueOnError)
	src := map[string]string{}
	var input, output, expected string
	switch args[0] {
	case "backup":
		for _, key := range roots {
			f.String(key, "", "directory sorgente "+key)
		}
	case "verify", "restore":
		f.StringVar(&input, "input", "", "copia della rete")
		f.StringVar(&expected, "sha256", "", "impronta conservata separatamente")
	default:
		return errors.New("operazione sconosciuta")
	}
	if args[0] != "verify" {
		f.StringVar(&output, "output", "", "nuova directory")
	}
	if err := f.Parse(args[1:]); err != nil {
		return err
	}
	if f.NArg() != 0 {
		return errors.New("parametri inattesi")
	}
	if args[0] != "backup" {
		if digest, err := hex.DecodeString(expected); !filepath.IsAbs(input) || err != nil || len(digest) != sha256.Size {
			return errors.New("servono input assoluto e impronta SHA-256")
		}
		expected = strings.ToLower(expected)
		if err := checkLayout(input); err != nil {
			return err
		}
		src = layout(input)
	} else {
		for _, key := range roots {
			src[key] = f.Lookup(key).Value.String()
		}
	}
	if err := validateSources(src); err != nil {
		return err
	}
	if args[0] == "backup" {
		if err := stopped(src["postgres"]); err != nil {
			return err
		}
		env, err := os.Lstat(filepath.Join(src["private"], ".env"))
		if err != nil || !env.Mode().IsRegular() || env.Size() == 0 {
			return errors.New("configurazione privata .env mancante o vuota")
		}
	} else {
		if err := verify(src, expected); err != nil {
			return err
		}
		if err := stopped(src["postgres"]); err != nil {
			return err
		}
		if args[0] == "verify" {
			return nil
		}
	}
	return publish(src, input, output, expected)
}

func validateSources(src map[string]string) error {
	for key, path := range src {
		info, err := os.Lstat(path)
		if !filepath.IsAbs(path) || err != nil || !info.IsDir() || filepath.Clean(path) != path {
			return fmt.Errorf("directory %s non valida", key)
		}
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			return err
		}
		src[key] = resolved
	}
	for a, path := range src {
		for b, other := range src {
			if a != b && inside(path, other) {
				return errors.New("le sorgenti devono essere separate")
			}
		}
	}
	return nil
}

func publish(src map[string]string, input, output, expected string) error {
	if !filepath.IsAbs(output) || filepath.Clean(output) != output {
		return errors.New("serve una destinazione assoluta nuova")
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(output))
	if err != nil {
		return err
	}
	if input != "" {
		base, err := filepath.EvalSymlinks(input)
		if err != nil {
			return err
		}
		if inside(base, parent) {
			return errors.New("destinazione interna al backup")
		}
	}
	for _, path := range src {
		if inside(path, parent) {
			return errors.New("destinazione interna alle sorgenti")
		}
	}
	if _, err := os.Lstat(output); !os.IsNotExist(err) {
		return errors.New("destinazione occupata o non accessibile")
	}
	tmp, err := os.MkdirTemp(parent, ".network-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	sum, err := scan(src, tmp)
	if err != nil {
		return err
	}
	if expected != "" && sum != expected {
		return errors.New("impronta origine non valida")
	}
	if err := verify(layout(tmp), sum); err != nil {
		return err
	}
	if input == "" {
		if err := verify(src, sum); err != nil {
			return fmt.Errorf("origine cambiata durante la copia: %w", err)
		}
	}
	if err := stopped(src["postgres"]); err != nil {
		return err
	}
	if err := diskatomic.SyncTreeDirectories(tmp); err != nil {
		return err
	}
	if err := diskatomic.RenameNew(tmp, output); err != nil {
		return err
	}
	if err := diskatomic.SyncDir(parent); err != nil {
		return err
	}
	fmt.Println(sum)
	return nil
}

func inside(base, path string) bool {
	rel, err := filepath.Rel(base, path)
	return err == nil && (rel == "." || filepath.IsLocal(rel))
}

func layout(dir string) map[string]string {
	paths := map[string]string{}
	for _, name := range roots {
		paths[name] = filepath.Join(dir, name)
	}
	return paths
}

func checkLayout(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(entries) != len(roots) {
		return errors.New("struttura backup inattesa")
	}
	return nil
}

func stopped(dir string) error {
	if _, err := os.Lstat(filepath.Join(dir, "postmaster.pid")); !os.IsNotExist(err) {
		return errors.New("cluster occupato o stato incerto")
	}
	cmd := exec.Command("pg_controldata", dir)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("pg_controldata: %w", err)
	}
	for line := range strings.SplitSeq(string(out), "\n") {
		key, value, _ := strings.Cut(line, ":")
		if key == "Database cluster state" && strings.TrimSpace(value) == "shut down" {
			return nil
		}
	}
	return errors.New("serve un cluster primario arrestato regolarmente")
}

func verify(paths map[string]string, expected string) error {
	actual, err := scan(paths, "")
	if err != nil {
		return err
	}
	if actual != expected {
		return errors.New("impronta backup non valida")
	}
	return nil
}

// Hash framed paths, types, permissions and fixed-length content digests.
// Verification walks the actual tree, including empty directories and extra files.
func scan(paths map[string]string, dest string) (string, error) {
	h := sha256.New()
	for _, name := range roots {
		root := paths[name]
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			key := filepath.Join(name, rel)
			target := ""
			if dest != "" {
				target = filepath.Join(dest, key)
			}
			if d.IsDir() {
				fmt.Fprintf(h, "d%q\n", key)
				if dest != "" {
					return os.Mkdir(target, 0700)
				}
				return nil
			}
			if !info.Mode().IsRegular() {
				return fmt.Errorf("file speciale o link non supportato: %s", key)
			}
			mode := info.Mode().Perm()
			fmt.Fprintf(h, "f%q %o\n", key, mode)
			sum, err := copyFile(path, target, mode)
			if err != nil {
				return err
			}
			h.Write(sum)
			return nil
		})
		if err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func copyFile(path, target string, mode fs.FileMode) ([]byte, error) {
	in, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	h := sha256.New()
	if target == "" {
		_, err = io.Copy(h, in)
		return h.Sum(nil), err
	}
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	_, err = io.Copy(io.MultiWriter(out, h), in)
	if err == nil {
		err = out.Chmod(mode)
	}
	if err == nil {
		err = out.Sync()
	}
	closeErr := out.Close()
	return h.Sum(nil), errors.Join(err, closeErr)
}
