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
	"app/support/koalasource"
	"app/support/operationlog"
)

var taxonomyImports = db.Table("koala_taxonomy_imports")

type taxonomyRequest struct {
	LanguageID int64   `json:"language_id"`
	FTPKey     *string `json:"-"`
}

type taxonomyClaim struct {
	job     catalogimport.Job
	request taxonomyRequest
	source  koalasource.Source
	token   string
}

func StartTaxonomy(ctx context.Context, actor *models.User, kind string, revision int64, logos bool) (int64, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (int64, error) {
		if kind != catalogimport.Categories && kind != catalogimport.Brands {
			return 0, catalog.Invalid("kind", lang.Get(ctx, "Choose categories or brands."))
		}
		role, err := adminaccess.LockActor(ctx, actor, catalogimport.WritePermission(kind))
		if err != nil {
			return 0, err
		}
		store := services.From(ctx).Koala
		if !store.ModuleEnabled() {
			return 0, catalog.Invalid("source_revision", koalasource.ErrModuleDisabled.Error())
		}
		source, err := store.View(ctx)
		if err != nil {
			return 0, err
		}
		if !source.Configured || source.Revision != revision {
			return 0, catalog.Invalid("source_revision", lang.Get(ctx, "Check the Koala settings and reload the page."))
		}
		var ftpKey *string
		if kind == catalogimport.Brands && logos {
			if !role.Has(adminaccess.MediaWrite) {
				return 0, catalog.Invalid("import_logos", lang.Get(ctx, "You need permission to edit the image library."))
			}
			ftp, err := store.FTP(ctx)
			if errors.Is(err, koalasource.ErrKey) || errors.Is(err, koalasource.ErrNotConfigured) {
				return 0, catalog.Invalid("import_logos", lang.Get(ctx, "Configure the FTPS source before importing logos."))
			}
			if err != nil {
				return 0, err
			}
			ftpKey = new(ftp.Key())
		}
		exists, err := catalogimport.Jobs.WhereEq("source", source.Key()).WhereEq("kind", kind).WhereIn("state", []string{"queued", "running"}).Exists(ctx)
		if err != nil {
			return 0, err
		}
		if exists {
			return 0, catalog.Invalid("kind", lang.Get(ctx, "A batch is already active for this source and type."))
		}
		label := "Koala · Categorie"
		if kind == catalogimport.Brands {
			label = "Koala · Marchi"
		}
		now := date.Now(ctx)
		id, err := catalogimport.Jobs.InsertGetID(ctx, db.Values{"owner_id": actor.ID, "kind": kind, "review_key": rand.Text(),
			"source": source.Key(), "source_label": label, "source_pending": true, "imports_media": ftpKey != nil,
			"currency": "", "price_mode": "", "state": "queued", "created_at": now, "updated_at": now})
		if err != nil {
			return 0, err
		}
		return id, taxonomyImports.Insert(ctx, db.Values{"job_id": id, "language_id": source.LanguageID, "ftp_key": ftpKey})
	})
}

func RunTaxonomy(ctx context.Context) error {
	for range 6 {
		worked, err := advanceTaxonomy(ctx, 0)
		if err != nil || !worked {
			return err
		}
	}
	return nil
}

func advanceTaxonomy(ctx context.Context, jobID int64) (bool, error) {
	claimed, err := claimTaxonomy(ctx, jobID)
	if err != nil || claimed.job.ID == 0 {
		return false, err
	}
	if claimed.token == "" {
		return true, nil
	}
	lease := importLease{taxonomyImports, "job_id", claimed.job.ID}
	return true, lease.run(ctx, claimed.token, func() error {
		if claimed.job.SourcePending {
			return readTaxonomy(ctx, claimed)
		}
		return runBrand(ctx, claimed)
	})
}

func claimTaxonomy(ctx context.Context, jobID int64) (taxonomyClaim, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (taxonomyClaim, error) {
		var claim taxonomyClaim
		if _, err := adminaccess.Roles.LockForUpdate().Find[adminaccess.Role](ctx, models.OwnerRoleID); err != nil {
			return claim, err
		}
		now := date.Now(ctx)
		query := catalogimport.Jobs.WhereIn("kind", []string{catalogimport.Categories, catalogimport.Brands}).WhereIn("state", []string{"queued", "running"}).
			WhereGroup(func(q *db.Query) *db.Query {
				return q.WhereEq("source_pending", true).OrWhereRaw("EXISTS (SELECT 1 FROM catalog_import_items WHERE job_id = catalog_import_jobs.id AND state = ?)", "pending")
			}).
			WhereExists(taxonomyImports.WhereColumn("koala_taxonomy_imports.job_id", "=", "catalog_import_jobs.id").WhereGroup(func(q *db.Query) *db.Query {
				return q.WhereNull("lease_until").OrWhere("lease_until", "<=", now)
			}))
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
		claim.request, err = taxonomyImports.WhereEq("job_id", claim.job.ID).First[taxonomyRequest](ctx)
		if err != nil {
			return claim, err
		}
		source, reason, err := verifyTaxonomy(ctx, job, claim.request)
		if err != nil {
			return claim, err
		}
		if reason != "" {
			return claim, catalogimport.PauseJob(ctx, job, reason)
		}
		claim.source, claim.token = source, rand.Text()
		_, err = taxonomyImports.WhereEq("job_id", job.ID).
			Update(ctx, db.Values{"lease_token": claim.token, "lease_until": now.Add(90 * time.Second)})
		return claim, err
	})
}

