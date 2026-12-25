package koalaimport

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/catalogimport"
	"app/support/fiscal"
	"app/support/koalasource"
	"app/support/operationlog"
)

var requests = db.Table("koala_import_requests")

type Selection struct {
	BrandID          int64   `json:"brand_id"`
	TargetBrandID    int64   `json:"target_brand_id"`
	CategoryIDs      []int64 `json:"category_ids"`
	LegacyCategoryID *int64  `json:"category_id"`
	TaxClassID       int64   `json:"tax_class_id"`
	SourcePriceMode  string  `json:"source_price_mode"`
	ImportImages     bool    `json:"import_images"`
}

type Request struct {
	BrandID         int64            `json:"brand_id"`
	TargetBrandID   int64            `json:"target_brand_id"`
	CategoryIDs     db.JSON[[]int64] `json:"category_ids"`
	SourcePriceMode string           `json:"source_price_mode"`
	JobID           int64            `json:"job_id"`
	LanguageID      int64            `json:"language_id"`
	Cursor          int64            `json:"cursor"`
	LeaseToken      *string          `json:"-"`
	FTPKey          *string          `json:"-"`
}

func Start(ctx context.Context, actor *models.User, source koalasource.Settings, brand koalasource.Brand, selection Selection) (int64, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (int64, error) {
		role, err := adminaccess.LockActor(ctx, actor, adminaccess.ProductsImport)
		if err != nil {
			return 0, err
		}
		var ftpKey *string
		if selection.ImportImages {
			if !role.Has(adminaccess.MediaWrite) {
				return 0, catalog.Invalid("import_images", lang.Get(ctx, "You need permission to edit the image library."))
			}
			ftp, err := services.From(ctx).Koala.FTP(ctx)
			if errors.Is(err, koalasource.ErrNotConfigured) || errors.Is(err, koalasource.ErrKey) {
				return 0, catalog.Invalid("import_images", lang.Get(ctx, "Configure the FTPS source before importing images."))
			}
			if err != nil {
				return 0, err
			}
			ftpKey = new(ftp.Key())
		}
		current, err := services.From(ctx).Koala.View(ctx)
		if err != nil {
			return 0, err
		}
		if !current.Configured || current.Revision != source.Revision {
			return 0, catalog.Invalid("brand_id", lang.Get(ctx, "The Koala source changed. Reload the brands."))
		}
		settings, err := fiscal.Lock(ctx)
		if err != nil {
			return 0, err
		}
		if settings.Currency != source.Currency {
			return 0, catalog.Invalid("brand_id", lang.Get(ctx, "The Koala source currency differs from the store currency."))
		}
		fields := catalog.ProductFields{BrandID: &selection.TargetBrandID, CategoryIDs: catalog.CategorySet(selection.CategoryIDs, selection.LegacyCategoryID), TaxClassID: &selection.TaxClassID}
		if err := catalog.ValidateProductReferences(ctx, &fields, true); err != nil {
			if selection.TargetBrandID > 0 {
				var reason *web.InputError
				if errors.As(err, &reason) && len(reason.Fields) > 0 && reason.Fields[0].Field == "brand_id" {
					return 0, catalog.Invalid("target_brand_id", lang.Get(ctx, "Choose an active local brand."))
				}
			}
			return 0, err
		}
		rate, err := catalogimport.BaseTaxRate(ctx, selection.TaxClassID)
		if err != nil {
			return 0, err
		}
		key := source.Key()
		existing, err := requests.Join("catalog_import_jobs AS j", "j.id", "=", "koala_import_requests.job_id").
			WhereEq("j.source", key).WhereEq("koala_import_requests.brand_id", brand.ID).
			WhereIn("j.state", []string{"queued", "running"}).Exists(ctx)
		if err != nil {
			return 0, err
		}
		if existing {
			return 0, catalog.Invalid("brand_id", lang.Get(ctx, "A batch is already active for this Koala brand."))
		}
		jobID, err := catalogimport.CreateExternal(ctx, key, "Koala · "+brand.Name, actor.ID, settings, selection.TaxClassID, rate, selection.ImportImages)
		if err != nil {
			return 0, err
		}
		err = requests.Insert(ctx, db.Values{"job_id": jobID, "brand_id": brand.ID, "target_brand_id": selection.TargetBrandID,
			"category_ids": db.NewJSON(fields.CategoryIDs), "ftp_key": ftpKey,
			"source_price_mode": selection.SourcePriceMode, "language_id": source.LanguageID})
		return jobID, err
	})
}

