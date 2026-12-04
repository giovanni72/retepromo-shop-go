package media

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
)

type MaintenanceKind string

const (
	MaintenancePurge   MaintenanceKind = "purge"
	MaintenanceRepair  MaintenanceKind = "repair"
	MaintenanceRebuild MaintenanceKind = "rebuild"
	MaintenanceClear   MaintenanceKind = "clear"
)

func (kind MaintenanceKind) Valid() bool {
	switch kind {
	case MaintenancePurge, MaintenanceRepair, MaintenanceRebuild, MaintenanceClear:
		return true
	default:
		return false
	}
}

type MaintenanceRun struct {
	ID               int64           `json:"id"`
	Kind             MaintenanceKind `json:"kind"`
	State            string          `json:"state"`
	CreatedAt        time.Time       `json:"created_at"`
	CompletedAt      *time.Time      `json:"completed_at"`
	MaxFileID        int64           `json:"-"`
	CursorID         int64           `json:"-"`
	LeaseUntil       *time.Time      `json:"-"`
	Changed          int             `json:"changed"`
	Skipped          int             `json:"skipped"`
	Failed           int             `json:"failed"`
	LastFailedFileID *int64          `json:"last_failed_file_id"`
	OwnerID          *int64          `json:"-"`
}

var maintenanceRuns = db.Table("media_maintenance_runs")
var activeMaintenance = maintenanceRuns.WhereIn("state", []string{"queued", "running"})

var ErrMaintenanceActive = errors.New("manutenzione già in corso")

func LatestMaintenance(ctx context.Context) (*MaintenanceRun, error) {
	run, err := inLibrary(ctx, maintenanceRuns).OrderByDesc("id").First[MaintenanceRun](db.Writer(ctx))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &run, err
}

func StartMaintenance(ctx context.Context, kind MaintenanceKind, authorize func(context.Context) error) (MaintenanceRun, error) {
	if !kind.Valid() || (LibraryOwner(ctx) != 0 && kind != MaintenancePurge) {
		return MaintenanceRun{}, errors.New("operazione di manutenzione sconosciuta")
	}
	return db.TransactionValue(ctx, func(ctx context.Context) (MaintenanceRun, error) {
		if err := authorize(ctx); err != nil {
			return MaintenanceRun{}, err
		}
		root, err := LibraryRoot(ctx, true)
		if err != nil {
			return MaintenanceRun{}, err
		}
		if _, err := LibraryFolders(ctx).LockForUpdate().Find[Folder](ctx, root); err != nil {
			return MaintenanceRun{}, err
		}
		active, err := inLibrary(ctx, activeMaintenance).LockForUpdate().First[MaintenanceRun](ctx)
		if err == nil {
			if active.Kind == kind {
				return active, nil
			}
			return MaintenanceRun{}, ErrMaintenanceActive
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return MaintenanceRun{}, err
		}
		created := date.Now(ctx)
		last, err := LibraryFiles(ctx).Max[*int64](ctx, "id")
		if err != nil {
			return MaintenanceRun{}, err
		}
		var maxID int64
		if last != nil {
			maxID = *last
		}
		values := db.Values{"kind": kind, "created_at": created, "max_file_id": maxID}
		if owner := LibraryOwner(ctx); owner != 0 {
			values["owner_id"] = owner
		}
		id, err := maintenanceRuns.InsertGetID(ctx, values)
		if err != nil {
			return MaintenanceRun{}, err
		}
		return maintenanceRuns.Find[MaintenanceRun](ctx, id)
	})
}

func claimMaintenance(ctx context.Context, token string) (MaintenanceRun, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (MaintenanceRun, error) {
		now := date.Now(ctx)
		run, err := activeMaintenance.WhereRaw("(lease_until IS NULL OR lease_until <= ?)", now).
			OrderBy("id").LockForUpdate().First[MaintenanceRun](ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return MaintenanceRun{}, nil
		}
		if err != nil {
			return MaintenanceRun{}, err
		}
		_, err = activeMaintenance.WhereEq("id", run.ID).Update(ctx, db.Values{
			"state": "running", "lease_token": token, "lease_until": now.Add(2 * time.Minute),
		})
		return run, err
	})
}

func RunMaintenance(ctx context.Context) error {
	token := rand.Text()
	run, err := claimMaintenance(ctx, token)
	if err != nil || run.ID == 0 {
		return err
	}
	var owner int64
	if run.OwnerID != nil {
		owner = *run.OwnerID
	}
	ctx = WithLibraryOwner(ctx, owner)
	owned := activeMaintenance.WhereEq("id", run.ID).WhereEq("lease_token", token)
	batch, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	for range 16 {
		if batch.Err() != nil {
			break
		}
		query := LibraryFiles(ctx).WhereGt("id", run.CursorID).WhereLe("id", run.MaxFileID)
		if run.Kind == MaintenancePurge {
			query = query.WhereLe("trashed_at", run.CreatedAt)
		} else {
			query = query.WhereNull("trashed_at").WhereEq("purging", false).WhereGt("width", 0).WhereGt("height", 0)
		}
		file, err := query.Select("id").OrderBy("id").First[File](db.Writer(ctx))
		if errors.Is(err, sql.ErrNoRows) {
			_, err = owned.Update(ctx, db.Values{
				"state": "completed", "completed_at": date.Now(ctx), "lease_token": nil, "lease_until": nil,
			})
			return err
		}
		if err != nil {
			return err
		}
		// Once selected, finish this image even if the batch's time slice expires.
		item, stop := context.WithTimeout(ctx, 30*time.Second)
		changed, err := maintainFile(item, run, file.ID)
		stop()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		run.CursorID = file.ID
		switch {
		case err != nil:
			run.Failed++
			run.LastFailedFileID = &file.ID
			slog.ErrorContext(ctx, "Manutenzione immagine", "operazione", run.Kind, "file", file.ID, "errore", err)
		case changed:
			run.Changed++
		default:
			run.Skipped++
		}
		rows, err := owned.Update(ctx, db.Values{
			"cursor_id": run.CursorID, "changed": run.Changed, "skipped": run.Skipped,
			"failed": run.Failed, "last_failed_file_id": run.LastFailedFileID,
		})
		if err != nil || rows == 0 {
			return err
		}
	}
	_, err = owned.Update(ctx, db.Values{"lease_token": nil, "lease_until": nil})
	return err
}

func maintainFile(ctx context.Context, run MaintenanceRun, id int64) (bool, error) {
	if run.Kind == MaintenancePurge {
		err := purgeTrashed(ctx, id, &run.CreatedAt, nil)
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, ErrNotInTrash) || errors.Is(err, ErrInUse) {
			return false, nil
		}
		return err == nil, err
	}
	changed, err := maintainResponsive(ctx, id, run.Kind)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return changed > 0, err
}
