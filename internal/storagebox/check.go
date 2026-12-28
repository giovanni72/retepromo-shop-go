package storagebox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

type Integrity struct {
	At      time.Time `json:"at"`
	Status  string    `json:"status"`
	Started time.Time `json:"started,omitzero"`
	Parts   [3]int    `json:"parts"`
}

var ErrUnconfigured = errors.New("controllo saltato, profilo Storage Box assente o scollegato")

const checkParts = 12

func (v Repository) Maintenance() (*os.File, error) {
	if !v.Valid() {
		return nil, ErrBackup
	}
	lock, e := os.OpenFile(v.PasswordFile+".maintenance.lock", os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if e != nil {
		return nil, e
	}
	if info, e := lock.Stat(); e != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		lock.Close()
		return nil, ErrBackup
	}
	if e = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		lock.Close()
		if errors.Is(e, syscall.EWOULDBLOCK) {
			return nil, ErrBusy
		}
		return nil, e
	}
	return lock, nil
}

func (m Manager) maintenanceWindow(now time.Time) (bool, error) {
	p := struct{ StartUTC, Window int }{2, 4}
	data, e := os.ReadFile(filepath.Join(m.Home, "shops", "backup-policy.json"))
	if !os.IsNotExist(e) && (e != nil || json.Unmarshal(data, &p) != nil || p.StartUTC < 0 || p.StartUTC > 23 || p.Window < 1 || p.Window > 24) {
		return false, ErrBackup
	}
	// Reserve time for integrity even when full backups are allowed all day.
	return (now.UTC().Hour()+24-p.StartUTC)%24 >= min(12, p.Window), nil
}

func (m Manager) ScheduledCheck(ctx context.Context) error { return m.check(ctx, true) }
func (m Manager) Check(ctx context.Context) error          { return m.check(ctx, false) }

func (m Manager) check(ctx context.Context, scheduled bool) error {
	p, v, e := m.Active()
	if e != nil {
		return e
	}
	if p == nil {
		return ErrUnconfigured
	}
	maintenance, e := v.Maintenance()
	if scheduled && errors.Is(e, ErrBusy) {
		return nil
	}
	if e != nil {
		return e
	}
	defer maintenance.Close()
	file := m.dir(p.ID, "integrity.json")
	var report Integrity
	now := time.Now().UTC()
	if data, err := os.ReadFile(file); err == nil {
		if json.Unmarshal(data, &report) != nil {
			report = Integrity{Status: "error"}
		}
	}
	if scheduled {
		var allowed bool
		allowed, e = m.maintenanceWindow(now)
		if e == nil && (!allowed || report.Status == "ok" && report.Started.IsZero() && !report.At.After(now) && now.Sub(report.At) < 12*time.Hour) {
			return nil
		}
	}
	if !scheduled || report.Started.IsZero() || report.Started.After(now) || now.Sub(report.Started) > 36*time.Hour {
		report.Started = now
		report.Parts = [3]int{}
	}
	if report.Status == "" {
		report.Status = "waiting"
	}
	if e == nil {
		ctx, cancel := context.WithTimeout(ctx, 12*time.Hour)
		defer cancel()
		for {
			e = report.advance(ctx, v)
			if scheduled || e != nil || report.Started.IsZero() {
				break
			}
			select {
			case <-ctx.Done():
				e = ctx.Err()
			case <-time.After(time.Second):
			}
			if e != nil {
				break
			}
		}
	}
	if e != nil {
		report.Status = "error"
	}
	data, err := json.Marshal(report)
	if err != nil {
		return err
	}
	return errors.Join(e, replaceFile(file, data))
}

func (report *Integrity) advance(ctx context.Context, v Repository) error {
	parts := v.Repositories()
	var result error
	complete := true
	for i, part := range parts {
		if report.Parts[i] < 0 || report.Parts[i] > checkParts {
			report.Parts[i] = 0
			return ErrBackup
		}
		if report.Parts[i] == checkParts {
			continue
		}
		budget := 3 * time.Minute
		if i == 0 && v.Split {
			budget = 15 * time.Minute
		}
		err := part.checkPart(ctx, report.Parts[i]+1, budget)
		if err == nil {
			report.Parts[i]++
		} else if !errors.Is(err, errDeferred) {
			result = errors.Join(result, err)
		}
		if report.Parts[i] != checkParts {
			complete = false
		}
	}
	if complete {
		*report = Integrity{At: time.Now().UTC(), Status: "ok"}
	}
	return result
}

var errDeferred = errors.New("deposito occupato, controllo rinviato")

func (v Repository) checkPart(ctx context.Context, part int, budget time.Duration) error {
	wait, cancel := context.WithTimeout(ctx, time.Second)
	lock, e := v.Lock(wait)
	cancel()
	if errors.Is(e, context.DeadlineExceeded) && ctx.Err() == nil {
		return errDeferred
	}
	if e != nil {
		return e
	}
	defer lock.Close()
	ctx, cancel = context.WithTimeout(ctx, budget)
	defer cancel()
	if e = v.recoverLocks(ctx); e != nil {
		return e
	}
	return v.Command(ctx, "check", fmt.Sprintf("--read-data-subset=%d/%d", part, checkParts)).Run()
}

func (m Manager) Integrity(now time.Time) *Integrity {
	p, _, e := m.Active()
	if e != nil {
		return &Integrity{Status: "error"}
	}
	if p == nil {
		return nil
	}
	data, e := os.ReadFile(m.dir(p.ID, "integrity.json"))
	var result Integrity
	if os.IsNotExist(e) && p.Activated != nil && now.Sub(*p.Activated) < 36*time.Hour {
		return &Integrity{Status: "waiting"}
	}
	if e == nil && json.Unmarshal(data, &result) == nil {
		if result.Status == "waiting" && p.Activated != nil && now.Sub(*p.Activated) < 36*time.Hour {
			return &result
		}
		if result.Status == "ok" && !result.At.After(now) && now.Sub(result.At) <= 36*time.Hour {
			return &result
		}
	}
	result.Status = "error"
	return &result
}
