package cartitems

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/services"
	"app/support/cart"
	"app/support/catalog"
	"app/support/customization"
	"app/support/fiscal"
	"app/support/shoplocale"
)

type configurationInput struct {
	Revision   string `json:"revision"`
	ProductID  int64  `json:"product_id"`
	Country    string `json:"country"`
	Currency   string `json:"currency"`
	RequestKey string `json:"request_key"`
	TotalGross string `json:"total_gross"`
	Lines      []struct {
		VariantID int64 `json:"variant_id"`
		Quantity  int   `json:"quantity"`
	} `json:"lines"`
	Prints []cart.PrintChoice `json:"prints"`
}

func StoreConfiguration(r *web.Request) *web.Response {
	input, files, err := configurationWithArtwork(r)
	if err != nil {
		return web.Fail(err)
	}
	key, err := hex.DecodeString(input.RequestKey)
	if err != nil || len(key) != 16 || input.ProductID <= 0 || len(input.Lines) == 0 || len(input.Lines) > cart.ItemLimit {
		return web.Invalid("configuration", shoplocale.Text(r, "Controlla le varianti del preventivo.", "Check the quote variants."))
	}
	quantities := map[int64]int{}
	total := 0
	for _, line := range input.Lines {
		if line.VariantID <= 0 || quantities[line.VariantID] != 0 || line.Quantity < 1 || line.Quantity > catalog.MaxQuantity-total {
			return web.Invalid("configuration", shoplocale.Text(r, "Controlla le quantità del preventivo.", "Check the quote quantities."))
		}
		quantities[line.VariantID] = line.Quantity
		total += line.Quantity
	}
	country, err := destination(r, input.Country)
	if err != nil {
		return cartError(r, err)
	}
	owner, pending, err := cart.ResolveRequestOwner(r)
	if err != nil {
		return cartError(r, err)
	}
	if pending {
		return web.Invalid("cart", shoplocale.Text(r, "Completa prima l’unione dei carrelli.", "Resolve the pending cart merge first."))
	}
	digest := sha256.Sum256([]byte(r.Session().ID() + ":" + input.RequestKey))
	group := hex.EncodeToString(digest[:])
	extra := make([]cart.Item, 0, len(input.Lines))
	for _, line := range input.Lines {
		extra = append(extra, cart.Item{ProductID: input.ProductID, VariantID: line.VariantID, Quantity: line.Quantity, ConfigurationID: group, PrintChoices: new(db.NewJSON(input.Prints))})
	}
	before, err := owner.Find(db.Writer(r), false)
	if err != nil {
		return cartError(r, err)
	}
	plan, err := cart.PrepareCart(r, before.ID, extra)
	if err != nil {
		return cartError(r, err)
	}
	current, err := db.TransactionValue(r, func(ctx context.Context) (cart.Cart, error) {
		settings, err := fiscal.SettingsTable.SharedLock().Find[fiscal.Settings](ctx, 1)
		if err != nil {
			return cart.Cart{}, err
		}
		current, err := owner.ForAddition(ctx, r.Session().ID())
		if err != nil {
			return current, err
		}
		items := cart.Items.WhereEq("cart_id", current.ID)
		previous, err := items.WhereEq("configuration_id", group).Get[cart.Item](ctx)
		if err != nil {
			return current, err
		}
		if len(previous) > 0 {
			if len(previous) == len(quantities) && !slices.ContainsFunc(previous, func(item cart.Item) bool {
				return item.ProductID != input.ProductID || item.Quantity != quantities[item.VariantID] || item.PrintChoices == nil || !slices.Equal(item.PrintChoices.V, input.Prints)
			}) {
				return current, checkArtworkRetry(ctx, current.ID, group, files)
			}
			return current, catalog.Invalid("configuration", shoplocale.Text(ctx, "Il preventivo è cambiato. Ricalcolalo e riprova.", "The quote changed. Refresh it and try again."))
		}
		// The same browser may retry after checkout has already emptied this cart.
		ordered, err := current.AlreadyOrdered(ctx, group)
		if err != nil {
			return current, err
		}
		if ordered {
			return current, catalog.Invalid("configuration", shoplocale.Text(ctx, "Configurazione già ordinata. Crea un nuovo preventivo.", "This configuration has already been ordered. Create a new quote."))
		}
		if current.Revision != before.Revision || (before.ID != 0 && before.ID != current.ID) {
			return current, catalog.Invalid("configuration", shoplocale.Text(ctx, "Il carrello è cambiato. Ricalcola il preventivo.", "The cart changed. Refresh your quote."))
		}
		if _, err := catalog.ProductForUpdate(ctx, input.ProductID); err != nil {
			return current, err
		}
		if err := saveArtwork(ctx, current.ID, group, input.Prints, files); err != nil {
			return current, err
		}
		count, err := items.Count(ctx)
		if err != nil {
			return current, err
		}
		if int(count)+len(input.Lines) > cart.ItemLimit {
			return current, catalog.Invalid("configuration", shoplocale.Text(ctx, "Il carrello ha raggiunto il limite di articoli distinti.", "The cart has reached its distinct item limit."))
		}
		rows := make([]db.Values, 0, len(input.Lines))
		for _, line := range input.Lines {
			offer, err := cart.Lookup(ctx, input.ProductID, line.VariantID)
			if err != nil {
				return current, err
			}
			values, err := offer.ItemValues(ctx, line.Quantity, country)
			if err != nil {
				return current, err
			}
			values["cart_id"], values["product_id"], values["variant_id"] = current.ID, input.ProductID, line.VariantID
			values["configuration_id"], values["print_choices"] = group, db.NewJSON(input.Prints)
			rows = append(rows, values)
		}
		if err := items.Insert(ctx, rows...); err != nil {
			return current, err
		}
		// Compare only the new supply before cart-wide coupons; quantity discounts include existing items.
		comparison := current
		comparison.CouponCode, comparison.CouponID = nil, nil
		quote, err := comparison.QuotePrepared(ctx, country, plan)
		if err != nil {
			return current, err
		}
		var gross int64
		for _, line := range quote.Lines {
			if line.ConfigurationID != group {
				continue
			}
			if line.Issue != "" {
				return current, catalog.Invalid("configuration", line.Issue)
			}
			gross += line.Gross
		}
		if settings.Currency != input.Currency || strconv.FormatInt(gross, 10) != input.TotalGross {
			return current, catalog.Invalid("configuration", shoplocale.Text(ctx, "Il prezzo è cambiato. Ricalcola il preventivo prima di aggiungerlo.", "The price changed. Refresh your quote before adding it."))
		}
		if services.From(ctx).Configurator.External() || input.Revision != "" {
			revision, err := customization.CurrentRevision(ctx, input.ProductID, quantities)
			if err != nil {
				return current, err
			}
			if input.Revision != revision {
				return current, catalog.Invalid("configuration", shoplocale.Text(ctx, "Le condizioni del preventivo sono cambiate. Ricalcolalo e riprova.", "The quote terms changed. Refresh your quote and try again."))
			}
		}
		return current, current.Change(ctx)
	})
	if err != nil {
		return cartError(r, err)
	}
	if owner.CustomerID == 0 {
		cart.RememberGuest(r, current)
	}
	return web.Redirect(shoplocale.For(r).Path(shoplocale.Current(r), "/cart?country="+country))
}
