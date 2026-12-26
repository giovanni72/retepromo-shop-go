package checkout

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"

	"app/mails"
	"app/support/adminaccess"
	"app/support/cart"
	"app/support/catalog"
	"app/support/coupons"
	"app/support/fiscal"
	"app/support/operationlog"
)

type AdminReview struct {
	DraftID   int64
	Revision  int64
	AdminID   int64
	Digest    string
	ExpiresAt time.Time
}

type StockChange struct {
	cart.ItemKey
	Delta int `json:"delta"`
}

type CommercialRevision struct {
	AdminID   *int64                 `json:"admin_id"`
	Previous  *db.JSON[Snapshot]     `json:"previous"`
	Snapshot  db.JSON[Snapshot]      `json:"snapshot"`
	Stock     db.JSON[[]StockChange] `json:"stock_changes" db:"stock_changes"`
	Reason    string                 `json:"reason"`
	Revision  int64                  `json:"revision"`
	CreatedAt time.Time              `json:"created_at"`
}

func PreviewAdminDraft(ctx context.Context, draft AdminDraft) (Snapshot, error) {
	plan, err := prepareDraft(ctx, draft)
	if err != nil {
		return Snapshot{}, err
	}
	return db.TransactionValue(ctx, func(ctx context.Context) (Snapshot, error) {
		settings, err := fiscal.SettingsTable.SharedLock().Find[fiscal.Settings](ctx, 1)
		if err != nil {
			return Snapshot{}, err
		}
		order, err := previousOrder(ctx, draft, false)
		if err != nil {
			return Snapshot{}, err
		}
		if order.ID == 0 && draft.Details.V.CustomerID != nil {
			if err := adminaccess.Require(ctx, adminaccess.CustomersRead); err != nil {
				return Snapshot{}, err
			}
		}
		debits, err := orderStockDebits(ctx, order, false)
		if err != nil {
			return Snapshot{}, err
		}
		return draftSnapshot(ctx, draft.ID, draft.Details.V, order, settings, debits, plan)
	})
}

