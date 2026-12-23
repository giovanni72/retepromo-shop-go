package customergroups

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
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
	NameIT   string      `json:"name_it"`
	NameEN   string      `json:"name_en"`
	Default  bool        `json:"is_default"`
	Enabled  *bool       `json:"quantity_discounts_enabled"`
	Markup   bool        `json:"quantity_markup"`
	Tiers    []tierInput `json:"tiers"`
	Revision *int64      `json:"revision"`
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
		return inertia.Props{"groups": groups.WithQueryString(), "guestGroupID": settings.DefaultID, "defaultGroupID": settings.DefaultID}, nil
	})
	if err != nil {
		return web.Fail(err)
	}
	props["canWrite"] = adminaccess.Current(r).Has(adminaccess.GroupsWrite)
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
	inertia.Flash(r, "toast", lang.Get(r, "Saved customer groups."))
	return web.RedirectRoute("catalog.customer-groups")
}

func save(r *web.Request, id int64, form input, native bool) (int64, error) {
	enabled := len(form.Tiers) != 0
	if form.Enabled != nil {
		enabled = *form.Enabled
	}
	rows, err := validate(r, form, enabled)
	if err != nil {
		return 0, err
	}
	return db.TransactionValue(r, func(ctx context.Context) (int64, error) {
		settings, err := lockSettings(ctx, models.CurrentUser(r))
		if err != nil {
			return 0, err
		}
		if err := checkRevision(r, settings, form.Revision, native); err != nil {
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
				return 0, catalog.Invalid("group", lang.Get(r, "You can configure up to 100 customer groups."))
			}
		}
		if err := checkNames(ctx, current, form); err != nil {
			return 0, err
		}

		values := db.Values{"name_it": form.NameIT, "name_en": form.NameEN,
			"quantity_discounts_enabled": enabled, "quantity_markup": form.Markup}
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

		if native && form.Default {
			settings.DefaultID = id
		}
		return id, updateSettings(ctx, settings)
	})
}

var percentagePattern = regexp.MustCompile(`^[0-9]{1,17}([.,][0-9]{1,2})?$`)

func percentagePoints(value string) (int64, bool) {
	if !percentagePattern.MatchString(value) {
		return 0, false
	}
	whole, fraction, _ := strings.Cut(strings.Replace(value, ",", ".", 1), ".")
	points, err := strconv.ParseInt(whole+(fraction + "00")[:2], 10, 64)
	return points, err == nil
}

func validate(ctx context.Context, form input, enabled bool) ([]db.Values, error) {
	var invalid validation.Errors
	catalog.CheckText(ctx, &invalid, "name_it", form.NameIT, 120, true, false)
	catalog.CheckText(ctx, &invalid, "name_en", form.NameEN, 120, true, false)
	switch {
	case len(form.Tiers) > maxTiers:
		invalid.Add("tiers", lang.Get(ctx, "You can configure up to 30 tiers."))
	case enabled && len(form.Tiers) == 0:
		if form.Markup {
			invalid.Add("tiers", lang.Get(ctx, "Add at least one tier to enable markups."))
		} else {
			invalid.Add("tiers", lang.Get(ctx, "Add at least one tier to enable discounts."))
		}
	}
	seen := map[int]bool{}
	rows := make([]db.Values, 0, len(form.Tiers))
	for _, tier := range form.Tiers {
		rate, valid := percentagePoints(tier.Percentage)
		if !valid || rate < 1 {
			invalid.Add("tiers", lang.Get(ctx, "Enter a positive percentage with up to two decimals."))
			break
		}
		if !form.Markup && rate > 10000 {
			invalid.Add("tiers", lang.Get(ctx, "Enter percentages from 0.01% to 100%."))
			break
		}
		if tier.MinimumQuantity < 1 || tier.MinimumQuantity > catalog.MaxQuantity || seen[tier.MinimumQuantity] {
			invalid.Add("tiers", lang.Get(ctx, "Use distinct quantities from 1 to 999999."))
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
			invalid.Add(name.field, lang.Get(ctx, "A group with this name already exists."))
		}
	}
	if len(invalid) > 0 {
		return &web.InputError{Fields: invalid}
	}
	return nil
}

func lockSettings(ctx context.Context, user *models.User) (customergroups.Settings, error) {
	if _, err := adminaccess.LockActor(ctx, user, adminaccess.GroupsWrite); err != nil {
		return customergroups.Settings{}, err
	}
	if _, err := fiscal.Lock(ctx); err != nil {
		return customergroups.Settings{}, err
	}
	return customergroups.Configuration.LockForUpdate().First[customergroups.Settings](ctx)
}

func updateSettings(ctx context.Context, settings customergroups.Settings) error {
	_, err := customergroups.Configuration.Update(ctx, db.Values{
		"default_customer_group_id": settings.DefaultID,
		"customer_group_revision":   settings.Revision + 1,
	})
	return err
}

func checkRevision(ctx context.Context, settings customergroups.Settings, revision *int64, required bool) error {
	if (required && revision == nil) || (revision != nil && *revision != settings.Revision) {
		return catalog.Invalid("revision", lang.Get(ctx, "Customer groups changed. Reopen the form before saving."))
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