type claim struct {
	readColors bool
	job        catalogimport.Job
	request    Request
	source     koalasource.Source
	token      string
}

func Run(ctx context.Context) error {
	for range 3 {
		worked, err := readPage(ctx, 0)
		if err != nil || !worked {
			return err
		}
	}
	return nil
}

func readPage(ctx context.Context, jobID int64) (bool, error) {
	reserved, err := claimPage(ctx, jobID)
	if err != nil || reserved.job.ID == 0 {
		return false, err
	}
	if reserved.token == "" {
		return true, nil
	}
	lease := importLease{requests, "job_id", reserved.job.ID}
	return true, lease.run(ctx, reserved.token, func() error {
		page, sourceErr := reserved.source.Page(ctx, reserved.request.BrandID, reserved.request.Cursor, reserved.job.ImportsMedia)
		var colors productPalette
		if sourceErr == nil && reserved.readColors && len(page.Rows) > 0 {
			colors, sourceErr = readProductPalette(ctx, reserved.source, reserved.request.BrandID, page.Rows)
		}
		items := make([]catalogimport.ExternalItem, 0, len(page.Rows))
		for _, raw := range page.Rows {
			items = append(items, normalize(raw, reserved.job, reserved.request))
		}
		return commitPage(ctx, reserved, items, colors, page.NextCursor, page.HasMore, sourceErr)
	})
}

func claimPage(ctx context.Context, jobID int64) (claim, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (claim, error) {
		var current claim
		if _, err := adminaccess.Roles.LockForUpdate().Find[adminaccess.Role](ctx, models.OwnerRoleID); err != nil {
			return current, err
		}
		now := date.Now(ctx)
		query := catalogimport.Jobs.WhereEq("source_pending", true).WhereIn("state", []string{"queued", "running"}).
			WhereNotExists(catalogimport.Items.WhereEq("state", "pending").WhereColumn("catalog_import_items.job_id", "=", "catalog_import_jobs.id")).
			WhereExists(requests.WhereColumn("koala_import_requests.job_id", "=", "catalog_import_jobs.id").
				WhereGroup(func(q *db.Query) *db.Query {
					return q.WhereNull("lease_until").OrWhere("lease_until", "<=", now)
				}))
		if jobID > 0 {
			query = query.WhereEq("id", jobID)
		}
		job, err := query.OrderBy("updated_at").OrderBy("id").LockForUpdate().First[catalogimport.Job](ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return current, nil
		}
		if err != nil {
			return current, err
		}
		current.job = job
		current.request, err = requests.WhereEq("job_id", job.ID).First[Request](ctx)
		if err != nil {
			return current, err
		}
		source, reason, err := verifyRequest(ctx, job, current.request)
		if err != nil {
			return current, err
		}
		if reason != "" {
			return current, catalogimport.PauseJob(ctx, job, reason)
		}

		current.readColors, err = catalogimport.CanImportBrandColors(ctx, job)
		if err != nil {
			return current, err
		}
		current.source, current.token = source, rand.Text()
		_, err = requests.WhereEq("job_id", job.ID).Update(ctx, db.Values{"lease_token": current.token, "lease_until": now.Add(90 * time.Second)})
		return current, err
	})
}

