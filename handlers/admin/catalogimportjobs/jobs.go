package catalogimportjobs

import (
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/jobs"
	"app/models"
	"app/services"
	"app/support/catalogimport"
)

func Index(r *web.Request) *web.Response {
	jobs, err := catalogimport.VisibleJobs(r, models.CurrentUser(r).ID).
		OrderByDesc("id").Paginate[catalogimport.Job](r, r.Page(20))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Catalog/ImportJobs", inertia.Props{"jobs": jobs.WithQueryString()}).
		WithHeader("Cache-Control", "no-store")
}

func Show(r *web.Request) *web.Response {
	id, err := r.PathInt("job")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	job, err := catalogimport.VisibleJobs(r, models.CurrentUser(r).ID).Find[catalogimport.Job](r, id)
	if err != nil {
		return web.Fail(err)
	}
	items := catalogimport.Items.WhereEq("job_id", job.ID)
	page, err := items.Select("id", "source_id", "model", "name", "state", "problem", "product_id", "category_id", "brand_id", "processed_at").
		OrderBy("id").Paginate[catalogimport.Item](r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}
	for i := range page.Items() {
		item := &page.Items()[i]
		item.Problem = catalogimport.Problem(r, item.Problem)
		switch item.Name {
		case "Albero delle categorie":
			item.Name = lang.Get(r, "Category tree")
		case "Elenco dei marchi":
			item.Name = lang.Get(r, "Brand list")
		}
	}
	counts, err := items.Select("state").SelectRaw("count(*) AS count").GroupBy("state").Get[struct {
		State string `json:"state"`
		Count int    `json:"count"`
	}](r)
	if err != nil {
		return web.Fail(err)
	}
	totals := map[string]int{"pending": 0, "imported": 0, "skipped": 0, "failed": 0}
	for _, row := range counts {
		totals[row.State] = row.Count
	}
	mediaTotals := map[string]int{"pending": 0, "completed": 0, "warning": 0, "failed": 0}
	type mediaResult struct {
		ItemID  int64  `json:"item_id"`
		State   string `json:"state"`
		Problem string `json:"problem"`
	}
	itemMedia := map[int64]mediaResult{}
	if job.ImportsMedia {
		counts, err := catalogimport.MediaWork.WhereEq("job_id", job.ID).Select("state").SelectRaw("count(*) AS count").GroupBy("state").Get[struct {
			State string `json:"state"`
			Count int    `json:"count"`
		}](r)
		if err != nil {
			return web.Fail(err)
		}
		for _, row := range counts {
			mediaTotals[row.State] = row.Count
		}
		ids := make([]int64, 0, len(page.Items()))
		for _, item := range page.Items() {
			ids = append(ids, item.ID)
		}
		if len(ids) > 0 {
			rows, err := catalogimport.MediaWork.WhereIn("item_id", ids).Select("item_id", "state", "problem").Get[mediaResult](r)
			if err != nil {
				return web.Fail(err)
			}
			for _, row := range rows {
				row.Problem = catalogimport.Problem(r, row.Problem)
				itemMedia[row.ItemID] = row
			}
		}
	}
	return inertia.Render("Admin/Catalog/ImportJob", inertia.Props{"resumeBlocked": catalogimport.IsKoala(job) && services.From(r).Managed && !services.From(r).Koala.ModuleEnabled(), "job": job, "items": page.WithQueryString(),
		"totals": totals, "mediaTotals": mediaTotals, "itemMedia": itemMedia}).
		WithHeader("Cache-Control", "no-store")
}

func Update(r *web.Request) *web.Response {
	id, err := r.PathInt("job")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	var input struct {
		Generation *int64 `json:"generation"`
		Paused     *bool  `json:"paused"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if input.Generation == nil || *input.Generation < 0 || input.Paused == nil {
		return web.Invalid("generation", lang.Get(r, "Reload the lot before you try again."))
	}
	if svc := services.From(r); !*input.Paused && svc.Managed && !svc.Koala.ModuleEnabled() {
		job, err := catalogimport.VisibleJobs(r, models.CurrentUser(r).ID).Find[catalogimport.Job](r, id)
		if err != nil {
			return web.Fail(err)
		}
		if catalogimport.IsKoala(job) {
			return web.Invalid("generation", lang.Get(r, "Koala imports are not allowed in the contract."))
		}
	}
	if err := catalogimport.SetPaused(r, models.CurrentUser(r), id, *input.Generation, *input.Paused); err != nil {
		return web.Fail(err)
	}
	message := lang.Get(r, "Import resumed.")
	if *input.Paused {
		message = lang.Get(r, "Import paused.")
	} else if err := jobs.WakeKoala(r, id); err != nil {
		r.Report(err)
	}
	inertia.Flash(r, "toast", message)
	return web.RedirectRoute("catalog.import.jobs.show", "job", id)
}
