package cartitems

import (
	"context"
	"database/sql"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/services"
	"app/support/cart"
	"app/support/catalog"
	"app/support/customization"
	"app/support/fiscal"
	"app/support/shoplocale"
)

func Index(r *web.Request) *web.Response {
	var filter struct {
		Country string `json:"country" transform:"uppercase"`
		View    string `json:"view"`
	}
	if err := r.QueryInto(&filter); err != nil {
		return web.Fail(err)
	}
	country, err := destination(r, filter.Country)
	if err != nil {
		return web.Fail(err)
	}
	owner, pending, err := cart.ResolveRequestOwner(r)
	if err != nil {
		return web.Fail(err)
	}
	current, err := owner.Find(r, false)
	if err != nil {
		return web.Fail(err)
	}
	if filter.View == "minicart" {
		return miniCart(r, current, pending, country)
	}
	quote, err := current.Quote(r, country)
	if err != nil {
		return web.Fail(err)
	}
	props := inertia.Props{"documentVersion": documentVersion(current, quote), "quote": quote, "revision": current.Revision, "mergePending": pending, "pendingGuest": nil,
		"csrfToken": r.Session().Token()}
	if pending {
		guest, err := (cart.Owner{GuestToken: cart.GuestToken(r)}).Find(db.Writer(r), false)
		if err != nil {
			return web.Fail(err)
		}
		guestQuote, err := guest.Quote(r, country)
		if err != nil {
			return web.Fail(err)
		}
		props["pendingGuest"] = inertia.Props{"revision": guest.Revision, "lines": guestQuote.Lines}
	}
	return inertia.Render("Shop/Cart/Index", props).WithHeader("Cache-Control", "no-store")
}

