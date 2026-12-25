package suppliers

import (
	"app/internal/supplierconnectors/camac"
	"app/internal/supplierconnectors/gor"
	"app/internal/supplierconnectors/koala"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"slices"
	"strings"
	"time"
)

var Pending = []string{"queued", "previewing", "applying"}

func Step(ctx context.Context, id int64) (bool, error) {
	r, err := Runs.Find[Run](db.Writer(ctx), id)
	if err != nil {
		return false, err
	}
	if !slices.Contains(Pending, r.State) || r.RetryAt != nil && r.RetryAt.After(time.Now()) {
		return false, nil
	}
	if r.Supplier != "camac" && r.Supplier != "innova" && !gor.Supported(r.Supplier) && !koala.Supported(r.Supplier) {
		return false, r.progress(ctx, "failed", r.Cursor, r.Total, "Connettore non disponibile")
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
		msg := strings.TrimSpace(err.Error())
		r.Retryable = temporary(msg)
		if r.Attempts < 3 && r.Retryable {
			delay := time.Minute << r.Attempts
			_, e := Runs.WhereEq("id", r.ID).WhereEq("state", r.State).Update(ctx, db.Values{"retry_at": time.Now().Add(delay), "attempts": r.Attempts + 1, "message": fmt.Sprintf(lang.Get(ctx, "Temporary error. Retrying in %d min."), int(delay.Minutes())), "updated_at": db.Raw("now()")})
			return false, e
		}
		var e interface{ SQLState() string }
		if errors.As(err, &e) {
			msg = "Dati non validi o conflitto nel catalogo (" + e.SQLState() + ")"
		}
		return false, r.progress(ctx, "failed", r.Cursor, r.Total, msg)
	}
	return true, nil
}
func temporary(msg string) bool {
	return strings.Contains(msg, "Risorsa Innova non disponibile") || strings.Contains(msg, "risposta Camac vuota, incompleta") || strings.Contains(msg, camac.ErrConnection.Error()) || strings.Contains(msg, "Camac HTTP 429") || strings.Contains(msg, "Camac HTTP 5") || strings.Contains(msg, "modulo Fornitori non raggiungibile") || strings.Contains(msg, "risposta del modulo incompleta")
}

func Control(ctx context.Context, id int64, command string) error {
	return ControlFor(ctx, "camac", id, command)
}
func ControlFor(ctx context.Context, supplier string, id int64, command string) error {
	r, err := Runs.WhereEq("supplier", supplier).LockForUpdate().Find[Run](ctx, id)
	if err != nil {
		return err
	}
	state := ""
	switch command {
	case "retry":
		if r.State == "failed" && r.Retryable && time.Since(r.Updated) < 24*time.Hour {
			newer, e := Runs.WhereEq("supplier", r.Supplier).WhereEq("operation", r.Operation).WhereRaw("id>?", id).Exists(ctx)
			if e != nil {
				return e
			}
			if !newer {
				state = "queued"
				r.Message = "Ripresa acquisizione"
			}
		}
	case "confirm", "confirm_mass":
		if command == "confirm_mass" && !r.MassOutlet {
			return errors.New("operazione non consentita nello stato corrente")
		}
		if r.MassOutlet && command != "confirm_mass" {
			return errors.New("conferma straordinaria outlet richiesta")
		}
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
		if slices.Contains(Pending, r.State) || strings.HasPrefix(r.State, "paused_") || r.State == "review" {
			state = "cancelled"
		}
	}
	if state == "" {
		return errors.New("operazione non consentita nello stato corrente")
	}
	return r.progress(ctx, state, r.Cursor, r.Total, r.Message)
}

type Profile struct {
	Supplier   string           `json:"supplier"`
	Suspension string           `json:"suspension"`
	ID         int64            `json:"id"`
	Name       string           `json:"name"`
	Actor      int64            `json:"actor"`
	Operation  string           `json:"operation"`
	Options    db.JSON[Options] `json:"options"`
	Frequency  int              `json:"frequency"`
	Automatic  bool             `json:"automatic"`
	Next       *time.Time       `json:"next_at" db:"next_at"`
}

func Schedule(ctx context.Context) error {
	if !Enabled(ctx) {
		return nil
	}
	_, err := db.Exec(ctx, `
 UPDATE supplier_runs SET retryable=false WHERE retryable AND updated_at<=now()-interval '24 hours';
 DELETE FROM supplier_snapshots WHERE run_id IN (SELECT id FROM supplier_runs WHERE state IN ('completed','cancelled','partial','failed') AND NOT retryable);
 DELETE FROM supplier_proposals WHERE run_id IN (SELECT id FROM supplier_runs WHERE state IN ('completed','cancelled','partial','failed'));
 DELETE FROM supplier_changes WHERE ctid IN (SELECT c.ctid FROM supplier_changes c JOIN supplier_runs r ON r.id=c.run_id WHERE r.state IN ('completed','cancelled','partial','failed') AND r.updated_at<now()-interval '90 days' LIMIT 5000);
 `)
	if err != nil {
		return err
	}
	for range 20 {
		suspended := false
		err = db.Transaction(ctx, func(tx context.Context) error {
			ids := []string{"camac", "innova", "roly", "stamina"}
			for id := range koala.Remotes {
				if id == "siggi" || id == "toptex" {
					continue
				}
				ids = append(ids, id)
			}
			profile, err := Profiles.WhereIn("supplier", ids).WhereRaw("frequency>0 AND next_at<=now() AND supplier IN (SELECT id FROM suppliers WHERE active)").OrderBy("next_at").LockForUpdate().First[Profile](tx)
			if errors.Is(err, sql.ErrNoRows) {
				return nil
			}
			if err != nil {
				return err
			}
			busy, err := Runs.WhereEq("profile_id", profile.ID).WhereIn("state", Pending).Exists(tx)
			if err != nil {
				return err
			}
			if !busy {
				reason := Authorize(tx, profile.Actor)
				if reason == nil {
					reason = ValidateFor(profile.Supplier, profile.Operation, profile.Options.V, false, profile.Automatic)
				}
				if reason != nil {
					suspended = true
					_, err = Profiles.WhereEq("id", profile.ID).Update(tx, db.Values{"frequency": 0, "next_at": nil, "suspension": reason.Error()})
					return err
				}
				id, e := StartFor(tx, profile.Supplier, profile.Actor, profile.Operation, profile.Options.V, false, profile.Automatic)
				if e != nil {
					return e
				}
				if _, e = Runs.WhereEq("id", id).Update(tx, db.Values{"profile_id": profile.ID}); e != nil {
					return e
				}

			}
			_, err = Profiles.WhereEq("id", profile.ID).Update(tx, db.Values{"next_at": time.Now().Add(time.Duration(profile.Frequency) * time.Minute)})
			return err
		})

		if err != nil || !suspended {
			return err
		}
	}
	return nil
}
