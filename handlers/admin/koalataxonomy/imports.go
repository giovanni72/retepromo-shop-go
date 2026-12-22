package koalataxonomy

import (
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/jobs"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/catalogimport"
	"app/support/koalaimport"
)

func Create(r *web.Request) *web.Response {
	store := services.From(r).Koala
	source, err := store.View(r)
	if err != nil {
		return web.Fail(err)
	}
	ftp, err := store.ViewFTP(r)
	if err != nil {
		return web.Fail(err)
	}
	logos := store.ModuleEnabled() && ftp.Configured && adminaccess.Current(r).Has(adminaccess.MediaWrite)
	return inertia.Render("Admin/Catalog/KoalaTaxonomy", inertia.Props{"configured": source.Configured,
		"sourceRevision": source.Revision, "logosAvailable": logos, "moduleEnabled": store.ModuleEnabled()}).WithHeader("Cache-Control", "no-store")
}

func Store(r *web.Request) *web.Response {
	var input struct {
		Kind        string `json:"kind"`
		Revision    *int64 `json:"source_revision"`
		ImportLogos bool   `json:"import_logos"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if input.Kind != catalogimport.Categories && input.Kind != catalogimport.Brands {
		return web.Invalid("kind", lang.Get(r, "Choose categories or brands."))
	}
	if err := adminaccess.Require(r, catalogimport.WritePermission(input.Kind)); err != nil {
		return web.Fail(err)
	}
	if input.Revision == nil {
		return web.Invalid("source_revision", lang.Get(r, "Reload Koala configuration."))
	}
	id, err := koalaimport.StartTaxonomy(r, models.CurrentUser(r), input.Kind, *input.Revision, input.ImportLogos)
	if err != nil {
		return web.Fail(err)
	}
	if err := jobs.WakeKoala(r, id); err != nil {
		r.Report(err)
	}
	return web.RedirectRoute("catalog.import.jobs.show", "job", id)
}