func PublishAdminDraft(ctx context.Context, review AdminReview, reason string, emailCustomer bool) (int64, error) {
	before, err := AdminDrafts.Find[AdminDraft](db.Writer(ctx), review.DraftID)
	if err != nil {
		return 0, err
	}
	var plan cart.PrintPlan
	if before.PublishedOrderID == nil && before.Revision == review.Revision {
		plan, err = prepareDraft(ctx, before)
		if err != nil {
			return 0, err
		}
	}
	verify := func(writer context.Context, id int64) (bool, error) {
		published, err := AdminDrafts.WhereEq("id", review.DraftID).WhereEq("revision", review.Revision).WhereEq("published_order_id", id).Exists(writer)
		if err != nil || !published {
			return false, err
		}
		return CommercialHistory.WhereEq("order_id", id).WhereEq("draft_id", review.DraftID).WhereEq("admin_id", review.AdminID).Exists(writer)
	}
	return confirmedOrder(ctx, verify, func(ctx context.Context) (int64, error) {
		operationlog.Observe(ctx, "orders.publish", review.DraftID)
		settings, err := fiscal.SettingsTable.SharedLock().Find[fiscal.Settings](ctx, 1)
		if err != nil {
			return 0, err
		}
		draft, err := AdminDrafts.LockForUpdate().Find[AdminDraft](ctx, review.DraftID)
		if err != nil {
			return 0, err
		}
		if draft.PublishedOrderID != nil {
			return *draft.PublishedOrderID, nil
		}
		if draft.Revision != review.Revision || !date.Now(ctx).Before(review.ExpiresAt) {
			return 0, invalidDraft(ctx)
		}
		order, err := previousOrder(ctx, draft, true)
		if err != nil {
			return 0, err
		}
		details := draft.Details.V
		if order.ID == 0 && details.CustomerID != nil {
			if err := adminaccess.Require(ctx, adminaccess.CustomersRead); err != nil {
				return 0, err
			}
			_, err := db.Table("customers").WhereEq("active", true).WhereEq("id", *details.CustomerID).SharedLock().Value[int64](ctx, "id")
			if errors.Is(err, sql.ErrNoRows) {
				return 0, catalog.Invalid("details.customer_id", lang.Get(ctx, "The selected customer is no longer active."))
			}
			if err != nil {
				return 0, err
			}
		}
		debits, err := orderStockDebits(ctx, order, true)
		if err != nil {
			return 0, err
		}
		if err := lockDraftProducts(ctx, details.Lines, debits); err != nil {
			return 0, err
		}
		if order.ID == 0 && details.CouponCode != "" {
			if _, err := coupons.Coupons.WhereEq("code", details.CouponCode).LockForUpdate().Value[int64](ctx, "id"); err != nil && !errors.Is(err, sql.ErrNoRows) {
				return 0, err
			}
		}
		snapshot, err := draftSnapshot(ctx, draft.ID, details, order, settings, debits, plan)
		if err != nil {
			return 0, err
		}
		digest, err := snapshot.Digest()
		if err != nil {
			return 0, err
		}
		if digest != review.Digest {
			return 0, staleReview(ctx)
		}
		nextRevision, source := int64(0), stockConfirmed
		if order.ID != 0 {
			nextRevision, source = order.CommercialRevision+1, stockRevised
		}
		changes, movements, err := applyOrderStock(ctx, debits, snapshot.Lines, nextRevision, source)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, catalog.Invalid("review", lang.Get(ctx, "Stock could not be updated for one of the lines. Check the catalogue."))
		}
		if err != nil {
			return 0, err
		}
		id, revision, err := saveCommercialOrder(ctx, order, details.CustomerID, snapshot, review.AdminID)
		if err != nil {
			return 0, err
		}
		if _, err := db.Exec(ctx, `INSERT INTO print_artworks(order_id,configuration_id,combination_id,label,filename,content)
 SELECT ?,configuration_id,combination_id,label,filename,content FROM draft_artworks WHERE draft_id=?`, id, draft.ID); err != nil {
			return 0, err
		}
		if _, err := db.Table("draft_artworks").WhereEq("draft_id", draft.ID).Delete(ctx); err != nil {
			return 0, err
		}
		if err := writeStockMovements(ctx, id, movements); err != nil {
			return 0, err
		}
		now := date.Now(ctx)
		history := db.Values{"order_id": id, "draft_id": draft.ID, "admin_id": review.AdminID, "revision": revision, "reason": reason,
			"snapshot": db.NewJSON(snapshot), "stock_changes": db.NewJSON(changes), "created_at": now}
		if order.ID != 0 {
			history["previous"] = order.Snapshot
		}
		if err := CommercialHistory.Insert(ctx, history); err != nil {
			return 0, err
		}
		if err := updateCommercialNotices(ctx, id, revision, emailCustomer); err != nil {
			return 0, err
		}
		if order.ID == 0 {
			created, err := Orders.Find[Order](ctx, id)
			if err != nil {
				return 0, err
			}
			if err := queueOrderNotices(ctx, created, mails.StaffOrder); err != nil {
				return 0, err
			}
		}
		_, err = AdminDrafts.WhereEq("id", draft.ID).Update(ctx, db.Values{"published_order_id": id, "updated_at": now})
		return id, err
	})
}

func previousOrder(ctx context.Context, draft AdminDraft, lock bool) (Order, error) {
	if draft.OrderID == nil {
		return Order{}, nil
	}
	query := Orders
	if lock {
		query = query.LockForUpdate()
	}
	order, err := query.Find[Order](ctx, *draft.OrderID)
	if err != nil {
		return Order{}, err
	}
	if !order.Revisable() || order.CommercialRevision != draft.BaseRevision {
		return Order{}, catalog.Invalid("review", lang.Get(ctx, "The order changed or can no longer be edited. Open a new draft from the order."))
	}
	if err := order.checkEditable(ctx); err != nil {
		return Order{}, err
	}
	return order, nil
}

