package koalaimport

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/internal/mediaquota"
	"app/models"
	"app/support/adminaccess"
	"app/support/catalogimport"
	"app/support/koalasource"
	"app/support/operationlog"
)

var errMediaLease = errors.New("the Koala image lease is no longer active")

const mediaWorkTimeout = 10 * time.Minute

type mediaWork struct {
	ItemID   int64                               `json:"item_id"`
	Paths    db.JSON[catalogimport.SourceImages] `json:"-"`
	Attempts int                                 `json:"attempts"`
}

type mediaClaim struct {
	job     catalogimport.Job
	request Request
	item    catalogimport.Item
	work    mediaWork
	ftp     koalasource.FTP
	token   string
}

func RunMedia(ctx context.Context) error {
	for range 3 {
		worked, err := AdvanceMedia(ctx, 0)
		if err != nil || !worked {
			return err
		}
	}
	return nil
}

func AdvanceMedia(ctx context.Context, jobID int64) (bool, error) {
	claim, err := claimMedia(ctx, jobID)
	if err != nil || claim.job.ID == 0 {
		return false, err
	}
	if claim.token == "" {
		return true, nil
	}
	lease := importLease{catalogimport.MediaWork, "item_id", claim.item.ID}
	err = lease.run(ctx, claim.token, func() error { return runMediaItem(ctx, claim) })
	if errors.Is(err, errMediaLease) {
		err = nil
	}
	return true, err
}

func readyMedia(now time.Time) *db.Query {
	return catalogimport.MediaWork.WhereEq("state", "pending").Where("available_at", "<=", now).
		WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereNull("lease_until").OrWhere("lease_until", "<=", now)
		})
}

func claimMedia(ctx context.Context, jobID int64) (mediaClaim, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (mediaClaim, error) {
		var claim mediaClaim
		if _, err := adminaccess.Roles.LockForUpdate().Find[adminaccess.Role](ctx, models.OwnerRoleID); err != nil {
			return claim, err
		}
		now := date.Now(ctx)
		ready := readyMedia(now)
		query := catalogimport.Jobs.WhereIn("state", []string{"queued", "running"}).
			WhereExists(ready.WhereColumn("koala_import_media.job_id", "=", "catalog_import_jobs.id"))
		if jobID > 0 {
			query = query.WhereEq("id", jobID)
		}
		job, err := query.OrderBy("updated_at").OrderBy("id").LockForUpdate().First[catalogimport.Job](ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return claim, nil
		}
		if err != nil {
			return claim, err
		}
		claim.job = job
		claim.work, err = ready.WhereEq("job_id", job.ID).OrderBy("available_at").OrderBy("item_id").First[mediaWork](ctx)
		if err != nil {
			return claim, err
		}
		claim.item, err = catalogimport.Items.Find[catalogimport.Item](ctx, claim.work.ItemID)
		if err != nil {
			return claim, err
		}
		var reason string
		claim.request, claim.ftp, reason, err = mediaSource(ctx, job, claim.item)
		if err != nil {
			return claim, err
		}
		if reason != "" {
			return claim, catalogimport.PauseJob(ctx, job, reason)
		}
		claim.token = rand.Text()
		claim.work.Attempts++
		_, err = catalogimport.MediaWork.WhereEq("item_id", claim.item.ID).Update(ctx, db.Values{
			"lease_token": claim.token, "lease_until": now.Add(12 * time.Minute), "attempts": claim.work.Attempts,
		})
		return claim, err
	})
}

func mediaSource(ctx context.Context, job catalogimport.Job, item catalogimport.Item) (Request, koalasource.FTP, string, error) {
	if job.Kind == catalogimport.Brands {
		settings, err := taxonomyImports.WhereEq("job_id", job.ID).First[taxonomyRequest](ctx)
		if err != nil {
			return Request{}, koalasource.FTP{}, "", err
		}
		if _, reason, err := verifyTaxonomy(ctx, job, settings); err != nil || reason != "" {
			return Request{}, koalasource.FTP{}, reason, err
		}
		if item.BrandID == nil {
			return Request{}, koalasource.FTP{}, "", errors.New("lavorazione logo senza marchio associato")
		}
		request := Request{FTPKey: settings.FTPKey, TargetBrandID: *item.BrandID}
		ftp, reason, err := jobFTP(ctx, request)
		return request, ftp, reason, err
	}
	request, err := requests.WhereEq("job_id", job.ID).First[Request](ctx)
	if err != nil {
		return request, koalasource.FTP{}, "", err
	}
	if _, reason, err := verifyRequest(ctx, job, request); err != nil || reason != "" {
		return request, koalasource.FTP{}, reason, err
	}
	ftp, reason, err := jobFTP(ctx, request)
	return request, ftp, reason, err
}

