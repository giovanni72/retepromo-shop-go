package customergroups

import (
	"context"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/customergroups"
	"app/support/fiscal"
)

const path = "/admin/catalog/customer-groups"
const maxTiers = 30

type input struct {
	NameIT    string      `json:"name_it"`
	NameEN    string      `json:"name_en"`
	Default   bool        `json:"is_default"`
	Enabled   *bool       `json:"quantity_discounts_enabled"`
	ForGuests bool        `json:"quantity_discounts_for_guests"`
	Tiers     []tierInput `json:"tiers"`
	Revision  *int64      `json:"revision"`
}

type tierInput struct {
	MinimumQuantity int    `json:"minimum_quantity"`
	Percentage      string `json:"percentage"`
}

func Index(r *web.Request) *web.Response {
	type row struct {
		customergroups.Group
		TierCount int64 `json:"tier_count"`
	}
	props, err := db.TransactionValue(db.Writer(r), func(ctx context.Context) (inertia.Props, error) {
		settings, err := customergroups.Configuration.SharedLock().First[customergroups.Settings](ctx)
		if err != nil {
			return nil, err
		}
		groups, err := customergroups.Groups.Select("customer_groups.*").
			SelectRaw("(SELECT count(*) FROM customer_group_quantity_tiers WHERE group_id = customer_groups.id) AS tier_count").
			OrderBy("name_it").OrderBy("id").Paginate[row](ctx, r.Page(20))
		if err != nil {
			return nil, err
		}
		return inertia.Props{"groups": groups.WithQueryString(), "guestGroupID": settings.GuestID, "defaultGroupID": settings.DefaultID}, nil
	})
	if err != nil {
		return web.Fail(err)
	}
	props["canWrite"] = adminaccess.Current(r).Has(adminaccess.CustomersWrite)
	props["notice"] = r.Session().Get("group_notice")
	return inertia.Render("Admin/Customers/Groups", props)
}

func Store(r *web.Request) *web.Response { return saveLegacy(r, 0) }

func Update(r *web.Request) *web.Response {
	id, ok := groupID(r)
	if !ok {
		return web.Abort(404)
	}
	return saveLegacy(r, id)
}

func saveLegacy(r *web.Request, id int64) *web.Response {
	form, err := r.Bind[input]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := save(r, id, form, false); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Gruppi cliente salvati.")
	return web.RedirectRoute("catalog.customer-groups")
}

func save(r *web.Request, id int64, form input, native bool) (int64, error) {
	enabled := len(form.Tiers) != 0
	if form.Enabled != nil {
		enabled = *form.Enabled
	}
	rows, err := validate(form, enabled)
	if err != nil {
		return 0, err
	}
	return db.TransactionValue(r, func(ctx context.Context) (int64, error) {
		settings, err := lockSettings(ctx, models.CurrentUser(r))
		if err != nil {
			return 0, err
		}
		if err := checkRevision(settings, form.Revision, native); err != nil {
			return 0, err
		}

		var current customergroups.Group
		if id != 0 {
			current, err = customergroups.Groups.Find[customergroups.Group](ctx, id)
			if err != nil {
				return 0, err
			}
		} else {
			count, err := customergroups.Groups.Count(ctx)
			if err != nil {
				return 0, err
			}
			if count >= 100 {
				return 0, catalog.Invalid("group", "Puoi configurare al massimo 100 gruppi cliente.")
			}
		}
		if err := checkNames(ctx, current, form); err != nil {
			return 0, err
		}

		guest := current.QuantityDiscountsForGuests
		if native {
			guest = form.ForGuests
		}
		values := db.Values{"name_it": form.NameIT, "name_en": form.NameEN,
			"quantity_discounts_enabled": enabled, "quantity_discounts_for_guests": guest}
		if id == 0 {
			id, err = customergroups.Groups.InsertGetID(ctx, values)
		} else {
			_, err = customergroups.Groups.WhereEq("id", id).Update(ctx, values)
		}
		if err != nil {
			return 0, err
		}
		if _, err := customergroups.Tiers.WhereEq("group_id", id).Delete(ctx); err != nil {
			return 0, err
		}
		if len(rows) > 0 {
			for _, row := range rows {
				row["group_id"] = id
			}
			if err := customergroups.Tiers.Insert(ctx, rows...); err != nil {
				return 0, err
			}
		}

		if native {
			switch {
			case form.Default && settings.DefaultID != id:
				settings.DefaultID, settings.GuestID = id, nil
				if guest {
					settings.GuestID = &id
				}
			case settings.DefaultID == id && guest:
				settings.GuestID = &id
			case !guest && settings.GuestID != nil && *settings.GuestID == id:
				settings.GuestID = nil
			}
		}
		return id, updateSettings(ctx, settings)
	})
}

