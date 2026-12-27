package centralimports

import (
	"app/support/shoplocale"
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/cookie"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/catalogimport"
	"app/support/fiscal"
)

const pageSizeCookie = "retepromo_admin_central_page_size"

var pageSizes = []int{10, 25, 50, 100, 200, services.MaxCentralPageSize}

type filters struct {
	PerPage int    `json:"per_page"`
	Brand   int64  `json:"brand"`
	Search  string `json:"q"`
	Status  string `json:"status"`
	After   int64  `json:"after"`
}

type input struct {
	ID                  int64  `json:"id"`
	Action              string `json:"action"`
	Markup              int    `json:"markup"`
	Stock               bool   `json:"stock"`
	TranslationLocale   string `json:"translation_locale"`
	RestoreTranslations bool   `json:"restore_translations"`
	Translations        bool   `json:"translations"`
	Colors              bool   `json:"colors"`
	Images              bool   `json:"images"`
	Prices              bool   `json:"prices"`
	Restore             bool   `json:"restore"`
}

func Index(r *web.Request) *web.Response {
	svc := services.From(r)
	if !svc.CentralEnabled() {
		return web.Abort(http.StatusNotFound)
	}
	if svc.ModuleCentral.Ready(r) != nil {
		return web.Abort(503)
	}
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}
	f.Search = strings.TrimSpace(f.Search)
	if len(f.Search) > 240 || f.After < 0 || f.Brand < -1 {
		return web.Invalid("q", lang.Get(r, "Check the filters."))
	}
	if f.Status == "" {
		f.Status = "pending"
	}
	if f.Status != "imported" && f.Status != "pending" {
		return web.Abort(400)
	}
	saved := r.CookieValue(pageSizeCookie)
	// Older bookmarks include the retired page size. Keep their filters and cursor.
	if f.PerPage == 20 {
		f.PerPage = 0
	}
	remember := f.PerPage != 0 && strconv.Itoa(f.PerPage) != saved
	if f.PerPage == 0 {
		f.PerPage, _ = strconv.Atoi(saved)
		if !slices.Contains(pageSizes, f.PerPage) {
			f.PerPage = 100
		}
	} else if !slices.Contains(pageSizes, f.PerPage) {
		return web.Abort(400)
	}
	page, err := svc.Offers(r, f.Search, f.Status, f.Brand, f.After, f.PerPage)
	if errors.Is(err, services.ErrCatalogBusy) {
		return catalogBusy(r)
	}
	if err != nil {
		return web.Fail(err)
	}
	settings, err := fiscal.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	response := inertia.Render("Admin/Catalog/Central", inertia.Props{
		"importStatus": f.Status, "centralMode": page.PriceMode, "localMode": settings.PriceMode, "localCurrency": settings.Currency,
		"perPage": f.PerPage, "pageSizes": pageSizes,
		"items": page.Items, "more": page.More, "currency": page.Currency,
		"brands": page.Brands, "brand": f.Brand, "search": f.Search, "after": f.After,
	})
	if remember {
		preference := cookie.New(pageSizeCookie, strconv.Itoa(f.PerPage), 180*24*time.Hour)
		preference.Path = "/admin/catalog/central"
		return response.WithCookie(preference)
	}
	return response
}

func Show(r *web.Request) *web.Response {
	svc := services.From(r)
	id, err := r.PathInt("product")
	if err != nil || id <= 0 || !svc.CentralEnabled() {
		return web.Abort(404)
	}
	data, err := svc.Central.Thumbnail(r, id)
	if errors.Is(err, services.ErrCatalogBusy) {
		return catalogBusy(r)
	}
	if err != nil {
		return web.Abort(404)
	}
	return web.Text(string(data)).WithHeader("Content-Type", "image/png").WithHeader("Cache-Control", "private, max-age=120").WithHeader("X-Content-Type-Options", "nosniff")
}