func verifyTaxonomy(ctx context.Context, job catalogimport.Job, req taxonomyRequest) (koalasource.Source, string, error) {
	allowed, err := catalogimport.CheckWorker(ctx, job)
	if err != nil || !allowed {
		return koalasource.Source{}, "permission", err
	}
	source, err := services.From(ctx).Koala.Source(ctx)
	if errors.Is(err, koalasource.ErrKey) || errors.Is(err, koalasource.ErrNotConfigured) ||
		(err == nil && (source.Key() != job.Source || source.LanguageID != req.LanguageID)) {
		return source, "source", nil
	}
	return source, "", err
}

func (claim taxonomyClaim) finish(ctx context.Context, operation func(context.Context, catalogimport.Job) error) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		operationlog.Observe(ctx, "koala.taxonomy", claim.job.ID)
		if _, err := adminaccess.Roles.LockForUpdate().Find[adminaccess.Role](ctx, models.OwnerRoleID); err != nil {
			return err
		}
		job, err := catalogimport.Jobs.LockForUpdate().Find[catalogimport.Job](ctx, claim.job.ID)
		if err != nil {
			return err
		}
		lease := taxonomyImports.WhereEq("job_id", job.ID).WhereEq("lease_token", claim.token)
		active, err := lease.Where("lease_until", ">", date.Now(ctx)).Exists(ctx)
		if err != nil || !active {
			return err
		}
		if _, err := lease.Update(ctx, db.Values{"lease_token": nil, "lease_until": nil}); err != nil {
			return err
		}
		if job.Generation != claim.job.Generation || (job.State != "queued" && job.State != "running") {
			return nil
		}
		if _, reason, err := verifyTaxonomy(ctx, job, claim.request); err != nil || reason != "" {
			if err != nil {
				return err
			}
			return catalogimport.PauseJob(ctx, job, reason)
		}
		if job.OwnerID != nil {
			ctx = operationlog.WithActor(ctx, *job.OwnerID)
		}
		return operationlog.Transaction(ctx, func(tx context.Context) error { return operation(tx, job) })
	})
}

func readTaxonomy(ctx context.Context, claim taxonomyClaim) error {
	if claim.job.Kind == catalogimport.Brands {
		brands, err := claim.source.BrandRows(ctx, claim.request.FTPKey != nil)
		var colors []koalasource.BrandColor
		if err == nil {
			colors, err = claim.source.BrandColors(ctx)
		}
		return claim.finish(ctx, func(ctx context.Context, job catalogimport.Job) error {
			if err != nil {
				return taxonomyReadFailure(ctx, job, err)
			}
			return stageBrands(ctx, job, brands, brandColors(colors))
		})
	}
	categories, err := claim.source.Categories(ctx)
	var rows []categoryRow
	var invalid error
	if err == nil {
		rows, invalid = orderCategories(categories)
	}
	return claim.finish(ctx, func(ctx context.Context, job catalogimport.Job) error {
		if err != nil {
			return taxonomyReadFailure(ctx, job, err)
		}
		if invalid != nil {
			return failSnapshot(ctx, job, invalid.Error()+".")
		}
		if err := db.Transaction(ctx, func(ctx context.Context) error { return saveCategories(ctx, job, rows) }); err != nil {
			var validation *web.InputError
			if errors.As(err, &validation) && len(validation.Fields) > 0 && len(validation.Fields[0].Messages) > 0 {
				return failSnapshot(ctx, job, validation.Fields[0].Messages[0])
			}
			return err
		}
		return setTaxonomyState(ctx, job.ID, "completed")
	})
}

func taxonomyReadFailure(ctx context.Context, job catalogimport.Job, err error) error {
	switch {
	case errors.Is(err, koalasource.ErrCategoryLimit), errors.Is(err, koalasource.ErrBrandLimit), errors.Is(err, koalasource.ErrColorLimit):
		return failSnapshot(ctx, job, err.Error())
	case errors.Is(err, koalasource.ErrLanguages):
		return catalogimport.PauseJob(ctx, job, "source_language")
	default:
		return catalogimport.PauseJob(ctx, job, "source_read")
	}
}

func failSnapshot(ctx context.Context, job catalogimport.Job, problem string) error {
	name := "Albero delle categorie"
	if job.Kind == catalogimport.Brands {
		name = "Elenco dei marchi"
	}
	if err := catalogimport.Items.Insert(ctx, db.Values{"job_id": job.ID, "source_id": "catalogo", "model": "", "name": name,
		"state": "failed", "problem": problem, "processed_at": date.Now(ctx)}); err != nil {
		return err
	}
	return setTaxonomyState(ctx, job.ID, "completed")
}

func setTaxonomyState(ctx context.Context, id int64, state string) error {
	_, err := catalogimport.Jobs.WhereEq("id", id).Update(ctx, db.Values{"state": state, "source_pending": false, "updated_at": date.Now(ctx)})
	return err
}
