package storagebox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

var ErrBusy = errors.New("repository occupato o lock da controllare")

// Access owns the local lock across multiple operations on one repository.
type Access struct {
	Repository
	file *os.File
}

func (a *Access) Close() error { return a.file.Close() }

// Acquire serializes local readers and writers. A different host, a reused PID or an
// unrecognized lock must never trigger automatic removal.
func (v Repository) Acquire(ctx context.Context) (*Access, error) {
	f, err := v.Lock(ctx)
	if err != nil {
		return nil, err
	}
	if err = v.recoverLocks(ctx); err != nil {
		f.Close()
		return nil, err
	}
	return &Access{Repository: v, file: f}, nil
}

func (v Repository) recoverLocks(ctx context.Context) error {
	list := func() ([]byte, error) { return v.Command(ctx, "list", "locks", "--no-lock").Output() }
	raw, e := list()
	if e != nil {
		return e
	}
	ids := strings.Fields(string(raw))
	if len(ids) == 0 {
		return nil
	}
	host, e := os.Hostname()
	if e != nil || host == "" {
		return ErrBusy
	}
	for _, id := range ids {
		if !ID.MatchString(id) {
			return ErrBusy
		}
		data, e := v.Command(ctx, "cat", "lock", id, "--no-lock").Output()
		if e != nil {
			return e
		}
		var l struct {
			Hostname string
			PID      int
		}
		if json.Unmarshal(data, &l) != nil || l.Hostname != host || l.PID <= 1 || l.PID > 2147483647 || !errors.Is(syscall.Kill(l.PID, 0), syscall.ESRCH) {
			return ErrBusy
		}
	}
	if e = v.Command(ctx, "unlock").Run(); e != nil {
		return e
	}
	remaining, e := list()
	if e != nil {
		return e
	}
	if len(strings.Fields(string(remaining))) > 0 {
		return ErrBusy
	}
	slog.Warn("Lock Restic abbandonati recuperati", "node", v.Node, "locks", len(ids))
	return nil
}

type failure struct {
	stage string
	error
}

func (f failure) Unwrap() error { return f.error }

// Diagnostic only emits fixed stage names and classified causes, never paths,
// credentials, SSH command lines or PostgreSQL output.
func Diagnostic(err error) string {
	if err == nil {
		return ""
	}
	stage := "preparazione"
	var f failure
	if errors.As(err, &f) {
		stage = f.stage
	}
	cause := "operazione non riuscita"
	var exit *exec.ExitError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		cause = "tempo esaurito"
	case errors.Is(err, context.Canceled):
		cause = "interruzione"
	case errors.Is(err, ErrBusy):
		cause = ErrBusy.Error()
	case errors.Is(err, os.ErrPermission):
		cause = "accesso negato"
	case errors.Is(err, syscall.ENOSPC):
		cause = "spazio esaurito"
	case errors.As(err, &exit):
		cause = fmt.Sprintf("uscita processo %d", exit.ExitCode())
	case errors.Is(err, ErrBackup):
		cause = ErrBackup.Error()
	}
	return stage + " · " + cause
}