func runMediaItem(ctx context.Context, claim mediaClaim) error {
	work, cancel := context.WithTimeout(ctx, mediaWorkTimeout)
	defer cancel()
	paths, err := claim.missingImages(work)
	if err != nil {
		return errors.Join(err, claim.release(ctx))
	}
	images, warning, err := prepareMedia(work, claim, paths)
	if ctx.Err() != nil || errors.Is(err, errMediaLease) {
		return ctxError(ctx, err)
	}
	if errors.Is(err, koalasource.ErrFTPRead) || errors.Is(err, context.DeadlineExceeded) {
		if claim.work.Attempts < 3 {
			return claim.with(ctx, func(ctx context.Context, _ catalogimport.Job) error {
				_, err := catalogimport.MediaWork.WhereEq("item_id", claim.item.ID).WhereEq("lease_token", claim.token).
					Update(ctx, db.Values{"lease_token": nil, "lease_until": nil, "problem": "Trasferimento interrotto. Nuovo tentativo programmato.",
						"available_at": date.Now(ctx).Add(time.Duration(claim.work.Attempts) * 10 * time.Second)})
				return err
			})
		}
		warning = strings.TrimSpace(warning + " Trasferimento interrotto dopo tre tentativi.")
	} else if errors.Is(err, mediaquota.ErrFull) {
		warning = mediaquota.ErrFull.Error()
	} else if errors.Is(err, mediaquota.ErrPolicy) {
		warning = mediaquota.ErrPolicy.Error()
	} else if errors.Is(err, errMediaBrand) {
		warning = err.Error()
	} else if err != nil {
		return errors.Join(err, claim.release(ctx))
	}
	return claim.with(ctx, func(ctx context.Context, job catalogimport.Job) error {
		count, err := claim.attach(ctx, paths, images)
		if err != nil {
			return err
		}
		state := "completed"
		if warning != "" {
			state = "warning"
			if count == 0 {
				state = "failed"
			}
		}
		if _, err := catalogimport.MediaWork.WhereEq("item_id", claim.item.ID).WhereEq("lease_token", claim.token).
			Update(ctx, db.Values{"state": state, "problem": warning, "paths": db.NewJSON(catalogimport.SourceImages{}),
				"lease_token": nil, "lease_until": nil}); err != nil {
			return err
		}
		return catalogimport.UpdateJobState(ctx, job)
	})
}

func ctxError(ctx context.Context, err error) error {
	if cause := ctx.Err(); cause != nil {
		return cause
	}
	return err
}

func (claim mediaClaim) with(ctx context.Context, operation func(context.Context, catalogimport.Job) error) error {
	stopped := false
	err := db.Transaction(ctx, func(ctx context.Context) error {
		operationlog.Observe(ctx, "koala.media", claim.item.ID)
		if _, err := adminaccess.Roles.LockForUpdate().Find[adminaccess.Role](ctx, models.OwnerRoleID); err != nil {
			return err
		}
		job, err := catalogimport.Jobs.LockForUpdate().Find[catalogimport.Job](ctx, claim.job.ID)
		if err != nil {
			return err
		}
		current, err := catalogimport.MediaWork.WhereEq("item_id", claim.item.ID).WhereEq("lease_token", claim.token).
			Where("lease_until", ">", date.Now(ctx)).Exists(ctx)
		if err != nil {
			return err
		}
		if !current {
			stopped = true
			return nil
		}
		if job.Generation != claim.job.Generation || (job.State != "queued" && job.State != "running") {
			stopped = true
			return claim.release(ctx)
		}
		if _, _, reason, err := mediaSource(ctx, job, claim.item); err != nil || reason != "" {
			if err != nil {
				return err
			}
			stopped = true
			if err := claim.release(ctx); err != nil {
				return err
			}
			return catalogimport.PauseJob(ctx, job, reason)
		}
		return operation(ctx, job)
	})
	if err == nil && stopped {
		return errMediaLease
	}
	return err
}

func (claim mediaClaim) release(ctx context.Context) error {
	_, err := catalogimport.MediaWork.WhereEq("item_id", claim.item.ID).WhereEq("lease_token", claim.token).
		Update(ctx, db.Values{"lease_token": nil, "lease_until": nil})
	return err
}

func NextMedia(ctx context.Context, jobID int64) (*time.Time, error) {
	row, err := catalogimport.MediaWork.WhereEq("job_id", jobID).WhereEq("state", "pending").
		SelectRaw("greatest(available_at, coalesce(lease_until, available_at)) as ready").
		OrderBy("ready").First[struct {
		Ready time.Time `json:"ready"`
	}](ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &row.Ready, err
}
