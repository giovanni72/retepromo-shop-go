package koalaimport

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/support/catalog"
	"app/support/catalogimport"
	"app/support/koalasource"
)

var brandReceipts = db.Table("koala_brand_receipts")
var brands = db.Table("catalog_brands")
var errAmbiguousBrand = errors.New("Più marchi locali corrispondono al nome Koala.")

type brandRow struct {
	ID     int64                `json:"id"`
	Name   string               `json:"name"`
	Logo   string               `json:"logo"`
	Colors []catalog.BrandColor `json:"colors,omitempty"`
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

func stageBrands(ctx context.Context, job catalogimport.Job, source []koalasource.Brand, colors map[int64][]catalog.BrandColor) error {
	now := date.Now(ctx)
	rows := make([]db.Values, 0, len(source))
	state := "completed"
	for _, from := range source {
		brand := brandRow{ID: from.ID, Name: plainName(from.Name), Logo: from.Logo, Colors: colors[from.ID]}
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
	item, err := catalogimport.Items.WhereEq("job_id", claim.job.ID).WhereEq("state", "pending").OrderBy("id").First[struct {
		ID      int64             `json:"id"`
		Payload db.JSON[brandRow] `json:"-"`
	}](ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return claim.finish(ctx, catalogimport.UpdateJobState)
	}
	if err != nil {
		return err
	}
	row := item.Payload.V
	return claim.finish(ctx, func(ctx context.Context, job catalogimport.Job) error {
		var local brandResult
		var state string
		err := db.Transaction(ctx, func(ctx context.Context) error {
			var err error
			local, state, err = applyBrand(ctx, job, row)
			return err
		})
		problem := ""
		if err != nil {
			state = "failed"
			switch {
			case errors.Is(err, errAmbiguousBrand):
				problem = err.Error()
			case db.IsUniqueViolation(err):
				problem = "L’indirizzo del marchio Koala è già usato nel catalogo."
			default:
				return err
			}
		}
		var brandID *int64
		if err == nil {
			brandID = &local.ID
			if claim.request.FTPKey != nil && row.Logo != "" && !local.hasLogo() {
				if err := catalogimport.QueueMedia(ctx, job.ID, item.ID, catalogimport.SourceImages{Main: row.Logo}); err != nil {
					return err
				}
			}
		}
		if _, err := catalogimport.Items.WhereEq("id", item.ID).Update(ctx, db.Values{"state": state, "problem": problem,
			"brand_id": brandID, "payload": nil, "processed_at": date.Now(ctx)}); err != nil {
			return err
		}
		return catalogimport.UpdateJobState(ctx, job)
	})
}

func applyBrand(ctx context.Context, job catalogimport.Job, row brandRow) (brandResult, string, error) {
	if _, err := db.Exec(ctx, "LOCK TABLE catalog_brands IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		return brandResult{}, "", err
	}
	local, err := matchingBrand(ctx, job.Source, row)
	if err != nil {
		return brandResult{}, "", err
	}
	changed := false
	if local.ID == 0 {
		local.Slug = referenceSlug(job.Source, row.Name, row.ID)
		id, err := brands.InsertGetID(ctx, db.Values{"name": row.Name, "slug": local.Slug, "active": true})
		if err != nil {
			return brandResult{}, "", err
		}
		if err := catalog.SaveReferenceEnglish(ctx, "catalog_brands", id, &catalog.ReferenceText{Name: row.Name}); err != nil {
			return brandResult{}, "", err
		}
		local.ID, changed = id, true
	}
	if _, err := brandReceipts.InsertOrIgnore(ctx, db.Values{"source": job.Source, "source_id": row.ID, "brand_id": local.ID}); err != nil {
		return brandResult{}, "", err
	}
	owner := &local.ID
	if generalBrand(row.Name) {
		owner = nil
	}
	recolored, err := catalog.SaveBrandColors(ctx, owner, row.Colors)
	if err != nil {
		return brandResult{}, "", err
	}
	state := "skipped"
	if changed || recolored > 0 {
		state = "imported"
	}
	return local, state, nil
}
