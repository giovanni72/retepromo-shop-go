package checkout

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"app/models"
	"app/support/cart"
	"app/support/catalog"
)

func receiveReturn(ctx context.Context, o Order, c *ReturnCase, admin *models.User, in ReturnChange) error {
	if len(in.Lines) != len(c.Items.V) {
		return returnError(ctx, "Check the items received.")
	}
	credits := map[cart.ItemKey]StockMovement{}
	details := []string{}
	for i, q := range in.Lines {
		l := &c.Items.V[i]
		if q.Position != l.Position || q.Quantity < 0 || q.Quantity > l.Approved-l.Received || q.Resell < 0 || q.Resell > q.Quantity {
			return returnError(ctx, "Check received and resalable quantities.")
		}
		if q.Quantity == 0 {
			continue
		}
		l.Received += q.Quantity
		l.Resell += q.Resell
		details = append(details, fmt.Sprintf("%s · ricevuti %d, rivendibili %d, non rivendibili %d", l.Code, q.Quantity, q.Resell, q.Quantity-q.Resell))
		if !l.Managed || q.Resell == 0 {
			continue
		}
		key := o.Snapshot.V.Lines[l.Position].Key()
		m := credits[key]
		m.Code, m.ItemKey, m.Revision, m.Kind, m.Source = l.Code, key, o.CommercialRevision, "credit", stockRefunded
		m.Quantity += q.Resell
		credits[key] = m
	}
	if len(details) == 0 {
		return returnError(ctx, "Enter at least one unit received.")
	}
	event, err := recordReturnEvent(ctx, o, c.ID, admin, "receive", strings.TrimSpace("Rientro registrato\n"+strings.Join(details, "\n")+"\n"+in.Message), false, nil)
	if err != nil {
		return err
	}
	movements := []StockMovement{}
	for _, key := range slices.SortedFunc(maps.Keys(credits), compareMerchandise) {
		m := credits[key]
		if _, err := catalog.ProductForUpdate(ctx, key.ProductID); err != nil {
			return returnError(ctx, "Item unavailable for restocking. Check the catalogue.")
		}
		stock, err := updateStock(ctx, key, m.Quantity)
		if err != nil {
			return returnError(ctx, "Restocking failed. Check the variant and stock limit.")
		}
		m.StockAfter, m.ReturnEventID = &stock, &event
		movements = append(movements, m)
	}
	if !c.incomplete() {
		c.Stage = "refund"
	}
	return writeStockMovements(ctx, o.ID, movements)
}
