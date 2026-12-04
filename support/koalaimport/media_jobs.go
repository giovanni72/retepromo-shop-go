package koalaimport

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalogimport"
	"app/support/koalasource"
	"app/support/media"
)

var errMediaLease = errors.New("the Koala image lease is no longer active")

type mediaClaim struct {
	job     catalogimport.Job
	request Request
	item    catalogimport.Item
	token   string
}

func RunMedia(ctx context.Context) error {
	for range 3 {
		reserved, err := claimMedia(ctx)
		if err != nil || reserved.job.ID == 0 {
			return err
		}
		if reserved.token == "" {
			continue
		}
		if err := runMediaItem(ctx, reserved); err != nil && !errors.Is(err, errMediaLease) {
			return err
		}
	}
	return nil
}

func claimMedia(ctx context.Context) (mediaClaim, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (mediaClaim, error) {
		var claim mediaClaim
		if _, err := adminaccess.Roles.LockForUpdate().Find[adminaccess.Role](ctx, models.OwnerRoleID); err != nil {
			return claim, err
		}
		now := date.Now(ctx)
		ready := catalogimport.Items.WhereEq("state", "pending").WhereNotNull("source_images").WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereNull("media_lease_until").OrWhere("media_lease_until", "<=", now)
		})
		busy := catalogimport.Items.Where("media_lease_until", ">", now).
			WhereColumn("catalog_import_items.job_id", "=", "catalog_import_jobs.id")
		job, err := catalogimport.Jobs.WhereEq("kind", catalogimport.Products).WhereEq("imports_media", true).WhereIn("state", []string{"queued", "running"}).
			WhereExists(ready.WhereColumn("catalog_import_items.job_id", "=", "catalog_import_jobs.id")).WhereNotExists(busy).
			OrderBy("updated_at").OrderBy("id").LockForUpdate().First[catalogimport.Job](ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return claim, nil
		}
		if err != nil {
			return claim, err
		}
		claim.job = job
		claim.request, err = requests.WhereEq("job_id", job.ID).First[Request](ctx)
		if err != nil {
			return claim, err
		}
		if _, reason, err := verifyRequest(ctx, job, claim.request); err != nil || reason != "" {
			if err != nil {
				return claim, err
			}
			return claim, catalogimport.PauseJob(ctx, job, reason)
		}
		claim.item, err = ready.WhereEq("job_id", job.ID).OrderBy("id").First[catalogimport.Item](ctx)
		if err != nil {
			return claim, err
		}
		claim.token = rand.Text()
		_, err = catalogimport.Items.WhereEq("id", claim.item.ID).Update(ctx, db.Values{
			"media_lease_token": claim.token, "media_lease_until": now.Add(12 * time.Minute),
		})
		return claim, err
	})
}

func runMediaItem(ctx context.Context, claim mediaClaim) error {
	work, cancel := context.WithTimeout(ctx, 10*time.Minute)
	images, warning, err := prepareMedia(work, claim)
	cancel()
	if ctx.Err() != nil || errors.Is(err, errMediaLease) {
		return err
	}
	if errors.Is(err, koalasource.ErrFTPRead) || errors.Is(err, errMediaBrand) {
		reason := "ftp_read"
		if errors.Is(err, errMediaBrand) {
			reason = "target_brand"
		}
		return claim.with(ctx, func(ctx context.Context, job catalogimport.Job) error {
			if err := claim.release(ctx); err != nil {
				return err
			}
			return catalogimport.PauseJob(ctx, job, reason)
		})
	}
	if err != nil && !errors.Is(err, koalasource.ErrFTPImageInvalid) && !errors.Is(err, context.DeadlineExceeded) {
		return errors.Join(err, claim.release(ctx))
	}
	return claim.with(ctx, func(ctx context.Context, job catalogimport.Job) error {
		if errors.Is(err, context.DeadlineExceeded) {
			return catalogimport.FinishMediaItem(ctx, job, claim.item, claim.item.Payload.V, "", "Il trasferimento delle immagini del prodotto ha superato 10 minuti.")
		}
		if err != nil {
			return catalogimport.FinishMediaItem(ctx, job, claim.item, claim.item.Payload.V, "", err.Error())
		}
		product := attachImages(claim.item.Payload.V, claim.item.SourceImages.V, images)
		return catalogimport.FinishMediaItem(ctx, job, claim.item, product, warning, "")
	})
}

func (claim mediaClaim) with(ctx context.Context, operation func(context.Context, catalogimport.Job) error) error {
	stopped := false
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := adminaccess.Roles.LockForUpdate().Find[adminaccess.Role](ctx, models.OwnerRoleID); err != nil {
			return err
		}
		job, err := catalogimport.Jobs.LockForUpdate().Find[catalogimport.Job](ctx, claim.job.ID)
		if err != nil {
			return err
		}
		current, err := catalogimport.Items.WhereEq("id", claim.item.ID).WhereEq("media_lease_token", claim.token).
			Where("media_lease_until", ">", date.Now(ctx)).Exists(ctx)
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
		if _, reason, err := verifyRequest(ctx, job, claim.request); err != nil || reason != "" {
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
	_, err := catalogimport.Items.WhereEq("id", claim.item.ID).WhereEq("media_lease_token", claim.token).
		Update(ctx, db.Values{"media_lease_token": nil, "media_lease_until": nil})
	return err
}

func attachImages(product catalogimport.Product, paths catalogimport.SourceImages, images map[string]int64) catalogimport.Product {
	if id := images[paths.Main]; id != 0 {
		product.ImageKey = new(media.Reference{MediaID: &id}.Value())
	}
	seen := map[int64]bool{0: true, images[paths.Main]: true}
	gallery := []string{}
	for _, path := range paths.Gallery {
		if id := images[path]; !seen[id] {
			gallery = append(gallery, media.Reference{MediaID: &id}.Value())
			seen[id] = true
		}
	}
	if len(gallery) > 0 {
		product.Gallery = &gallery
	}
	for i, path := range paths.Variants {
		if id := images[path]; id != 0 {
			product.Variants[i].ImageKey = new(media.Reference{MediaID: &id}.Value())
		}
	}
	return product
}
