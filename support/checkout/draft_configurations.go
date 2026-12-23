package checkout

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/lang"

	protocol "app/internal/configprotocol"
	"app/support/adminaccess"
	"app/support/cart"
	"app/support/catalog"
	"app/support/customization"
	"app/support/fiscal"
)

type DraftSelection struct {
	Revision   *int64      `json:"revision"`
	CustomerID *int64      `json:"customer_id"`
	Existing   []DraftLine `json:"existing"`
}

type DraftQuantities struct {
	CustomerID *int64
	Existing   map[int64]int
	Credits    map[cart.ItemKey]int
	Remaining  int
}

// Use the editor's unsaved quantities, never the administrator's storefront cart.
func (s DraftSelection) Quantities(ctx context.Context, id, product int64) (DraftQuantities, error) {
	q := DraftQuantities{CustomerID: s.CustomerID, Existing: map[int64]int{}, Credits: map[cart.ItemKey]int{}, Remaining: cart.ItemLimit - len(s.Existing)}
	draft, err := AdminDrafts.Find[AdminDraft](ctx, id)
	if err != nil {
		return q, err
	}
	if s.Revision == nil || *s.Revision != draft.Revision || draft.PublishedOrderID != nil {
		return q, invalidDraft(ctx)
	}
	if draft.OrderID != nil {
		q.CustomerID = draft.Details.V.CustomerID
		order, err := previousOrder(ctx, draft, false)
		if err != nil {
			return q, err
		}
		debits, err := orderStockDebits(ctx, order, false)
		if err != nil {
			return q, err
		}
		for _, d := range debits {
			q.Credits[d.ItemKey] += d.Quantity
		}
	} else if q.CustomerID != nil {
		if err := adminaccess.Require(ctx, adminaccess.CustomersRead); err != nil {
			return q, err
		}
	}
	if q.Remaining < 1 {
		return q, catalog.Invalid("lines", lang.Get(ctx, "The order contains too many items."))
	}
	for _, line := range s.Existing {
		if line.Quantity <= 0 || line.Quantity > catalog.MaxQuantity {
			return q, catalog.Invalid("lines", lang.Get(ctx, "Check the draft quantities."))
		}
		if line.ProductID == product {
			q.Existing[line.VariantID] += line.Quantity
		}
	}
	return q, nil
}

type DraftConfiguration struct {
	ProductID  int64  `json:"product_id"`
	Revision   string `json:"revision"`
	Currency   string `json:"currency"`
	TotalGross string `json:"total_gross"`
	Lines      []struct {
		VariantID int64 `json:"variant_id"`
		Quantity  int   `json:"quantity"`
	} `json:"lines"`
	Prints []cart.PrintChoice    `json:"prints"`
	Files  map[int64]ArtworkFile `json:"-"`
}

