package suppliers

import (
	"context"
	"database/sql"
	"errors"
	"go.laravel.com/db"
	"slices"
	"time"
)

var Pending = []string{"queued", "previewing", "applying"}

func Step(ctx context.Context, id int64) (bool, error) {
	r, err := Runs.Find[Run](db.Writer(ctx), id)
	if err != nil {
		return false, err
	}
	if !slices.Contains(Pending, r.State) {
		return false, nil
	}
	if err = Authorize(ctx, r.Actor); err != nil {
		return false, r.progress(ctx, "failed", r.Cursor, r.Total, err.Error())
	}
	active, err := Sources.WhereEq("id", r.Supplier).Value[bool](ctx, "active")
	if err != nil {
		return false, err
	}
	if !active {
		return false, nil
	}
	switch r.State {
	case "queued":
		err = r.acquire(ctx)
	case "previewing":
		err = r.preview(ctx)
	case "applying":
		err = r.apply(ctx)
	default:
		return false, nil
	}
	if err != nil {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		msg := err.Error()
		var e interface{ SQLState() string }
		if errors.As(err, &e) {
			msg = "Dati non validi o conflitto nel catalogo (" + e.SQLState() + ")"
		}
		return false, r.progress(ctx, "failed", r.Cursor, r.Total, msg)
	}
	return true, nil
}
func Control(ctx context.Context, id int64, command string) error {
	r, err := Runs.LockForUpdate().Find[Run](ctx, id)
	if err != nil {
		return err
	}
	state := ""
	switch command {
	case "confirm":
		if r.State == "review" && r.Total > 0 {
			state = "applying"
		}
	case "pause":
		for _, v := range Pending {
			if r.State == v {
				state = "paused_" + v
			}
		}
	case "resume":
		for _, v := range Pending {
			if r.State == "paused_"+v {
				state = v
			}
		}
	case "cancel":
		if r.State != "completed" && r.State != "partial" {
			state = "cancelled"
		}
	}
	if state == "" {
		return errors.New("operazione non consentita nello stato corrente")
	}
	return r.progress(ctx, state, r.Cursor, r.Total, r.Message)
}

type Profile struct {
	ID        int64            `json:"id"`
	Name      string           `json:"name"`
	Actor     int64            `json:"actor"`
	Operation string           `json:"operation"`
	Options   db.JSON[Options] `json:"options"`
	Frequency int              `json:"frequency"`
	Automatic bool             `json:"automatic"`
	Next      *time.Time       `json:"next_at" db:"next_at"`
}

func Schedule(ctx context.Context) error {
	if !Enabled(ctx) {
		return nil
	}
	_, err := db.Exec(ctx, "DELETE FROM supplier_snapshots WHERE created_at<now()-interval '30 days' AND run_id IN (SELECT id FROM supplier_runs WHERE state IN ('completed','cancelled','partial','failed'))")
	if err != nil {
		return err
	}
	return db.Transaction(ctx, func(tx context.Context) error {
		profile, err := Profiles.WhereRaw("frequency>0 AND next_at<=now() AND supplier IN (SELECT id FROM suppliers WHERE active)").OrderBy("next_at").LockForUpdate().First[Profile](tx)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		busy, err := Runs.WhereEq("operation", profile.Operation).WhereRaw("state NOT IN ('completed','cancelled','partial','failed')").Exists(tx)
		if err != nil {
			return err
		}
		if !busy {
			if e := Authorize(tx, profile.Actor); e != nil {
				_, err = Profiles.WhereEq("id", profile.ID).Update(tx, db.Values{"frequency": 0, "next_at": nil})
				return err
			}
			if _, err = Start(tx, profile.Actor, profile.Operation, profile.Options.V, nil, profile.Automatic); err != nil {
				return err
			}
		}
		_, err = Profiles.WhereEq("id", profile.ID).Update(tx, db.Values{"next_at": time.Now().Add(time.Duration(profile.Frequency) * time.Minute)})
		return err
	})
}
