package koalaimport

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"path"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/support/catalog"
	"app/support/catalogimport"
	"app/support/koalasource"
	"app/support/media"
)

var brandReceipts = db.Table("koala_brand_receipts")
var brands = db.Table("catalog_brands")
var errAmbiguousBrand = errors.New("Più marchi locali corrispondono al nome Koala.")

type brandRow struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Logo string `json:"logo"`
}

type brandResult struct {
	ID      int64   `json:"id"`
	Slug    string  `json:"slug"`
	LogoURL *string `json:"logo_key" db:"logo_key"`
	MediaID *int64  `json:"logo_media_id" db:"logo_media_id"`
}

func (b brandResult) hasLogo() bool {
	return (b.LogoURL != nil && *b.LogoURL != "") || b.MediaID != nil
}

type brandLogo struct {
	file     media.File
	original []byte
	copies   media.Copies
}

func stageBrands(ctx context.Context, job catalogimport.Job, source []koalasource.Brand) error {
	now := date.Now(ctx)
	rows := make([]db.Values, 0, len(source))
	state := "completed"
	for _, from := range source {
		brand := brandRow{ID: from.ID, Name: plainName(from.Name), Logo: from.Logo}
		values := db.Values{"job_id": job.ID, "source_id": strconv.FormatInt(brand.ID, 10), "name": brand.Name,
			"model": "", "state": "failed", "problem": "Il marchio sorgente contiene campi non validi.", "processed_at": now, "payload": nil}
		if brand.ID > 0 && (catalog.ReferenceText{Name: brand.Name}).Validate("") == nil {
			values["state"], values["problem"], values["processed_at"], values["payload"] = "pending", "", nil, db.NewJSON(brand)
			state = "running"
		}
		rows = append(rows, values)
	}
	if len(rows) > 0 {
		if err := catalogimport.Items.Insert(ctx, rows...); err != nil {
			return err
		}
	}
	return setTaxonomyState(ctx, job.ID, state)
}

func matchingBrand(ctx context.Context, source string, row brandRow) (brandResult, error) {
	id, err := brandReceipts.WhereEq("source", source).WhereEq("source_id", row.ID).Value[int64](ctx, "brand_id")
	if err == nil {
		return brands.Find[brandResult](ctx, id)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return brandResult{}, err
	}
	matches, err := brands.WhereGroup(func(q *db.Query) *db.Query {
		return q.WhereRaw("lower(name) = lower(?)", row.Name).OrWhereRaw(
			"EXISTS (SELECT 1 FROM catalog_brands_translations WHERE entity_id = catalog_brands.id AND lower(name) = lower(?))", row.Name)
	}).OrderBy("id").Limit(2).Get[brandResult](ctx)
	if err != nil || len(matches) == 0 {
		return brandResult{}, err
	}
	if len(matches) > 1 {
		return brandResult{}, errAmbiguousBrand
	}
	return matches[0], nil
}

func runBrand(ctx context.Context, claim taxonomyClaim) error {
	var prepared brandLogo
	item, err := catalogimport.Items.WhereEq("job_id", claim.job.ID).WhereEq("state", "pending").OrderBy("id").First[struct {
		ID      int64             `json:"id"`
		Payload db.JSON[brandRow] `json:"-"`
	}](ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return claim.finish(ctx, func(ctx context.Context, job catalogimport.Job) error {
			return setTaxonomyState(ctx, job.ID, "completed")
		})
	}
	if err != nil {
		return err
	}
	row := item.Payload.V
	var prepErr error
	if claim.request.FTPKey != nil && row.Logo != "" {
		prepared, prepErr = prepareBrandLogo(ctx, claim, row)
	}
	err = claim.finish(ctx, func(ctx context.Context, job catalogimport.Job) error {
		if errors.Is(prepErr, koalasource.ErrFTPRead) {
			return catalogimport.PauseJob(ctx, job, "ftp_read")
		}
		if prepErr != nil && !errors.Is(prepErr, errAmbiguousBrand) &&
			!errors.Is(prepErr, koalasource.ErrFTPImageInvalid) && !errors.Is(prepErr, koalasource.ErrFTPFileMissing) {
			return prepErr
		}
		state, problem, id := "skipped", "", int64(0)
		if err := db.Transaction(ctx, func(ctx context.Context) error {
			var err error
			id, state, err = applyBrand(ctx, claim, row, &prepared, prepErr)
			return err
		}); err != nil {
			state, id = "failed", 0
			switch {
			case errors.Is(err, errAmbiguousBrand), errors.Is(err, koalasource.ErrFTPImageInvalid), errors.Is(err, koalasource.ErrFTPFileMissing):
				problem = err.Error()
			case db.IsUniqueViolation(err):
				problem = "L’indirizzo del marchio Koala è già usato nel catalogo."
			default:
				return err
			}
		}
		var brandID *int64
		if id != 0 {
			brandID = &id
		}
		if _, err := catalogimport.Items.WhereEq("id", item.ID).Update(ctx, db.Values{"state": state, "problem": problem,
			"brand_id": brandID, "payload": nil, "processed_at": date.Now(ctx)}); err != nil {
			return err
		}
		pending, err := catalogimport.Items.WhereEq("job_id", job.ID).WhereEq("state", "pending").Exists(ctx)
		if err != nil {
			return err
		}
		next := "completed"
		if pending {
			next = "running"
		}
		return setTaxonomyState(ctx, job.ID, next)
	})
	return errors.Join(err, prepared.file.RemoveUnregistered(ctx))
}

