package checkout

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/models"
	"app/support/cart"
	"app/support/catalog"
	"app/support/offerpricing"
)

const ConfirmSupplier = "confirm_supplier"

func NeedsConfirmation(ctx context.Context, lines []cart.Line) (bool, error) {
	if !offerpricing.Managed(ctx) || len(lines) == 0 {
		return false, nil
	}
	ids := make([]int64, 0, len(lines))
	for _, l := range lines {
		ids = append(ids, l.ProductID)
	}
	return db.Table("shop_offers").WhereIn("product_id", ids).Exists(ctx)
}

func ConfirmAvailability(ctx context.Context, id int64, administrator *models.User, revision *int64) error {
	return retryOrderWrite(ctx, func(ctx context.Context) error {
		actor, err := lockOrderActor(ctx, administrator)
		if err != nil {
			return err
		}
		order, err := Orders.LockForUpdate().Find[Order](ctx, id)
		if err != nil {
			return err
		}
		if revision == nil || *revision != order.CommercialRevision || !order.SupplierPending || order.Status != "placed" || order.PaymentStatus != "pending" {
			return catalog.Invalid("action", "Ordine modificato o non in attesa di conferma. Ricarica la pagina.")
		}
		now := date.Now(ctx)
		if err := db.Table("shop_supplier_confirmations").Insert(ctx, db.Values{"order_id": id, "revision": *revision, "confirmed_at": now, "admin_id": actor.ID}); err != nil {
			return err
		}
		if _, err = Orders.WhereEq("id", id).Update(ctx, db.Values{"supplier_pending": false}); err != nil {
			return err
		}
		if order.Snapshot.V.Payment.Kind == OnlineCheckout {
			n, err := PaymentAttempts.WhereEq("order_id", id).WhereEq("state", "creating").WhereNull("started_at").WhereNull("cancel_requested_at").Update(ctx, db.Values{"next_check_at": now, "expires_at": now.Add(2 * time.Hour)})
			if err != nil {
				return err
			}
			if n != 1 {
				return catalog.Invalid("action", "Tentativo di pagamento non disponibile.")
			}
		}
		return nil
	})
}
