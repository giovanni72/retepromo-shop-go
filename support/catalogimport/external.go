package catalogimport

import (
	"context"
	"crypto/rand"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/support/fiscal"
)

type ExternalItem struct {
	Product Product
	Problem string
	Images  *SourceImages
}

type SourceImages struct {
	Main     string   `json:"main"`
	Gallery  []string `json:"gallery"`
	Variants []string `json:"variants"`
}

func CreateExternal(ctx context.Context, source, label string, ownerID int64, settings fiscal.Settings, classID, basisPoints int64, importsMedia bool) (int64, error) {
	now := date.Now(ctx)
	return Jobs.InsertGetID(ctx, db.Values{"owner_id": ownerID, "review_key": rand.Text(), "source": source, "source_label": label,
		"currency": settings.Currency, "price_mode": settings.PriceMode, "tax_class_id": classID, "tax_basis_points": basisPoints,
		"state": "queued", "source_pending": true, "imports_media": importsMedia, "created_at": now, "updated_at": now})
}

func AppendExternal(ctx context.Context, job Job, items []ExternalItem, more bool) error {
	now := date.Now(ctx)
	pending := false
	rows := make([]db.Values, 0, len(items))
	for _, entry := range items {
		product := entry.Product
		values := db.Values{"job_id": job.ID, "source_id": product.SourceID, "model": product.Model, "name": product.Name,
			"payload": nil, "source_images": nil, "processed_at": now, "state": "failed", "problem": entry.Problem, "product_id": nil}
		prior, err := findReceipt(ctx, job.Source, product.SourceID)
		if err != nil {
			return err
		}
		if prior != nil {
			values["state"], values["problem"], values["product_id"] = "skipped", "", prior.ProductID
		} else if entry.Problem == "" {
			values["state"], values["payload"], values["processed_at"] = "pending", db.NewJSON(product), nil
			if entry.Images != nil {
				values["source_images"] = db.NewJSON(*entry.Images)
			}
			pending = true
		}
		rows = append(rows, values)
	}
	if len(rows) > 0 {
		if err := Items.Insert(ctx, rows...); err != nil {
			return err
		}
	}
	state := "completed"
	if more || pending {
		state = "running"
	}
	_, err := Jobs.WhereEq("id", job.ID).Update(ctx, db.Values{"state": state, "source_pending": more, "updated_at": now})
	return err
}

func FinishMediaItem(ctx context.Context, job Job, item Item, product Product, warning, problem string) error {
	if problem != "" {
		if _, err := Items.WhereEq("id", item.ID).Update(ctx, db.Values{"state": "failed", "problem": problem,
			"processed_at": date.Now(ctx), "payload": nil, "source_images": nil, "media_lease_token": nil, "media_lease_until": nil}); err != nil {
			return err
		}
		return updateJobState(ctx, job)
	}
	return processItem(ctx, job, item, product, warning, job.ImportsMedia)
}