func Store(r *web.Request) *web.Response {
	var input struct {
		ProductID int64  `json:"product_id"`
		VariantID int64  `json:"variant_id"`
		Quantity  int    `json:"quantity"`
		Country   string `json:"country"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if input.Quantity < 1 || input.Quantity > catalog.MaxQuantity {
		return web.Invalid("quantity", shoplocale.Text(r, "Inserisci una quantità valida.", "Enter a valid quantity."))
	}
	country, err := destination(r, input.Country)
	if err != nil {
		return web.Fail(err)
	}
	owner, _, err := cart.ResolveRequestOwner(r)
	if err != nil {
		return web.Fail(err)
	}
	current, err := db.TransactionValue(r, func(ctx context.Context) (cart.Cart, error) {
		current, err := owner.ForAddition(ctx, r.Session().ID())
		if err != nil {
			return current, err
		}
		offer, err := cart.Lookup(ctx, input.ProductID, input.VariantID)
		if err != nil {
			return current, err
		}
		if issue := offer.CheckQuantity(ctx, input.Quantity); issue != "" {
			return current, catalog.Invalid("quantity", issue)
		}
		items := cart.Items.WhereEq("cart_id", current.ID)
		line := items.WhereEq("configuration_id", "").WhereEq("product_id", input.ProductID).WhereEq("variant_id", input.VariantID)
		previous, err := line.First[cart.Item](ctx)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return current, err
		}
		if err := checkCartQuantity(ctx, current.ID, input.ProductID, input.VariantID, input.Quantity, offer); err != nil {
			return current, err
		}
		values, err := offer.ItemValues(ctx, previous.Quantity+input.Quantity, country, current.CustomerID)
		if err != nil {
			return current, err
		}
		if previous.ID == 0 {
			count, countErr := items.Count(ctx)
			if countErr != nil {
				return current, countErr
			}
			if count >= cart.ItemLimit {
				return current, catalog.Invalid("quantity", shoplocale.Text(ctx, "Il carrello ha raggiunto il limite di articoli distinti.", "The cart has reached its limit for distinct items."))
			}
			values["cart_id"], values["product_id"], values["variant_id"] = current.ID, input.ProductID, input.VariantID
			err = items.Insert(ctx, values)
		} else {
			_, err = line.Update(ctx, values)
		}
		if err != nil {
			return current, err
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

func Update(r *web.Request) *web.Response  { return change(r, false) }
func Destroy(r *web.Request) *web.Response { return change(r, true) }

func change(r *web.Request, remove bool) *web.Response {
	id, err := r.PathInt("item")
	if err != nil {
		return web.Fail(err)
	}
	var query struct {
		View          string `json:"view"`
		Scope         string `json:"scope"`
		Configuration bool   `json:"configuration"`
	}
	if err := r.QueryInto(&query); err != nil {
		return web.Fail(err)
	}
	var input struct {
		Quantity int    `json:"quantity"`
		Revision *int64 `json:"revision"`
		Country  string `json:"country"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	country, err := destination(r, input.Country)
	if err != nil {
		return web.Fail(err)
	}
	removeGroup := remove && query.Configuration
	var currentOwner cart.Owner
	var pending bool
	switch query.Scope {
	case "guest":
		requestOwner := cart.RequestOwner(r)
		if requestOwner.CustomerID == 0 || requestOwner.GuestToken == "" {
			return web.Abort(404)
		}
		currentOwner = cart.Owner{GuestToken: requestOwner.GuestToken}
	case "":
		currentOwner, pending, err = cart.ResolveRequestOwner(r)
		if err != nil {
			return web.Fail(err)
		}
	default:
		return web.Abort(404)
	}
	canEditConfiguration := false
	if !removeGroup && services.From(r).Configurator.Active() != nil {
		before, err := currentOwner.Find(db.Writer(r), false)
		if err != nil {
			return cartError(r, err)
		}
		configured, err := cart.Items.WhereEq("cart_id", before.ID).WhereEq("id", id).WhereRaw("configuration_id <> ''").Exists(db.Writer(r))
		if err != nil {
			return cartError(r, err)
		}
		canEditConfiguration = configured && services.From(r).ConfiguratorState(r) == customization.Ready
	}
	err = db.Transaction(r, func(ctx context.Context) error {
		current, err := currentOwner.Find(ctx, true)
		if err != nil {
			return err
		}
		query := cart.Items.WhereEq("cart_id", current.ID).WhereEq("id", id)
		item, err := query.First[cart.Item](ctx)
		if err != nil {
			return err
		}
		if input.Revision == nil || *input.Revision != current.Revision {
			return catalog.Invalid("revision", shoplocale.Text(ctx, "Il carrello è cambiato. Ricaricalo e riprova.", "The cart has changed. Reload it and try again."))
		}
		if item.ConfigurationID != "" && !removeGroup && !canEditConfiguration {
			return catalog.Invalid("configuration", shoplocale.Text(ctx, "Configuratore non disponibile. Puoi rimuovere l’intera configurazione.", "Configurator unavailable. You can remove the entire configuration."))
		}
		if remove {
			if removeGroup && item.ConfigurationID != "" {
				query = cart.Items.WhereEq("cart_id", current.ID).WhereEq("configuration_id", item.ConfigurationID)
			}
			_, err = query.Delete(ctx)
		} else {
			offer, lookupErr := cart.Lookup(ctx, item.ProductID, item.VariantID)
			if lookupErr != nil {
				return lookupErr
			}
			if err := checkCartQuantity(ctx, current.ID, item.ProductID, item.VariantID, input.Quantity-item.Quantity, offer); err != nil {
				return err
			}
			values, err := offer.ItemValues(ctx, input.Quantity, country, current.CustomerID)
			if err != nil {
				return err
			}
			if _, err := query.Update(ctx, values); err != nil {
				return err
			}
		}
		if err != nil {
			return err
		}
		return current.Change(ctx)
	})
	if err != nil {
		return cartError(r, err)
	}
	if remove && query.View == "minicart" && query.Scope == "" {
		current, err := currentOwner.Find(db.Writer(r), false)
		if err != nil {
			return web.Fail(err)
		}
		return miniCart(r, current, pending, country)
	}
	return web.Redirect(shoplocale.For(r).Path(shoplocale.Current(r), "/cart?country="+country))
}

func destination(ctx context.Context, country string) (string, error) {
	if country != "" {
		if !fiscal.ValidCountry(country) {
			return "", catalog.Invalid("country", shoplocale.Text(ctx, "Scegli un paese esistente.", "Select a valid country."))
		}
		return country, nil
	}
	settings, err := fiscal.Load(ctx)
	return settings.Country, err
}

func cartError(ctx context.Context, err error) *web.Response {
	if errors.Is(err, cart.ErrUnavailable) {
		return web.Invalid("quantity", shoplocale.Text(ctx, "Questo articolo non è più disponibile.", "This item is no longer available."))
	}
	return web.Fail(err)
}

func checkCartQuantity(ctx context.Context, cartID, productID, variantID int64, addition int, offer cart.Merchandise) error {
	existing, err := cart.Items.WhereEq("cart_id", cartID).WhereEq("product_id", productID).WhereEq("variant_id", variantID).Sum[int64](ctx, "quantity")
	if err != nil {
		return err
	}
	if issue := offer.CheckQuantity(ctx, int(existing)+addition); issue != "" {
		return catalog.Invalid("quantity", issue)
	}
	return nil
}
