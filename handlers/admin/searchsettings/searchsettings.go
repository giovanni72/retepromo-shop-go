package searchsettings

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/operationlog"
)

func Edit(r *web.Request) *web.Response {
	input, err := r.Query[struct {
		Store string `json:"store"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	svc := services.From(r)
	dictionary, err := catalog.Dictionary(r)
	if err != nil {
		return web.Fail(err)
	}
	shared, offline := svc.SharedSearchAliases(r)
	stores := []string{}
	var misses []catalog.SearchMiss
	unavailable := false
	found := input.Store == ""
	if svc.Network != nil && adminaccess.Current(r).Owner() {
		for _, s := range svc.Network.Panel() {
			stores = append(stores, s.Domain)
			if s.Domain == input.Store {
				found = true
				misses, err = svc.Network.SearchMisses(r, s.Domain, s.Reference)
				unavailable = err != nil
			}
		}
	}
	if !found {
		return web.Abort(404)
	}
	if input.Store == "" {
		misses, err = catalog.SearchMisses(r)
		if err != nil {
			return web.Fail(err)
		}
	}
	return inertia.Render("Admin/Settings/Search", inertia.Props{
		"revision": dictionary.Revision, "entries": dictionary.Entries.V, "shared": shared, "offline": offline,
		"central": svc.Network != nil, "misses": misses, "stores": stores, "selected": input.Store, "unavailable": unavailable,
	}).WithHeader("Cache-Control", "private, no-store")
}

func Update(r *web.Request) *web.Response {
	input, err := r.Bind[struct {
		Revision *int64                `json:"revision"`
		Entries  []catalog.SearchAlias `json:"entries"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	for i, e := range input.Entries {
		input.Entries[i] = catalog.SearchAlias{Alias: catalog.SearchPhrase(e.Alias), Term: catalog.SearchPhrase(e.Term)}
	}
	if input.Entries == nil || !catalog.ValidAliases(input.Entries) {
		return web.Fail(catalog.Invalid("entries", lang.Get(r, "Enter unique synonyms and distinct target terms without chains.")))
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.SettingsWrite); err != nil {
			return err
		}
		if input.Revision == nil || *input.Revision < 0 {
			return catalog.Invalid("revision", lang.Get(ctx, "Reload the settings and try again."))
		}
		updated, err := db.Table("store_search_dictionary").WhereEq("id", 1).WhereEq("revision", *input.Revision).Update(ctx, db.Values{
			"entries": db.NewJSON(input.Entries), "revision": *input.Revision + 1,
		})
		if err == nil && updated == 0 {
			return catalog.Invalid("revision", lang.Get(ctx, "The settings have changed. Reload and try again."))
		}
		return err
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Search dictionary saved."))
	return web.RedirectRoute("settings.search")
}
