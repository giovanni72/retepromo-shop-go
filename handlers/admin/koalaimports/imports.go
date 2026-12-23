package koalaimports

import (
	"errors"
	"slices"

	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/jobs"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/catalogimport"
	"app/support/fiscal"
	"app/support/koalaimport"
	"app/support/koalasource"
)

func Index(_ *web.Request) *web.Response {
	return inertia.Render("Admin/Catalog/KoalaImports")
}

func Create(r *web.Request) *web.Response {
	store := services.From(r).Koala
	source, err := store.View(r)
	if err != nil {
		return web.Fail(err)
	}
	choices, err := catalog.Choices(r)
	if err != nil {
		return web.Fail(err)
	}
	settings, err := fiscal.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	imagesAvailable := false
	if store.ModuleEnabled() && adminaccess.Current(r).Has(adminaccess.MediaWrite) {
		ftp, err := store.ViewFTP(r)
		if err != nil {
			return web.Fail(err)
		}
		imagesAvailable = ftp.Configured
	}
	return inertia.Render("Admin/Catalog/KoalaImport", inertia.Props{"configured": source.Configured,
		"references": choices, "currency": settings.Currency, "sourceCurrency": source.Currency, "priceMode": settings.PriceMode,
		"defaultTaxClass": settings.DefaultClassID, "imagesAvailable": imagesAvailable, "moduleEnabled": store.ModuleEnabled()}).WithHeader("Cache-Control", "no-store")
}

func Brands(r *web.Request) *web.Response {
	store := services.From(r).Koala
	if !store.ModuleEnabled() {
		return sourceFailure(r, koalasource.ErrModuleDisabled)
	}
	source, err := store.Source(r)
	if err != nil {
		return sourceFailure(r, err)
	}
	brands, err := source.Brands(r)
	if err != nil {
		return sourceFailure(r, err)
	}
	return web.JSON(map[string]any{"brands": brands, "revision": source.Revision}).WithHeader("Cache-Control", "no-store")
}

func Store(r *web.Request) *web.Response {
	var input struct {
		koalaimport.Selection
		Revision *int64 `json:"source_revision"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if input.BrandID < 1 || input.Revision == nil {
		return web.Invalid("brand_id", lang.Get(r, "Read the brands and choose the one to import."))
	}
	if input.TargetBrandID < 1 {
		return web.Invalid("target_brand_id", lang.Get(r, "Choose the local brand to assign to the products."))
	}
	if input.TaxClassID < 1 {
		return web.Invalid("tax_class_id", lang.Get(r, "Choose the VAT class of the products."))
	}
	if input.SourcePriceMode != fiscal.Inclusive && input.SourcePriceMode != fiscal.Exclusive {
		return web.Invalid("source_price_mode", lang.Get(r, "Indicates if Koala prices include VAT."))
	}
	store := services.From(r).Koala
	if !store.ModuleEnabled() {
		return sourceFailure(r, koalasource.ErrModuleDisabled)
	}
	source, err := store.Source(r)
	if err != nil {
		return sourceFailure(r, err)
	}
	if source.Revision != *input.Revision {
		return web.Invalid("brand_id", lang.Get(r, "The Koala source has changed. Reloads the brands."))
	}
	brands, err := source.Brands(r)
	if err != nil {
		return sourceFailure(r, err)
	}
	brand := slices.IndexFunc(brands, func(brand koalasource.Brand) bool { return brand.ID == input.BrandID })
	if brand < 0 {
		return web.Invalid("brand_id", lang.Get(r, "The brand is no longer present in the Koala source."))
	}
	id, err := koalaimport.Start(r, models.CurrentUser(r), source.Settings, brands[brand], input.Selection)
	if err != nil {
		return web.Fail(err)
	}
	if err := jobs.WakeKoala(r, id); err != nil {
		r.Report(err)
	}
	return web.RedirectRoute("catalog.import.jobs.show", "job", id)
}

func sourceFailure(r *web.Request, err error) *web.Response {
	switch {
	case errors.Is(err, koalasource.ErrModuleDisabled), errors.Is(err, koalasource.ErrUnavailable), errors.Is(err, koalasource.ErrLanguages), errors.Is(err, koalasource.ErrBrandLimit):
		return web.Invalid("brand_id", catalogimport.Problem(r, err.Error()))
	case errors.Is(err, koalasource.ErrNotConfigured), errors.Is(err, koalasource.ErrKey):
		return web.Invalid("brand_id", lang.Get(r, "Configure the Koala source and reload the brands."))
	default:
		return web.Fail(err)
	}
}