func draftSnapshot(ctx context.Context, draftID int64, draft DraftDetails, order Order, settings fiscal.Settings, debits []StockMovement, plan cart.PrintPlan) (Snapshot, error) {
	if draft.PriceMode != settings.PriceMode {
		return Snapshot{}, catalog.Invalid("review", lang.Get(ctx, "The price entry mode changed. Open a new draft to continue."))
	}
	if err := draft.check(ctx); err != nil {
		return Snapshot{}, err
	}
	details, err := draft.Customer.Validated(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	terms := cart.QuoteTerms{CustomerID: draft.CustomerID, Prices: map[cart.ConfiguredKey]cart.LinePrice{}, StockCredits: map[cart.ItemKey]int{}}
	snapshot := order.Snapshot.V
	prior := make(map[cart.ConfiguredKey]cart.Line, len(snapshot.Lines))
	for _, line := range snapshot.Lines {
		prior[line.ConfiguredKey()] = line
	}
	for _, debit := range debits {
		terms.StockCredits[debit.ItemKey] += debit.Quantity
	}
	if snapshot.Coupon != nil {
		coupon, err := retainedCoupon(ctx, *snapshot.Coupon)
		if err != nil {
			return Snapshot{}, err
		}
		terms.RetainedCoupon = &coupon
		terms.PreviousCouponLines = prior
	} else if draft.CouponCode != "" {
		terms.CouponCode = &draft.CouponCode
	}
	items, previous, err := draftItems(ctx, draft, snapshot)
	if err != nil {
		return Snapshot{}, err
	}
	if err := checkDraftArtwork(ctx, draftID, draft.Lines); err != nil {
		return Snapshot{}, err
	}
	terms.PreviousPrintRuns = previous
	terms.PrintPlan = plan
	for _, line := range draft.Lines {
		key := cart.ConfiguredKey{ItemKey: line.ItemKey, ConfigurationID: line.ConfigurationID}
		old, found := prior[key]
		if line.Price == "" {
			continue
		}
		unit, _ := catalog.PriceCents(line.Price)
		price := cart.LinePrice{UnitCents: unit, OriginalUnitCents: unit}
		if found && unit == convertPrice(old.UnitCents, old.BasisPoints, snapshot.PriceMode, settings.PriceMode) {
			price.OriginalUnitCents = convertPrice(old.OriginalUnitCents, old.BasisPoints, snapshot.PriceMode, settings.PriceMode)
			price.BasisPoints, price.GroupName = old.GroupBasisPoints, snapshot.GroupName
			if old.CouponExcluded != nil {
				price.ExcludeCoupon = *old.CouponExcluded
			} else if snapshot.Coupon != nil && snapshot.Coupon.Discount > 0 {
				// Older snapshots only recorded the distributed discount, not eligibility.
				price.ExcludeCoupon = old.Discount == 0
			}
		}
		terms.Prices[key] = price
	}
	merchandise, err := cart.QuoteItems(ctx, items, details.Shipping["shipping_country"], terms)
	if err != nil {
		return Snapshot{}, err
	}
	for i, line := range merchandise.Lines {
		prints := prior[line.ConfiguredKey()].Prints
		if draft.Lines[i].Configured {
			prints = draft.Lines[i].Prints
		}
		for j, print := range line.Prints {
			for _, old := range prints {
				if old.PrintChoice == print.PrintChoice {
					merchandise.Lines[i].Prints[j].Filename = old.Filename
					break
				}
			}
		}
		if line.Issue != "" {
			return Snapshot{}, catalog.Invalid("details.lines", fmt.Sprintf(lang.Get(ctx, "Line %d: %s"), i+1, line.Issue))
		}
	}
	quote := Quote{PriceMode: settings.PriceMode, Cart: merchandise}
	pricing := methodPricing{Selection: Selection{ShippingID: draft.ShippingID, PaymentID: draft.PaymentID},
		shippingFee: optionalPrice(draft.ShippingFee), paymentFee: optionalPrice(draft.PaymentFee), offlineOnly: true}
	if err := priceMethods(ctx, &quote, settings, pricing); err != nil {
		return Snapshot{}, err
	}
	if quote.Issue != "" {
		return Snapshot{}, catalog.Invalid("review", quote.Issue)
	}
	result, err := SnapshotFromDraft(ctx, details, Selection{ShippingID: draft.ShippingID, PaymentID: draft.PaymentID}, quote)
	if err != nil {
		return Snapshot{}, err
	}
	if !IsPayment(result.Payment.Kind) {
		return Snapshot{}, catalog.Invalid("review", lang.Get(ctx, "Choose bank transfer or cash on delivery for an order placed in the admin panel."))
	}
	result.Locale = draft.Locale
	if result.Locale == "" {
		result.Locale = snapshot.Locale
	}
	if order.ID != 0 && result.Payment.ID == snapshot.Payment.ID && result.Payment.Kind == BankTransfer {
		result.Payment.Bank = snapshot.Payment.Bank
		result.Payment.Instructions = snapshot.Payment.Instructions
		result.Payment.InstructionsEN = snapshot.Payment.InstructionsEN
	}
	return result, nil
}

func retainedCoupon(ctx context.Context, terms coupons.Applied) (coupons.Coupon, error) {
	if terms.Kind != "" && terms.Value > 0 {
		return coupons.Coupon{ID: terms.ID, Code: terms.Code, Revision: terms.Revision, Kind: terms.Kind, Value: terms.Value}, nil
	}
	coupon, err := coupons.Coupons.WhereEq("revision", terms.Revision).Find[coupons.Coupon](ctx, terms.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return coupons.Coupon{}, catalog.Invalid("review", lang.Get(ctx, "The original coupon terms are unavailable for this revision."))
	}
	return coupon, err
}

func optionalPrice(input string) *int64 {
	if input == "" {
		return nil
	}
	cents, _ := catalog.PriceCents(input)
	return &cents
}

func lockDraftProducts(ctx context.Context, current []DraftLine, previous []StockMovement) error {
	var ids []int64
	for _, line := range current {
		ids = append(ids, line.ProductID)
	}
	for _, line := range previous {
		ids = append(ids, line.ProductID)
	}
	slices.Sort(ids)
	for _, id := range slices.Compact(ids) {
		if _, err := catalog.ProductForUpdate(ctx, id); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	return nil
}

func compareMerchandise(a, b cart.ItemKey) int {
	if a.ProductID < b.ProductID || (a.ProductID == b.ProductID && a.VariantID < b.VariantID) {
		return -1
	}
	if a == b {
		return 0
	}
	return 1
}

func saveCommercialOrder(ctx context.Context, order Order, customerID *int64, snapshot Snapshot, adminID int64) (id, revision int64, err error) {
	values := db.Values{"gross_cents": snapshot.Totals.Gross, "snapshot": db.NewJSON(snapshot)}
	if order.ID != 0 {
		revision = order.CommercialRevision + 1
		values["commercial_revision"] = revision
		_, err = Orders.WhereEq("id", order.ID).Update(ctx, values)
		return order.ID, revision, err
	}
	values["customer_id"], values["created_at"] = customerID, date.Now(ctx)
	id, err = insertOrder(ctx, values, snapshot.Payment, &adminID)
	if err != nil {
		return 0, 0, err
	}
	if snapshot.Coupon != nil {
		err = coupons.Uses.Insert(ctx, db.Values{"order_id": id, "coupon_id": snapshot.Coupon.ID})
	}
	return id, 0, err
}

// A historical charge can be reused only for the exact original SKU split.
func draftItems(ctx context.Context, draft DraftDetails, snapshot Snapshot) ([]cart.Item, map[string][]cart.Line, error) {
	prior := map[cart.ConfiguredKey]cart.Line{}
	previous := map[string][]cart.Line{}
	for _, line := range snapshot.Lines {
		prior[line.ConfiguredKey()] = line
		if line.ConfigurationID != "" {
			previous[line.ConfigurationID] = append(previous[line.ConfigurationID], line)
		}
	}
	counts := map[string]int{}
	items := make([]cart.Item, len(draft.Lines))
	for i, line := range draft.Lines {
		items[i] = cart.Item{ID: int64(i + 1), ProductID: line.ProductID, VariantID: line.VariantID, Quantity: line.Quantity}
		key := cart.ConfiguredKey{ItemKey: line.ItemKey, ConfigurationID: line.ConfigurationID}
		old, found := prior[key]
		if line.ConfigurationID != "" {
			if line.Configured && !found {
				old.Prints = line.Prints
			} else if !found {
				return nil, nil, catalog.Invalid("details.lines", lang.Get(ctx, "This configuration is missing from the original order."))
			}
			items[i].ConfigurationID = line.ConfigurationID
			choices := make([]cart.PrintChoice, 0, len(old.Prints))
			for _, print := range old.Prints {
				choices = append(choices, print.PrintChoice)
			}
			items[i].PrintChoices = new(db.NewJSON(choices))
			counts[line.ConfigurationID]++
			if old.Quantity != line.Quantity {
				delete(previous, line.ConfigurationID)
			}
		}
	}
	for id, lines := range previous {
		if counts[id] != len(lines) {
			delete(previous, id)
		}
	}
	return items, previous, nil
}

func prepareDraft(ctx context.Context, draft AdminDraft) (cart.PrintPlan, error) {
	if !slices.ContainsFunc(draft.Details.V.Lines, func(l DraftLine) bool { return l.ConfigurationID != "" }) {
		return cart.PrintPlan{}, nil
	}
	order, err := previousOrder(db.Writer(ctx), draft, false)
	if err != nil {
		return cart.PrintPlan{}, err
	}
	items, previous, err := draftItems(ctx, draft.Details.V, order.Snapshot.V)
	if err != nil {
		return cart.PrintPlan{}, err
	}
	changed := slices.DeleteFunc(items, func(i cart.Item) bool { return i.ConfigurationID == "" || len(previous[i.ConfigurationID]) > 0 })
	return cart.PreparePrints(ctx, changed)
}
