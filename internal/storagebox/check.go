package storagebox

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"time"
)

type Integrity struct {
	At     time.Time `json:"at"`
	Status string    `json:"status"`
}

var ErrUnconfigured = errors.New("controllo saltato, profilo Storage Box assente o scollegato")

func (m Manager) Check(ctx context.Context) error {
	p, v, e := m.Active()
	if e != nil {
		return e
	}
	if p == nil {
		return ErrUnconfigured
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Hour)
	defer cancel()
	for _, part := range v.Repositories() {
		lock, err := part.Acquire(ctx)
		if err == nil {
			err = part.Command(ctx, "check", "--read-data").Run()
			lock.Close()
		}
		e = errors.Join(e, err)
	}
	report := Integrity{At: time.Now().UTC(), Status: "ok"}
	if e != nil {
		report.Status = "error"
	}
	data, err := json.Marshal(report)
	if err != nil {
		return err
	}
	return errors.Join(e, replaceFile(m.dir(p.ID, "integrity.json"), data))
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
	if e != nil || json.Unmarshal(data, &result) != nil || result.Status != "ok" || result.At.After(now) || now.Sub(result.At) > 36*time.Hour {
		result.Status = "error"
	}
	return &result
}
