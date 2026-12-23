package catalogimport

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/fiscal"
	"app/support/operationlog"
)

var Jobs = db.Table("catalog_import_jobs")
var Items = db.Table("catalog_import_items")
var receipts = db.Table("catalog_import_receipts")

const (
	Products   = "products"
	Categories = "categories"
	Brands     = "brands"
)

var sourcePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
var sourceIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,119}$`)

func ValidSource(value string) bool   { return sourcePattern.MatchString(value) }
func validSourceID(value string) bool { return sourceIDPattern.MatchString(value) }
func IsKoala(job Job) bool            { return strings.HasPrefix(job.Source, "k:") }

type Job struct {
	ID             int64     `json:"id"`
	Kind           string    `json:"kind"`
	OwnerID        *int64    `json:"-"`
	Source         string    `json:"source"`
	SourceLabel    string    `json:"source_label"`
	SourcePending  bool      `json:"source_pending"`
	ImportsMedia   bool      `json:"imports_media"`
	Currency       string    `json:"currency"`
	PriceMode      string    `json:"price_mode"`
	TaxClassID     *int64    `json:"-"`
	TaxBasisPoints *int64    `json:"-"`
	State          string    `json:"state"`
	Generation     int64     `json:"generation"`
	PauseReason    string    `json:"pause_reason"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type Item struct {
	ID              int64                  `json:"id"`
	SourceID        string                 `json:"source_id"`
	Model           string                 `json:"model"`
	Name            string                 `json:"name"`
	State           string                 `json:"state"`
	Problem         string                 `json:"problem"`
	ProductID       *int64                 `json:"product_id"`
	CategoryID      *int64                 `json:"category_id"`
	BrandID         *int64                 `json:"brand_id"`
	ProcessedAt     *time.Time             `json:"processed_at"`
	Payload         *db.JSON[Product]      `json:"-"`
	SourceImages    *db.JSON[SourceImages] `json:"-"`
	MediaLeaseToken *string                `json:"-"`
}

type receipt struct {
	ProductID *int64 `json:"product_id"`
}

func findReceipt(ctx context.Context, source, sourceID string) (*receipt, error) {
	result, err := receipts.WhereEq("source", source).WhereEq("source_id", sourceID).First[receipt](ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &result, err
}

func FindReviewed(ctx context.Context, reviewKey string, ownerID int64) (int64, error) {
	id, err := Jobs.WhereEq("review_key", reviewKey).WhereEq("owner_id", ownerID).Value[int64](ctx, "id")
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

func Enqueue(ctx context.Context, key, source string, ownerID int64, settings fiscal.Settings, reviewed []ReviewRow) (int64, error) {
	now := date.Now(ctx)
	state := "completed"
	for _, entry := range reviewed {
		if entry.State == "pending" {
			state = "queued"
			break
		}
	}
	id, err := Jobs.InsertGetID(ctx, db.Values{"owner_id": ownerID, "review_key": key, "source": source, "currency": settings.Currency,
		"price_mode": settings.PriceMode, "state": state, "created_at": now, "updated_at": now})
	if err != nil {
		return 0, err
	}
	rows := make([]db.Values, 0, len(reviewed))
	for _, row := range reviewed {
		values := db.Values{"job_id": id, "source_id": row.SourceID, "model": row.Model, "name": row.Name,
			"state": row.State, "problem": row.Problem, "product_id": row.ProductID, "payload": nil, "processed_at": nil}
		if row.State == "pending" {
			values["payload"] = db.NewJSON(row.product)
		} else {
			values["processed_at"] = now
		}
		rows = append(rows, values)
	}
	return id, Items.Insert(ctx, rows...)
}

func VisibleJobs(ctx context.Context, userID int64) *db.Query {
	role := adminaccess.Current(ctx)
	if role.Owner() {
		return Jobs
	}
	kinds := []string{}
	for _, kind := range []string{Products, Categories, Brands} {
		if role.Has(WritePermission(kind)) {
			kinds = append(kinds, kind)
		}
	}
	return Jobs.WhereEq("owner_id", userID).WhereIn("kind", kinds)
}

func WritePermission(kind string) adminaccess.Permission {
	switch kind {
	case Categories:
		return adminaccess.CategoriesWrite
	case Brands:
		return adminaccess.BrandsWrite
	default:
		return adminaccess.ProductsImport
	}
}

func SetPaused(ctx context.Context, operator *models.User, id, generation int64, paused bool) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := adminaccess.Roles.LockForUpdate().Find[adminaccess.Role](ctx, models.OwnerRoleID); err != nil {
			return err
		}
		job, err := VisibleJobs(ctx, operator.ID).LockForUpdate().Find[Job](ctx, id)
		if err != nil {
			return err
		}
		if _, err := adminaccess.LockActor(ctx, operator, WritePermission(job.Kind)); err != nil {
			return err
		}
		if job.Generation != generation {
			return catalog.Invalid("generation", lang.Get(ctx, "The batch changed. Reload the page."))
		}
		next, reason := "queued", ""
		if paused {
			if job.State != "queued" && job.State != "running" {
				return catalog.Invalid("generation", lang.Get(ctx, "This batch cannot be paused."))
			}
			next, reason = "paused", "operator"
		} else {
			if job.State != "paused" {
				return catalog.Invalid("generation", lang.Get(ctx, "This batch is not paused."))
			}
			allowed, err := CheckWorker(ctx, job)
			if err != nil {
				return err
			}
			if !allowed {
				return catalog.Invalid("generation", lang.Get(ctx, "The operator who started the batch no longer has a required permission."))
			}
			if conflict, err := activeKoalaConflict(ctx, job); err != nil {
				return err
			} else if conflict {
				return catalog.Invalid("generation", lang.Get(ctx, "A batch is already running for this Koala import."))
			}
			if job.Kind == Products {
				settings, err := fiscal.SettingsTable.SharedLock().Find[fiscal.Settings](ctx, 1)
				if err != nil {
					return err
				}
				matches, err := CheckPricing(ctx, job, settings)
				if err != nil {
					return err
				}
				if !matches {
					return catalog.Invalid("generation", lang.Get(ctx, "The batch tax settings changed. Review a new import."))
				}
			}
		}
		_, err = Jobs.WhereEq("id", job.ID).Update(ctx, db.Values{"state": next, "pause_reason": reason,
			"generation": job.Generation + 1, "updated_at": date.Now(ctx)})
		return err
	})
}

