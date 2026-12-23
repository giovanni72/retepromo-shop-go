package products

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/catalogimport"
	"app/support/fiscal"
	"app/support/operationlog"
)

const ImportLimit = catalogimport.PayloadLimit

type importRequest struct {
	Payload  string `json:"payload"`
	Token    string `json:"import_token"`
	Currency string `json:"currency"`
	Source   string `json:"source"`
}

type importToken struct {
	Digest    [32]byte
	Summary   [32]byte
	ReviewKey string
	AdminID   int64
	PriceMode string
	Currency  string
	Source    string
	ExpiresAt time.Time
}

func ImportPage(r *web.Request) *web.Response {
	settings, err := fiscal.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	choices, err := catalog.Choices(r)
	if err != nil {
		return web.Fail(err)
	}
	options, err := catalog.Options(r, nil, true)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Catalog/Import", inertia.Props{"priceMode": settings.PriceMode, "currency": settings.Currency, "references": choices, "options": options})
}

func ImportPreview(r *web.Request) *web.Response {
	input, err := r.Bind[importRequest]()
	if err != nil {
		return web.Fail(err)
	}
	input.Source = strings.ToLower(strings.TrimSpace(input.Source))
	if input.Source != "" && !catalogimport.ValidSource(input.Source) {
		return web.Invalid("source", lang.Get(r, "Use up to 64 characters between letters, numbers and dashes for the source."))
	}
	var token importToken
	var rows []catalogimport.ReviewRow
	err = db.Transaction(r, func(ctx context.Context) error {
		role, err := adminaccess.CheckActor(ctx, adminaccess.ProductsImport)
		if err != nil {
			return err
		}
		settings, err := fiscal.SettingsTable.SharedLock().Find[fiscal.Settings](ctx, 1)
		if err != nil {
			return err
		}
		if input.Currency != "" && input.Currency != settings.Currency {
			return catalog.Invalid("payload", lang.Get(r, "The currency has changed. Reload the page and recheck the amounts."))
		}
		rows, err = catalogimport.Review(ctx, input.Payload, input.Source, role.Has(adminaccess.MediaRead))
		if err != nil {
			return err
		}
		token = importToken{Digest: sha256.Sum256([]byte(input.Payload)), Summary: importSummary(rows), ReviewKey: rand.Text(),
			AdminID: models.CurrentUser(r).ID, PriceMode: settings.PriceMode, Currency: settings.Currency, Source: input.Source,
			ExpiresAt: date.Now(ctx).Add(15 * time.Minute)}
		return nil
	})
	if err != nil {
		return web.Fail(err)
	}
	signed, err := crypt.Encrypt(r, token)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"summary": rows, "token": signed}).WithHeader("Cache-Control", "no-store")
}

func ImportStore(r *web.Request) *web.Response {
	input, err := r.Bind[importRequest]()
	if err != nil {
		return web.Fail(err)
	}
	input.Source = strings.ToLower(strings.TrimSpace(input.Source))
	actor := models.CurrentUser(r)
	review, err := crypt.Decrypt[importToken](r, input.Token)
	if err != nil || review.Digest != sha256.Sum256([]byte(input.Payload)) || review.AdminID != actor.ID ||
		review.Source != input.Source || !date.Now(r).Before(review.ExpiresAt) {
		return web.Invalid("payload", lang.Get(r, "The content has changed or the preview has expired. Check again."))
	}
	var jobID int64
	var count int
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		role, err := adminaccess.LockActor(ctx, actor, adminaccess.ProductsImport)
		if err != nil {
			return err
		}
		if review.Source != "" {
			existing, findErr := catalogimport.FindReviewed(ctx, review.ReviewKey, actor.ID)
			if findErr != nil || existing != 0 {
				jobID = existing
				return findErr
			}
		}
		settings, err := fiscal.Lock(ctx)
		if err != nil {
			return err
		}
		if settings.PriceMode != review.PriceMode || settings.Currency != review.Currency {
			return catalog.Invalid("payload", lang.Get(r, "The currency or the price mode has changed. Check again the import."))
		}
		rows, err := catalogimport.Review(ctx, input.Payload, review.Source, role.Has(adminaccess.MediaRead))
		if err != nil {
			return err
		}
		if importSummary(rows) != review.Summary {
			return catalog.Invalid("payload", lang.Get(r, "The catalogue has changed. Check a new preview."))
		}
		if review.Source != "" {
			jobID, err = catalogimport.Enqueue(ctx, review.ReviewKey, review.Source, actor.ID, settings, rows)
			return err
		}
		count = len(rows)
		return catalogimport.CreateReviewed(ctx, rows)
	})
	if db.IsUniqueViolation(err) {
		return web.Invalid("payload", lang.Get(r, "A code or address was used by another product. Check import again."))
	}
	if err != nil {
		return web.Fail(err)
	}
	if jobID != 0 {
		return web.RedirectRoute("catalog.import.jobs.show", "job", jobID)
	}
	inertia.Flash(r, "toast", fmt.Sprintf(lang.Get(r, "Products imported as drafts: %d."), count))
	return web.RedirectRoute("catalog.products")
}

func importSummary(rows []catalogimport.ReviewRow) [32]byte {
	encoded, _ := json.Marshal(rows)
	return sha256.Sum256(encoded)
}
