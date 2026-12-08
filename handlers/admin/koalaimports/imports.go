package koalaimports

import (
	"errors"
	"slices"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/jobs"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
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
		return sourceFailure(koalasource.ErrModuleDisabled)
	}
	source, err := store.Source(r)
	if err != nil {
		return sourceFailure(err)
	}
	brands, err := source.Brands(r)
	if err != nil {
		return sourceFailure(err)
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
		return web.Invalid("brand_id", "Leggi i marchi e scegli quello da importare.")
	}
	if input.TargetBrandID < 1 {
		return web.Invalid("target_brand_id", "Scegli il marchio locale da assegnare ai prodotti.")
	}
	if input.TaxClassID < 1 {
		return web.Invalid("tax_class_id", "Scegli la classe IVA dei prodotti.")
	}
	if input.SourcePriceMode != fiscal.Inclusive && input.SourcePriceMode != fiscal.Exclusive {
		return web.Invalid("source_price_mode", "Indica se i prezzi Koala includono l’IVA.")
	}
	store := services.From(r).Koala
	if !store.ModuleEnabled() {
		return sourceFailure(koalasource.ErrModuleDisabled)
	}
	source, err := store.Source(r)
	if err != nil {
		return sourceFailure(err)
	}
	if source.Revision != *input.Revision {
		return web.Invalid("brand_id", "La sorgente Koala è cambiata. Ricarica i marchi.")
	}
	brands, err := source.Brands(r)
	if err != nil {
		return sourceFailure(err)
	}
	brand := slices.IndexFunc(brands, func(brand koalasource.Brand) bool { return brand.ID == input.BrandID })
	if brand < 0 {
		return web.Invalid("brand_id", "Il marchio non è più presente nella sorgente Koala.")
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

func sourceFailure(err error) *web.Response {
	switch {
	case errors.Is(err, koalasource.ErrModuleDisabled), errors.Is(err, koalasource.ErrUnavailable), errors.Is(err, koalasource.ErrLanguages), errors.Is(err, koalasource.ErrBrandLimit):
		return web.Invalid("brand_id", err.Error())
	case errors.Is(err, koalasource.ErrNotConfigured), errors.Is(err, koalasource.ErrKey):
		return web.Invalid("brand_id", "Configura la sorgente Koala e ricarica i marchi.")
	default:
		return web.Fail(err)
	}
}