func validate(form input, enabled bool) ([]db.Values, error) {
	var invalid validation.Errors
	catalog.CheckText(&invalid, "name_it", form.NameIT, 120, true, false)
	catalog.CheckText(&invalid, "name_en", form.NameEN, 120, true, false)
	switch {
	case len(form.Tiers) > maxTiers:
		invalid.Add("tiers", "Puoi configurare fino a 30 fasce.")
	case enabled && len(form.Tiers) == 0:
		invalid.Add("tiers", "Aggiungi almeno una fascia per attivare gli sconti.")
	}
	seen := map[int]bool{}
	rows := make([]db.Values, 0, len(form.Tiers))
	for _, tier := range form.Tiers {
		rate, valid := catalog.PriceCents(tier.Percentage)
		if !valid || rate < 1 || rate > 10000 || tier.MinimumQuantity < 1 || tier.MinimumQuantity > catalog.MaxQuantity || seen[tier.MinimumQuantity] {
			invalid.Add("tiers", "Usa quantità distinte da 1 a 999999 e sconti maggiori di 0 fino al 100%.")
			break
		}
		seen[tier.MinimumQuantity] = true
		rows = append(rows, db.Values{"minimum_quantity": tier.MinimumQuantity, "basis_points": rate})
	}
	if len(invalid) > 0 {
		return nil, &web.InputError{Fields: invalid}
	}
	return rows, nil
}

func checkNames(ctx context.Context, group customergroups.Group, form input) error {
	others := customergroups.Groups.WhereRaw("id <> ?", group.ID)
	var invalid validation.Errors
	for _, name := range []struct{ field, previous, current string }{
		{"name_it", group.NameIT, form.NameIT}, {"name_en", group.NameEN, form.NameEN},
	} {
		if name.previous == name.current {
			continue
		}
		exists, err := others.WhereRaw("lower("+name.field+") = lower(?)", name.current).Exists(ctx)
		if err != nil {
			return err
		}
		if exists {
			invalid.Add(name.field, "Esiste già un gruppo con questo nome.")
		}
	}
	if len(invalid) > 0 {
		return &web.InputError{Fields: invalid}
	}
	return nil
}

func UpdateGuest(r *web.Request) *web.Response {
	form, err := r.Bind[struct {
		GroupID *int64 `json:"group_id"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	err = db.Transaction(r, func(ctx context.Context) error {
		settings, err := lockSettings(ctx, models.CurrentUser(r))
		if err != nil {
			return err
		}
		if settings.GuestID != nil {
			if _, err := customergroups.Groups.WhereEq("id", *settings.GuestID).Update(ctx,
				db.Values{"quantity_discounts_for_guests": false}); err != nil {
				return err
			}
		}
		if form.GroupID != nil {
			count, err := customergroups.Groups.WhereEq("id", *form.GroupID).Update(ctx,
				db.Values{"quantity_discounts_for_guests": true})
			if err != nil {
				return err
			}
			if count != 1 {
				return catalog.Invalid("group_id", "Scegli un gruppo esistente.")
			}
		}
		settings.GuestID = form.GroupID
		return updateSettings(ctx, settings)
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Gruppo per gli ospiti salvato.")
	return web.RedirectRoute("catalog.customer-groups")
}

func lockSettings(ctx context.Context, user *models.User) (customergroups.Settings, error) {
	if _, err := adminaccess.LockActor(ctx, user, adminaccess.CustomersWrite); err != nil {
		return customergroups.Settings{}, err
	}
	if _, err := fiscal.Lock(ctx); err != nil {
		return customergroups.Settings{}, err
	}
	return customergroups.Configuration.LockForUpdate().First[customergroups.Settings](ctx)
}

func updateSettings(ctx context.Context, settings customergroups.Settings) error {
	_, err := customergroups.Configuration.Update(ctx, db.Values{
		"default_customer_group_id": settings.DefaultID, "guest_group_id": settings.GuestID,
		"customer_group_revision": settings.Revision + 1,
	})
	return err
}

func checkRevision(settings customergroups.Settings, revision *int64, required bool) error {
	if (required && revision == nil) || (revision != nil && *revision != settings.Revision) {
		return catalog.Invalid("revision", "I gruppi cliente sono cambiati. Riapri la scheda prima di salvare.")
	}
	return nil
}

func groupID(r *web.Request) (int64, bool) {
	id, err := r.PathInt("group")
	return id, err == nil && id > 0
}

func editorPath(id int64) string {
	if id == 0 {
		return path + "/new"
	}
	return path + "/" + strconv.FormatInt(id, 10)
}