func prepareBrandLogo(ctx context.Context, claim taxonomyClaim, row brandRow) (brandLogo, error) {
	var logo brandLogo
	current, err := matchingBrand(ctx, claim.job.Source, row)
	if err != nil || current.hasLogo() {
		return logo, err
	}
	raw, err := claim.ftp.Download(ctx, row.Logo)
	if err != nil {
		if errors.Is(err, koalasource.ErrFTPFileMissing) {
			return logo, fmt.Errorf("%w · %s", err, row.Logo)
		}
		return logo, err
	}
	file, copies, err := media.InspectImage(ctx, bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		if ctx.Err() != nil {
			return logo, ctx.Err()
		}
		return logo, koalasource.ErrFTPImageInvalid
	}
	return brandLogo{file: file, original: raw, copies: copies}, nil
}

func applyBrand(ctx context.Context, claim taxonomyClaim, row brandRow, logo *brandLogo, failedLogo error) (int64, string, error) {
	if _, err := db.Exec(ctx, "LOCK TABLE catalog_brands IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		return 0, "", err
	}
	local, err := matchingBrand(ctx, claim.job.Source, row)
	if err != nil {
		return 0, "", err
	}
	if failedLogo != nil && !local.hasLogo() {
		return 0, "", failedLogo
	}
	changed := false
	if local.ID == 0 {
		local.Slug = referenceSlug(claim.job.Source, row.Name, row.ID)
		id, err := brands.InsertGetID(ctx, db.Values{"name": row.Name, "slug": local.Slug, "active": true})
		if err != nil {
			return 0, "", err
		}
		if err := catalog.SaveReferenceEnglish(ctx, "catalog_brands", id, &catalog.ReferenceText{Name: row.Name}); err != nil {
			return 0, "", err
		}
		local.ID, changed = id, true
	}
	if !local.hasLogo() && len(logo.original) != 0 {
		if err := applyBrandLogo(ctx, claim.ftp.Key(), local, row.Logo, logo); err != nil {
			return 0, "", err
		}
		changed = true
	}
	if _, err := brandReceipts.InsertOrIgnore(ctx, db.Values{"source": claim.job.Source, "source_id": row.ID, "brand_id": local.ID}); err != nil {
		return 0, "", err
	}
	state := "skipped"
	if changed {
		state = "imported"
	}
	return local.ID, state, nil
}

func applyBrandLogo(ctx context.Context, key string, local brandResult, sourcePath string, logo *brandLogo) error {
	id, err := reusableImage(ctx, key, local.ID, sourcePath)
	if err != nil {
		return err
	}
	if id == 0 {
		file := &logo.file
		file.FolderID, err = imageFolder(ctx, local.Slug, local.ID, sourcePath)
		if err != nil {
			return err
		}
		file.Name, file.StorageKey, file.CreatedAt = path.Base(sourcePath), rand.Text(), date.Now(ctx)
		if err := file.Register(ctx, bytes.NewReader(logo.original), logo.copies); err != nil {
			return err
		}
		id = file.ID
		if err := saveImageReceipt(ctx, key, local.ID, sourcePath, id); err != nil {
			return err
		}
	}
	_, err = brands.WhereEq("id", local.ID).Update(ctx, db.Values{"logo_media_id": id, "logo_key": nil})
	return err
}