func commitPage(ctx context.Context, reserved claim, items []catalogimport.ExternalItem, colors productPalette, cursor int64, more bool, sourceErr error) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		operationlog.Observe(ctx, "koala.page", reserved.job.ID)
		if _, err := adminaccess.Roles.LockForUpdate().Find[adminaccess.Role](ctx, models.OwnerRoleID); err != nil {
			return err
		}
		job, err := catalogimport.Jobs.LockForUpdate().Find[catalogimport.Job](ctx, reserved.job.ID)
		if err != nil {
			return err
		}
		row := requests.WhereEq("job_id", job.ID).WhereEq("lease_token", reserved.token)
		released, err := row.Update(ctx, db.Values{"lease_token": nil, "lease_until": nil})
		if err != nil || released == 0 || !job.SourcePending || job.Generation != reserved.job.Generation ||
			(job.State != "queued" && job.State != "running") {
			return err
		}
		_, reason, err := verifyRequest(ctx, job, reserved.request)
		if err != nil {
			return err
		}
		if reason != "" {
			return catalogimport.PauseJob(ctx, job, reason)
		}
		if sourceErr != nil {
			if errors.Is(sourceErr, koalasource.ErrLanguages) {
				return catalogimport.PauseJob(ctx, job, "source_language")
			}
			return catalogimport.PauseJob(ctx, job, "source_read")
		}
		if len(colors.brand)+len(colors.general) > 0 {
			allowed, err := catalogimport.CanImportBrandColors(ctx, job)
			if err != nil {
				return err
			}
			if allowed {
				if _, err := catalog.SaveBrandColors(ctx, nil, colors.general); err != nil {
					return err
				}
				if _, err := catalog.SaveBrandColors(ctx, &reserved.request.TargetBrandID, colors.brand); err != nil {
					return err
				}
			}
		}
		if err := catalogimport.AppendExternal(ctx, job, items, more); err != nil {
			return err
		}
		_, err = requests.WhereEq("job_id", job.ID).Update(ctx, db.Values{"cursor": cursor})
		return err
	})
}

func verifyRequest(ctx context.Context, job catalogimport.Job, req Request) (koalasource.Source, string, error) {
	allowed, err := catalogimport.CheckWorker(ctx, job)
	if err != nil || !allowed {
		return koalasource.Source{}, "permission", err
	}
	settings, err := fiscal.Lock(ctx)
	if err != nil {
		return koalasource.Source{}, "", err
	}
	matches, err := catalogimport.CheckPricing(ctx, job, settings)
	if err != nil || !matches {
		return koalasource.Source{}, "pricing", err
	}
	source, err := services.From(ctx).Koala.Source(ctx)
	if errors.Is(err, koalasource.ErrNotConfigured) || errors.Is(err, koalasource.ErrKey) ||
		(err == nil && (source.Key() != job.Source || source.LanguageID != req.LanguageID || source.Currency != job.Currency)) {
		return koalasource.Source{}, "source", nil
	}
	if err == nil && req.FTPKey != nil {
		if _, reason, err := jobFTP(ctx, req); err != nil || reason != "" {
			return koalasource.Source{}, reason, err
		}
	}
	return source, "", err
}

func jobFTP(ctx context.Context, req Request) (koalasource.FTP, string, error) {
	ftp, err := services.From(ctx).Koala.FTP(ctx)
	if errors.Is(err, koalasource.ErrNotConfigured) || errors.Is(err, koalasource.ErrKey) ||
		(err == nil && (req.FTPKey == nil || ftp.Key() != *req.FTPKey)) {
		return koalasource.FTP{}, "ftp_source", nil
	}
	return ftp, "", err
}

func RunContent(ctx context.Context, job catalogimport.Job, budget time.Duration) (bool, error) {
	deadline := time.Now().Add(budget)
	for {
		var worked bool
		var err error
		if job.Kind == catalogimport.Products {
			worked, err = catalogimport.Advance(ctx, job.ID)
			if err == nil && !worked {
				worked, err = readPage(ctx, job.ID)
			}
		} else {
			worked, err = advanceTaxonomy(ctx, job.ID)
		}
		if err != nil || !worked {
			return false, err
		}
		if !time.Now().Before(deadline) {
			return true, nil
		}
	}
}