func SaveConfiguredDraft(ctx context.Context, id, revision, adminID int64, details DraftDetails, config DraftConfiguration) error {
	invalid := catalog.Invalid("configuration", lang.Get(ctx, "Check the selected variants and quantities."))
	if len(config.Lines) == 0 || len(config.Lines)+len(details.Lines) > cart.ItemLimit || config.ProductID <= 0 || len(config.Prints) > cart.ItemLimit {
		return invalid
	}
	q, err := (DraftSelection{Revision: &revision, CustomerID: details.CustomerID, Existing: details.Lines}).Quantities(db.Writer(ctx), id, config.ProductID)
	if err != nil {
		return err
	}
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return err
	}
	group := hex.EncodeToString(random[:])
	quantities := map[int64]int{}
	items := make([]cart.Item, 0, len(config.Lines))
	total := 0
	for _, l := range config.Lines {
		if l.VariantID <= 0 || quantities[l.VariantID] != 0 || l.Quantity <= 0 || l.Quantity > catalog.MaxQuantity-total {
			return invalid
		}
		quantities[l.VariantID] = l.Quantity
		total += l.Quantity
		items = append(items, cart.Item{ProductID: config.ProductID, VariantID: l.VariantID, Quantity: l.Quantity, ConfigurationID: group, PrintChoices: new(db.NewJSON(config.Prints))})
	}
	plan, err := cart.PreparePrints(ctx, items)
	if err != nil {
		return err
	}
	for variant, quantity := range q.Existing {
		items = append(items, cart.Item{ProductID: config.ProductID, VariantID: variant, Quantity: quantity})
	}
	return saveDraft(ctx, id, revision, adminID, details, func(ctx context.Context, d *DraftDetails) error {
		settings, err := fiscal.SettingsTable.SharedLock().Find[fiscal.Settings](ctx, 1)
		if err != nil {
			return err
		}
		if _, err := catalog.ProductForUpdate(ctx, config.ProductID); err != nil {
			return err
		}
		country := d.Customer.Shipping["shipping_country"]
		if country != "" && !fiscal.ValidCountry(country) {
			return catalog.Invalid("configuration", lang.Get(ctx, "Check the delivery country."))
		}
		quote, err := cart.QuoteItems(ctx, items, country, cart.QuoteTerms{CustomerID: d.CustomerID, StockCredits: q.Credits, PrintPlan: plan, PreviousPrintRuns: map[string][]cart.Line{}})
		if err != nil {
			return err
		}
		var gross int64
		ids := make([]int64, 0, len(config.Lines))
		for _, l := range quote.Lines {
			if l.Issue != "" {
				return catalog.Invalid("configuration", l.Issue)
			}
			if l.ConfigurationID != group {
				continue
			}
			gross += l.Gross
			ids = append(ids, l.VariantID)
			for i, p := range l.Prints {
				l.Prints[i].Filename = config.Files[p.CombinationID].Name
			}
			d.Lines = append(d.Lines, DraftLine{ItemKey: l.Key(), Name: l.Name, Code: l.Code, Quantity: l.Quantity, ConfigurationID: group, Configured: true, Prints: l.Prints})
		}
		versions, err := db.Table("catalog_variants").WhereEq("product_id", config.ProductID).WhereIn("id", ids).Select("id", "revision").Get[protocol.Variant](ctx)
		if err != nil {
			return err
		}
		snapshot, err := customization.Snapshot(ctx, config.ProductID)
		if err != nil {
			return err
		}
		if len(ids) != len(config.Lines) || settings.Currency != config.Currency || strconv.FormatInt(gross, 10) != config.TotalGross || customization.Revision(snapshot, quantities, versions) != config.Revision {
			return catalog.Invalid("configuration", lang.Get(ctx, "The quote changed. Refresh it and try again."))
		}
		return SaveArtwork(ctx, 0, id, group, config.Prints, config.Files)
	})
}

func preserveDraftConfigurations(ctx context.Context, draft AdminDraft, details *DraftDetails) error {
	// Only the dedicated configurator can introduce a group or set its print choices.
	stored := map[cart.ConfiguredKey]DraftLine{}
	for _, line := range draft.Details.V.Lines {
		if line.ConfigurationID != "" {
			stored[cart.ConfiguredKey{ItemKey: line.ItemKey, ConfigurationID: line.ConfigurationID}] = line
		}
	}
	keep := []string{}
	for i := range details.Lines {
		l := &details.Lines[i]
		l.Configured, l.Prints = false, nil
		if l.ConfigurationID == "" {
			continue
		}
		old, ok := stored[cart.ConfiguredKey{ItemKey: l.ItemKey, ConfigurationID: l.ConfigurationID}]
		if !ok {
			return catalog.Invalid("details.lines", lang.Get(ctx, "This configuration is missing from the draft."))
		}
		l.Configured, l.Prints = old.Configured, old.Prints
		if l.Configured {
			keep = append(keep, l.ConfigurationID)
		}
	}
	if len(stored) == 0 {
		return nil
	}
	files := db.Table("draft_artworks").WhereEq("draft_id", draft.ID)
	if len(keep) > 0 {
		files = files.WhereNotIn("configuration_id", keep)
	}
	_, err := files.Delete(ctx)
	return err
}

func checkDraftArtwork(ctx context.Context, id int64, lines []DraftLine) error {
	if !slices.ContainsFunc(lines, func(l DraftLine) bool { return l.Configured && len(l.Prints) > 0 }) {
		return nil
	}
	issues, err := db.Select[struct{ Name string }](ctx, `
 SELECT p.name FROM shop_order_drafts d
 CROSS JOIN LATERAL jsonb_array_elements(d.details->'lines') l
 CROSS JOIN LATERAL jsonb_array_elements(l->'prints') choice
 JOIN print_combinations c ON c.id=(choice->>'combination_id')::bigint
 JOIN print_positions p ON p.id=c.position_id
 JOIN shop_checkout_settings s ON s.id=1
 LEFT JOIN draft_artworks f ON f.draft_id=d.id AND f.configuration_id=l->>'configuration_id' AND f.combination_id=c.id
 WHERE d.id=? AND l->>'configured'='true' AND
 ((s.artwork_required AND p.allows_upload AND f.filename IS NULL) OR (NOT p.allows_upload AND f.filename IS NOT NULL))
 LIMIT 1`, id)
	if err != nil {
		return err
	}
	if len(issues) > 0 {
		return catalog.Invalid("details.lines", fmt.Sprintf(lang.Get(ctx, "Recreate the configuration to update the artwork for %s."), issues[0].Name))
	}
	return nil
}