func activeKoalaConflict(ctx context.Context, job Job) (bool, error) {
	if !IsKoala(job) {
		return false, nil
	}
	query := Jobs.WhereEq("source", job.Source).WhereEq("kind", job.Kind).
		Where("id", "<>", job.ID).WhereIn("state", []string{"queued", "running"})
	if job.Kind == Products {
		requests := db.Table("koala_import_requests")
		brand, err := requests.WhereEq("job_id", job.ID).Value[int64](ctx, "brand_id")
		if err != nil {
			return false, err
		}
		query = query.WhereExists(requests.WhereEq("brand_id", brand).WhereColumn("koala_import_requests.job_id", "=", "catalog_import_jobs.id"))
	}
	return query.Exists(ctx)
}

func CheckPricing(ctx context.Context, job Job, settings fiscal.Settings) (bool, error) {
	if job.Currency != settings.Currency || job.PriceMode != settings.PriceMode {
		return false, nil
	}
	if job.TaxClassID == nil {
		return true, nil
	}
	rate, err := BaseTaxRate(ctx, *job.TaxClassID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil && rate == *job.TaxBasisPoints, err
}

func BaseTaxRate(ctx context.Context, classID int64) (int64, error) {
	return db.Table("catalog_tax_classes AS c").Join("catalog_tax_rates AS r", "r.id", "=", "c.rate_id").
		WhereEq("c.id", classID).WhereEq("c.active", true).WhereEq("r.active", true).Value[int64](ctx, "r.basis_points")
}

func Run(ctx context.Context) error {
	return runProducts(ctx, Jobs)
}

func RunLocal(ctx context.Context) error {
	return runProducts(ctx, Jobs.WhereNotLike("source", "k:%", true))
}

func runProducts(ctx context.Context, jobs *db.Query) error {
	for range 20 {
		worked, err := advance(ctx, jobs)
		if err != nil || !worked {
			return err
		}
	}
	return nil
}

func Advance(ctx context.Context, jobID int64) (bool, error) {
	return advance(ctx, Jobs.WhereEq("id", jobID))
}

func advance(ctx context.Context, jobs *db.Query) (bool, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (bool, error) {
		// All mutations take the identity lock before any job lock.
		if _, err := adminaccess.Roles.LockForUpdate().Find[adminaccess.Role](ctx, models.OwnerRoleID); err != nil {
			return false, err
		}
		job, err := jobs.WhereEq("kind", Products).WhereIn("state", []string{"queued", "running"}).
			WhereExists(Items.WhereEq("state", "pending").WhereColumn("catalog_import_items.job_id", "=", "catalog_import_jobs.id")).
			OrderBy("updated_at").OrderBy("id").
			LockForUpdate().First[Job](ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		role, err := workerRole(ctx, job)
		if err != nil {
			return false, err
		}
		if !canRunJob(role, job) {
			return true, PauseJob(ctx, job, "permission")
		}
		settings, err := fiscal.Lock(ctx)
		if err != nil {
			return false, err
		}
		matches, err := CheckPricing(ctx, job, settings)
		if err != nil {
			return false, err
		}
		if !matches {
			return true, PauseJob(ctx, job, "pricing")
		}
		item, err := Items.WhereEq("job_id", job.ID).WhereEq("state", "pending").OrderBy("id").First[Item](ctx)
		if err != nil {
			return false, err
		}
		if err := processItem(ctx, job, item, item.Payload.V, role.Has(adminaccess.MediaRead)); err != nil {
			if errors.Is(err, ErrProductLimit) {
				return true, PauseJob(ctx, job, "product_limit")
			}
			var denied *auth.Denial
			if errors.As(err, &denied) {
				return true, PauseJob(ctx, job, "permission")
			}
			return false, fmt.Errorf("importazione catalogo %d, articolo %d: %w", job.ID, item.ID, err)
		}
		return true, nil
	})
}

func UpdateJobState(ctx context.Context, job Job) error {
	remaining, err := Items.WhereEq("job_id", job.ID).WhereEq("state", "pending").Exists(ctx)
	if err != nil {
		return err
	}
	if !remaining && job.ImportsMedia {
		remaining, err = MediaWork.WhereEq("job_id", job.ID).WhereEq("state", "pending").Exists(ctx)
		if err != nil {
			return err
		}
	}
	state := "completed"
	if remaining || job.SourcePending {
		state = "running"
	}
	_, err = Jobs.WhereEq("id", job.ID).Update(ctx, db.Values{"state": state, "updated_at": date.Now(ctx)})
	return err
}

func CanImportBrandColors(ctx context.Context, job Job) (bool, error) {
	role, err := workerRole(ctx, job)
	return err == nil && role.Has(adminaccess.BrandsWrite), err
}

func CheckWorker(ctx context.Context, job Job) (bool, error) {
	role, err := workerRole(ctx, job)
	return err == nil && canRunJob(role, job), err
}

func canRunJob(role adminaccess.Role, job Job) bool {
	return role.Has(WritePermission(job.Kind)) && (!job.ImportsMedia || role.Has(adminaccess.MediaWrite))
}

func workerRole(ctx context.Context, job Job) (adminaccess.Role, error) {
	if job.OwnerID == nil {
		return adminaccess.Role{}, nil
	}
	user, err := adminaccess.Users.Find[models.User](ctx, *job.OwnerID)
	if errors.Is(err, sql.ErrNoRows) {
		return adminaccess.Role{}, nil
	}
	if err != nil {
		return adminaccess.Role{}, err
	}
	role, err := adminaccess.Load(ctx, &user)
	var denied *auth.Denial
	if errors.As(err, &denied) || errors.Is(err, sql.ErrNoRows) {
		return adminaccess.Role{}, nil
	}
	return role, err
}

func PauseJob(ctx context.Context, job Job, reason string) error {
	_, err := Jobs.WhereEq("id", job.ID).Update(ctx, db.Values{"state": "paused", "pause_reason": reason,
		"generation": job.Generation + 1, "updated_at": date.Now(ctx)})
	return err
}

func processItem(ctx context.Context, job Job, item Item, product Product, canReadMedia bool) error {
	operationlog.Observe(ctx, "catalog.import", item.ID)
	values := db.Values{"processed_at": date.Now(ctx), "payload": nil, "source_images": nil, "media_lease_token": nil, "media_lease_until": nil}
	prior, err := findReceipt(ctx, job.Source, item.SourceID)
	if err != nil {
		return err
	}
	var productID *int64
	if prior != nil {
		productID = prior.ProductID
		values["state"], values["product_id"] = "skipped", prior.ProductID
	} else {
		if job.OwnerID != nil {
			ctx = operationlog.WithActor(ctx, *job.OwnerID)
		}
		id, err := operationlog.TransactionValue(ctx, func(tx context.Context) (int64, error) {
			if err := resolveNamedOptions(tx, &product, nil); err != nil {
				return 0, err
			}
			plan, err := planProduct(tx, product, nil, canReadMedia)
			if err != nil {
				return 0, err
			}
			id, err := createProduct(tx, plan)
			if err != nil {
				return 0, err
			}
			return id, receipts.Insert(tx, db.Values{"source": job.Source, "source_id": item.SourceID, "product_id": id, "received_at": date.Now(tx)})
		})
		if err != nil {
			if problem, ok := importProblem(ctx, err); ok {
				values["state"], values["problem"] = "failed", problem
			} else {
				return err
			}
		} else {
			productID = &id
			values["state"], values["product_id"] = "imported", id
		}
	}
	if _, err := Items.WhereEq("id", item.ID).Update(ctx, values); err != nil {
		return err
	}
	if productID != nil && item.SourceImages != nil {
		paths := item.SourceImages.V
		paths.VariantSKUs = make([]string, len(product.Variants))
		for i, variant := range product.Variants {
			paths.VariantSKUs[i] = variant.SKU
		}
		if err := QueueMedia(ctx, job.ID, item.ID, paths); err != nil {
			return err
		}
	}
	return UpdateJobState(ctx, job)
}
