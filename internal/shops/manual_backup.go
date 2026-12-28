package shops

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"sync"
	"time"

	"app/internal/storagebox"
	"github.com/jackc/pgx/v5"
)

const manualSchema = `CREATE TABLE public.managed_manual_backup(
 actor bigint PRIMARY KEY, id text UNIQUE NOT NULL, domain text NOT NULL,
 restore boolean NOT NULL, archive text NOT NULL, state text NOT NULL, stage text NOT NULL,
 started timestamptz NOT NULL DEFAULT now())`

type ManualBackup struct {
	ID      string    `json:"id"`
	Domain  string    `json:"domain"`
	Restore bool      `json:"restore"`
	Archive string    `json:"archive"`
	State   string    `json:"state"`
	Stage   string    `json:"stage"`
	Started time.Time `json:"started"`
}

type manualOperation struct {
	sync.Mutex
	actor   int64
	current ManualBackup
	cancel  context.CancelFunc
}

func (n *Network) LastBackup(ctx context.Context, actor int64) (ManualBackup, error) {
	m := &n.manual
	m.Lock()
	defer m.Unlock()
	if m.actor == actor && m.cancel != nil {
		return m.current, nil
	}
	var b ManualBackup
	e := n.registry.QueryRow(ctx, `SELECT id,domain,restore,archive,state,stage,started FROM managed_manual_backup WHERE actor=$1`, actor).Scan(&b.ID, &b.Domain, &b.Restore, &b.Archive, &b.State, &b.Stage, &b.Started)
	if errors.Is(e, pgx.ErrNoRows) {
		return b, nil
	}
	return b, e
}

func (n *Network) CancelBackup(actor int64, id string) bool {
	m := &n.manual
	m.Lock()
	defer m.Unlock()
	if m.cancel == nil || m.actor != actor || m.current.ID != id {
		return false
	}
	m.current.Stage = "Arresto richiesto"
	m.cancel()
	return true
}

func (n *Network) StartBackup(ctx context.Context, actor int64, domain, ref, archive string, restore bool) (ManualBackup, error) {
	host, e := Domain(domain)
	centralSelection := domain == "@central" && restore && selection.MatchString(archive)
	if !centralSelection && (e != nil || host != domain) {
		return ManualBackup{}, ErrDomain
	}
	if actor <= 0 || (restore && archive == "") || (!restore && ref == "") {
		return ManualBackup{}, ErrDomain
	}
	if !restore {
		archive = ""
	}
	b := ManualBackup{ID: rand.Text(), Domain: domain, Restore: restore, Archive: archive, State: "running", Stage: "Preparazione"}
	m := &n.manual
	m.Lock()
	defer m.Unlock()
	if m.cancel != nil || n.life.Err() != nil {
		return ManualBackup{}, storagebox.ErrBusy
	}
	e = n.registry.QueryRow(ctx, `INSERT INTO managed_manual_backup(actor,id,domain,restore,archive,state,stage)
 VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(actor) DO UPDATE SET id=excluded.id,domain=excluded.domain,restore=excluded.restore,archive=excluded.archive,state=excluded.state,stage=excluded.stage,started=now() RETURNING started`, actor, b.ID, domain, restore, archive, b.State, b.Stage).Scan(&b.Started)
	if e != nil {
		return ManualBackup{}, e
	}
	// The network holds the exclusive registry lease. Never pass the web request or password to the worker.
	job, cancel := context.WithTimeout(n.life, 12*time.Hour)
	m.current, m.actor, m.cancel = b, actor, cancel
	n.tasks.Go(func() {
		defer cancel()
		job = storagebox.WithProgress(job, func(stage string) {
			m.Lock()
			defer m.Unlock()
			if job.Err() == nil {
				m.current.Stage = stage
			}
		})
		n.runManual(job, b, ref, actor)
	})
	return b, nil
}

func (n *Network) runManual(ctx context.Context, b ManualBackup, ref string, actor int64) {
	var err error
	if b.Restore {
		b.Stage = "Ripristino completato"
		if selection.MatchString(b.Archive) {
			err = n.recoverSelection(ctx, b, actor)
			b.Stage = "Ripristino isolato completato"
		} else {
			err = n.Restore(ctx, b.Domain, b.Archive, actor)
		}
	} else {
		b.Stage = "Copia completata"
		b.Archive, err = n.Snapshot(ctx, b.Domain, ref, actor)
	}
	b.State = "done"
	if err != nil {
		b.State = "failed"
		b.Stage = storagebox.Diagnostic(errors.Join(err, ctx.Err()))
		if errors.Is(ctx.Err(), context.Canceled) {
			b.State = "interrupted"
		}
		if errors.Is(err, errTarget) {
			b.Stage = errTarget.Error()
		}
		if errors.Is(err, ErrRestart) {
			b.Stage = "Riavvio del negozio fallito"
			if b.Archive != "" {
				b.Stage = "Copia creata, riavvio del negozio fallito"
			}
		}
		n.Record(b.Domain, actor, "Operazione manuale interrotta", b.Stage)
	}
	m := &n.manual
	finish, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	if _, e := n.registry.Exec(finish, `UPDATE managed_manual_backup SET state=$2,stage=$3,archive=$4 WHERE id=$1`, b.ID, b.State, b.Stage, b.Archive); e != nil {
		slog.Error("Esito backup manuale non persistito", "domain", b.Domain)
	}
	m.Lock()
	m.current, m.cancel = b, nil
	m.Unlock()
}
