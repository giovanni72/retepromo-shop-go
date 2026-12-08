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
	Main             string   `json:"main"`
	Gallery          []string `json:"gallery"`
	Variants         []string `json:"variants"`
	VariantSKUs      []string `json:"variant_skus,omitempty"`
	TruncatedGallery bool     `json:"truncated_gallery,omitempty"`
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
	known := make(map[string]*int64, len(items))
	if len(items) > 0 {
		ids := make([]string, 0, len(items))
		for _, entry := range items {
			ids = append(ids, entry.Product.SourceID)
		}
		found, err := receipts.WhereEq("source", job.Source).WhereIn("source_id", ids).
			Select("source_id", "product_id").Get[struct {
			SourceID  string `json:"source_id"`
			ProductID *int64 `json:"product_id"`
		}](ctx)
		if err != nil {
			return err
		}
		for _, entry := range found {
			known[entry.SourceID] = entry.ProductID
		}
	}
	rows := make([]db.Values, 0, len(items))
	for _, entry := range items {
		product := entry.Product
		values := db.Values{"job_id": job.ID, "source_id": product.SourceID, "model": product.Model, "name": product.Name,
			"payload": nil, "source_images": nil, "processed_at": now, "state": "failed", "problem": entry.Problem, "product_id": nil}
		prior, received := known[product.SourceID]
		if received && (entry.Images == nil || prior == nil) {
			values["state"], values["problem"], values["product_id"] = "skipped", "", prior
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

var MediaWork = db.Table("koala_import_media")

func QueueMedia(ctx context.Context, jobID, itemID int64, paths SourceImages) error {
	_, err := MediaWork.InsertOrIgnore(ctx, db.Values{"item_id": itemID, "job_id": jobID,
		"paths": db.NewJSON(paths), "available_at": date.Now(ctx)})
	return err
}