func Store(r *web.Request) *web.Response {
	svc := services.From(r)
	if !svc.CentralEnabled() {
		return web.Abort(404)
	}
	f, err := r.Bind[input]()
	if err != nil {
		return web.Fail(err)
	}
	if f.ID <= 0 || f.Markup < -100 || f.Markup > 1000 || (f.Action != "import" && f.Action != "sync") || (f.Action == "sync" && !f.Images && !f.Prices && !f.Stock && !f.Colors && !f.Translations) || (f.Restore && (!f.Images || f.Action != "sync")) {
		return web.Invalid("id", lang.Get(r, "Check product, fields and percentage."))
	}
	if svc.ModuleCentral.Ready(r) != nil {
		return web.Abort(503)
	}
	if (f.TranslationLocale != "" && (!shoplocale.Known(f.TranslationLocale) || f.TranslationLocale == "it")) || f.RestoreTranslations && (!f.Translations || f.Action != "sync" || f.TranslationLocale == "") {
		return web.Abort(422)
	}
	var conflicts []string
	var sync *catalogimport.SyncOptions
	if f.Action == "sync" {
		sync = &catalogimport.SyncOptions{TranslationLocale: f.TranslationLocale, RestoreTranslations: f.RestoreTranslations, Conflicts: &conflicts, Translations: f.Translations, Images: f.Images, Stock: f.Stock, Prices: f.Prices, Restore: f.Restore, Colors: f.Colors}
	}
	p, err := svc.Offer(r, f.ID, f.Markup, sync)
	if errors.Is(err, services.ErrCatalogBusy) {
		return catalogBusy(r)
	}
	if err != nil {
		return web.Invalid("id", lang.Get(r, "Product not available. Check images and percentage."))
	}
	if !svc.CentralEnabled() {
		return web.Abort(404)
	}
	created := false
	missing := []string{}
	err = db.Transaction(r, func(ctx context.Context) error {
		role, e := adminaccess.CheckActor(ctx, adminaccess.ProductsImport)
		if e != nil {
			return e
		}
		if f.RestoreTranslations && !role.Has(adminaccess.ProductsWrite) {
			return catalog.Invalid("restore_translations", lang.Get(r, "Insufficient permissions."))
		}
		if f.Restore && !role.Has(adminaccess.MediaRead) {
			return catalog.Invalid("restore", lang.Get(r, "Media read permission is required."))
		}
		if sync != nil {
			sync.Brands = role.Has(adminaccess.BrandsWrite)
			sync.Categories = role.Has(adminaccess.CategoriesWrite)
			e = p.Sync(ctx, *sync)
		} else {
			_, created, e = p.Import(ctx)
		}
		if e == nil && (created || f.Colors && sync != nil) {
			missing, e = p.MissingColors(ctx)
		}
		return e
	})
	if errors.Is(err, catalogimport.ErrProductLimit) {
		return web.Invalid("id", lang.Get(r, catalog.ProductLimitMessage))
	}
	if errors.Is(err, catalogimport.ErrTaxClassMatch) {
		return web.Invalid("tax_class_id", p.TaxClass.ImportWarning(r))
	}
	for _, problem := range []error{catalogimport.ErrBrandConflict, catalogimport.ErrBrandPermission} {
		if errors.Is(err, problem) {
			return web.Invalid("id", catalogimport.Problem(r, problem.Error()))
		}
	}
	if err != nil {
		var invalid *web.InputError
		if errors.As(err, &invalid) {
			return web.Fail(invalid)
		}
		return web.Invalid("id", lang.Get(r, "If the problem persists, send the product code to support."))
	}
	return web.JSON(map[string]any{"created": created, "missing_colors": missing, "translation_conflicts": conflicts}).WithHeader("Cache-Control", "no-store")
}

func catalogBusy(ctx context.Context) *web.Response {
	return web.Abortf(http.StatusServiceUnavailable, "%s", lang.Get(ctx, "The central catalog is busy. Try again shortly.")).
		WithHeader("Retry-After", "1").
		WithHeader("Cache-Control", "no-store")
}
