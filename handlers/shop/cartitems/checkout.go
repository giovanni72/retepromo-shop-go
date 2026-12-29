package cartitems

import (
	"errors"
	"slices"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	texts "app/resources/translations"
	"app/support/cart"
	"app/support/checkout"
	"app/support/customerfields"
	"app/support/customerrecords"
	"app/support/fiscal"
	"app/support/shoplocale"
)

type checkoutDetailsView struct {
	Details        checkout.Details
	Errors         validation.Errors
	SavedAddressID int64
}

func Checkout(r *web.Request) *web.Response {
	return renderCheckout(r, nil)
}

func renderCheckout(r *web.Request, view *checkoutDetailsView) *web.Response {
	var filter struct {
		checkout.Selection
		Country        string `json:"country" transform:"uppercase"`
		MethodsChanged bool   `json:"methods_changed"`
	}
	if view == nil {
		if err := r.QueryInto(&filter); err != nil {
			return web.Fail(err)
		}
	}
	currentOwner, pending, err := cart.ResolveRequestOwner(r)
	if err != nil {
		return web.Fail(err)
	}
	ctx := db.Writer(r)
	current, err := currentOwner.Find(ctx, false)
	if err != nil {
		return web.Fail(err)
	}
	if current.ID == 0 {
		return shoplocale.Redirect(r, "cart")
	}
	settings, err := checkout.LoadSettings(ctx)
	if err != nil {
		return web.Fail(err)
	}
	customer := models.CurrentCustomer(r)
	if customer == nil && !settings.GuestEnabled {
		return customerrecords.RequireSignIn(r, func(*web.Request) *web.Response {
			return shoplocale.Redirect(r, "login")
		})
	}
	if customer == nil {
		customerrecords.RememberDestination(r)
	}
	if customer != nil && !customer.CanUseAccount() {
		return customerrecords.RequireAccountAccess(r, func(*web.Request) *web.Response {
			return shoplocale.Redirect(r, "verification.notice")
		})
	}
	countries, err := checkout.Countries(ctx)
	if err != nil {
		return web.Fail(err)
	}
	addresses := []checkout.Address{}
	if customer != nil {
		addresses, err = checkout.Addresses(ctx, customer.ID)
		if err != nil {
			return web.Fail(err)
		}
		if filter.AddressID != 0 {
			index := slices.IndexFunc(addresses, func(address checkout.Address) bool { return address.ID == filter.AddressID })
			if index < 0 {
				return web.Abort(404)
			}
			filter.Country = addresses[index].Country
		}
	}
	props := inertia.Props{"countries": countries, "mergePending": pending, "addresses": addresses,
		"signedIn": customer != nil, "verified": customer.CanUseAccount(), "cartRevision": current.Revision,
		"csrfToken": r.Session().Token()}
	var draft *checkout.Draft
	var details *checkout.Details
	var policy customerfields.Policy
	if customer == nil || customer.CanUseAccount() {
		policy, err = customerfields.Load(ctx)
		if err != nil {
			return web.Fail(err)
		}
		if view != nil {
			details = &view.Details
			if details.Kind != models.PrivateCustomer && details.Kind != models.BusinessCustomer {
				details.Kind = models.PrivateCustomer
			}
			props["unsubmittedDetails"] = true
			props["detailsAddress"] = view.SavedAddressID
			props["detailsErrors"] = detailsMessages(view.Errors)
		} else {
			draft, err = checkout.LoadDraft(ctx, current.ID)
			if err != nil {
				return web.Fail(err)
			}
			if draft != nil {
				details = &draft.Details.V
			}
		}
		if customer != nil {
			if details == nil {
				initial, err := checkout.AccountDetails(ctx, *customer, policy)
				if err != nil {
					return web.Fail(err)
				}
				details = &initial
			}
			details.Kind = customer.CustomerType
			if view == nil {
				props["detailsAddress"] = checkout.MatchingAddress(addresses, policy, *details)
			}
		}
		if draft != nil {
			filter.AddressID = 0
			filter.Country = details.Shipping["shipping_country"]
			if !r.URL.Query().Has("shipping") && !r.URL.Query().Has("payment") {
				filter.Selection = draft.Selection()
			}
		} else if details != nil && filter.Country == "" {
			filter.Country = details.Shipping["shipping_country"]
		}
		if view != nil {
			presentation := details.SeparateBillingForEdit(policy, view.Errors)
			details = &presentation
			if !slices.Contains(countries, filter.Country) {
				filter.Country = ""
			}
		}
		props["detailsFields"], props["details"], props["detailsSaved"] = detailsFields(policy, countries), details, draft != nil
	}
	if filter.Country != "" && !fiscal.ValidCountry(filter.Country) {
		return web.Abort(400)
	}
	if draft == nil && filter.AddressID == 0 && !slices.Contains(countries, filter.Country) {
		filter.ShippingID, filter.PaymentID = 0, 0
		if len(countries) > 0 {
			filter.Country = countries[0]
		}
	}
	var quote checkout.Quote
	if draft != nil {
		quote, err = checkout.PreviewDraft(r, current, filter.Country, filter.Selection)
	} else {
		quote, err = checkout.Preview(r, current, filter.Country, filter.ShippingID, filter.PaymentID)
	}
	if err != nil {
		return web.Fail(err)
	}
	filter.ShippingID, filter.PaymentID = quote.Selection.ShippingID, quote.Selection.PaymentID
	quote.MethodsChanged = quote.MethodsChanged || filter.MethodsChanged
	props["quote"] = quote
	props["selection"] = inertia.Props{"address": filter.AddressID, "shipping": filter.ShippingID, "payment": filter.PaymentID, "country": filter.Country}
	var valid checkout.Details
	if draft != nil {
		valid, err = details.Validated(ctx)
		if err != nil {
			var invalid *web.InputError
			if !errors.As(err, &invalid) {
				return web.Fail(err)
			}
			props["detailsErrors"] = detailsMessages(invalid.Fields)
			props["details"] = details.SeparateBillingForEdit(policy, invalid.Fields)
			return inertia.Render("Shop/Cart/Checkout", props).WithHeader("Cache-Control", "no-store")
		}
	}
	if !pending && quote.Totals != nil && draft != nil {
		snapshot, err := checkout.SnapshotFromDraft(r, valid, filter.Selection, quote)
		var invalid *web.InputError
		if errors.As(err, &invalid) && len(invalid.Fields) > 0 && len(invalid.Fields[0].Messages) > 0 {
			props["reviewError"] = invalid.Fields[0].Messages[0]
		} else if err != nil {
			return web.Fail(err)
		} else {
			digest, err := snapshot.Digest()
			if err != nil {
				return web.Fail(err)
			}
			terms, ready, err := checkout.ReviewTerms(ctx, false)
			if err != nil {
				return web.Fail(err)
			}
			if !ready {
				props["reviewError"] = texts.Get(ctx, "Ordering is temporarily unavailable in this language. Please contact the store.")
				return inertia.Render("Shop/Cart/Checkout", props).WithHeader("Cache-Control", "no-store")
			}
			var termsDigest string
			if terms != nil {
				props["terms"] = terms
				termsDigest = terms.Digest
			}
			token, err := crypt.Encrypt(r, checkout.Review{TermsDigest: termsDigest, CartID: current.ID, Revision: current.Revision, CustomerID: currentOwner.CustomerID,
				Draft: true, Selection: filter.Selection, Digest: digest, ExpiresAt: date.Now(r).Add(15 * time.Minute)})
			if err != nil {
				return web.Fail(err)
			}
			props["reviewToken"] = token
		}
	}
	page := inertia.Render("Shop/Cart/Checkout", props).WithHeader("Cache-Control", "no-store")
	if view != nil && len(view.Errors) > 0 {
		return page.WithStatus(422)
	}
	return page
}

func detailsMessages(fields validation.Errors) map[string]string {
	messages := map[string]string{}
	for _, field := range fields {
		if len(field.Messages) != 0 {
			messages[field.Field] = field.Messages[0]
		}
	}
	return messages
}
