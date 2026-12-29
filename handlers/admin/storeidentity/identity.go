package storeidentity

import (
	"context"
	"net/mail"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/customerfields"
	"app/support/fiscal"
	"app/support/media"
	"app/support/operationlog"
	"app/support/storecontent"
	"app/support/storefront"
)

func Edit(r *web.Request) *web.Response {
	store, err := storecontent.LoadIdentity(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Content/Identity", inertia.Props{"store": store, "countries": customerfields.Countries(), "defaultName": config.From(r).App.Name})
}

func Update(r *web.Request) *web.Response {
	input, err := r.Bind[storecontent.Identity]()
	if err != nil {
		return web.Fail(err)
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.SettingsWrite); err != nil {
			return err
		}
		return Save(ctx, input)
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Identity store updated."))
	return web.RedirectRoute("content.identity")
}

func Save(ctx context.Context, input storecontent.Identity) error {
	var invalid validation.Errors
	for _, entry := range []struct {
		field, value string
		limit        int
	}{
		{"name", input.Name, 80}, {"legal_name", input.LegalName, 160}, {"vat_number", input.VATNumber, 32}, {"phone", input.Phone, 40}, {"address", input.Address, 160},
		{"postal_code", input.PostalCode, 20}, {"city", input.City, 80}, {"region", input.Region, 80}, {"contact_email", input.ContactEmail, 254},
	} {
		catalog.CheckText(ctx, &invalid, entry.field, entry.value, entry.limit, false, false)
	}
	if input.ContactEmail != "" {
		address, err := mail.ParseAddress(input.ContactEmail)
		if err != nil || address.Address != input.ContactEmail || !strings.Contains(address.Address, "@") {
			invalid.Add("contact_email", lang.Get(ctx, "Enter a valid email address."))
		}
	}
	if input.Country != "" && !fiscal.ValidCountry(input.Country) {
		invalid.Add("country", lang.Get(ctx, "Choose an existing country."))
	}
	if input.IndexingEnabled != nil && *input.IndexingEnabled && storefront.Origin(ctx) == "" {
		invalid.Add("indexing_enabled", lang.Get(ctx, "Set up the store’s public address in APP_URL before enabling indexing."))
	}
	if len(invalid) > 0 {
		return &web.InputError{Fields: invalid}
	}
	revision, err := storecontent.IdentityTable.WhereEq("id", 1).LockForUpdate().Value[int64](ctx, "revision")
	if err != nil {
		return err
	}
	if input.Revision == nil || *input.Revision != revision {
		return catalog.Invalid("revision", lang.Get(ctx, "The settings have changed. Reload and try again."))
	}
	if err := media.CheckReferences(ctx, map[string]media.Reference{"logo_media_id": {MediaID: input.LogoMediaID}, "favicon_media_id": {MediaID: input.FaviconMediaID}}); err != nil {
		return err
	}
	values := db.Values{
		"name": input.Name, "legal_name": input.LegalName, "vat_number": input.VATNumber, "contact_email": input.ContactEmail, "phone": input.Phone, "address": input.Address,
		"postal_code": input.PostalCode, "city": input.City, "region": input.Region, "country": input.Country,
		"logo_media_id": input.LogoMediaID, "favicon_media_id": input.FaviconMediaID, "revision": revision + 1,
	}
	if input.IndexingEnabled != nil {
		values["indexing_enabled"] = *input.IndexingEnabled
	}
	if input.MaintenanceEnabled != nil {
		values["maintenance_enabled"] = *input.MaintenanceEnabled
	}
	_, err = storecontent.IdentityTable.WhereEq("id", 1).Update(ctx, values)
	if network := services.From(ctx).Network; err == nil && network != nil {
		return db.AfterCommit(ctx, func(ctx context.Context) error {
			// A disconnected browser must not leave the previous images published.
			refresh, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			defer cancel()
			return network.RefreshBranding(refresh)
		})
	}
	return err
}
