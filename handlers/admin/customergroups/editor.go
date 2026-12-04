package customergroups

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/customergroups"
)

func Create(r *web.Request) *web.Response { return render(r, 0, nil, nil) }

func Edit(r *web.Request) *web.Response {
	id, ok := groupID(r)
	if !ok {
		return web.Abort(404)
	}
	return render(r, id, nil, nil)
}

func StoreFromEditor(r *web.Request) *web.Response { return submit(r, 0) }

func UpdateFromEditor(r *web.Request) *web.Response {
	id, ok := groupID(r)
	if !ok {
		return web.Abort(404)
	}
	return submit(r, id)
}

func submit(r *web.Request, id int64) *web.Response {
	form, err := r.Bind[struct {
		Group  input `json:"group"`
		Add    bool  `json:"add_tier"`
		Remove *int  `json:"remove_tier"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if form.Group.Enabled == nil {
		disabled := false
		form.Group.Enabled = &disabled
	}
	if form.Add || form.Remove != nil {
		switch {
		case form.Add && form.Remove == nil && len(form.Group.Tiers) < maxTiers:
			form.Group.Tiers = append(form.Group.Tiers, tierInput{})
		case !form.Add && form.Remove != nil && *form.Remove >= 0 && *form.Remove < len(form.Group.Tiers):
			form.Group.Tiers = slices.Delete(form.Group.Tiers, *form.Remove, *form.Remove+1)
		default:
			return web.Abort(400)
		}
		return render(r, id, &form.Group, nil)
	}
	savedID, err := save(r, id, form.Group, true)
	if invalid, ok := errors.AsType[*web.InputError](err); ok {
		return render(r, id, &form.Group, invalid.Fields)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(editorPath(savedID)).WithStatus(http.StatusSeeOther).With("group_notice", "Gruppo cliente salvato.")
}

func Destroy(r *web.Request) *web.Response {
	id, ok := groupID(r)
	if !ok {
		return web.Abort(404)
	}
	form, err := r.Bind[struct {
		Revision *int64 `json:"revision"`
		Confirm  bool   `json:"confirm"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	err = db.Transaction(r, func(ctx context.Context) error {
		settings, err := lockSettings(ctx, models.CurrentUser(r))
		if err != nil {
			return err
		}
		if err := checkRevision(settings, form.Revision, true); err != nil {
			return err
		}
		if !form.Confirm {
			return catalog.Invalid("delete", "Conferma l’eliminazione del gruppo.")
		}
		reason, err := deletionBlocked(ctx, id, settings)
		if err != nil {
			return err
		}
		if reason != "" {
			return catalog.Invalid("delete", reason)
		}
		count, err := customergroups.Groups.WhereEq("id", id).Delete(ctx)
		if err == nil && count == 0 {
			return &db.NotFoundError{Table: "customer_groups"}
		}
		if err != nil {
			return err
		}
		return updateSettings(ctx, settings)
	})
	if invalid, ok := errors.AsType[*web.InputError](err); ok {
		return render(r, id, nil, invalid.Fields)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(path).WithStatus(http.StatusSeeOther).With("group_notice", "Gruppo cliente eliminato.")
}

func deletionBlocked(ctx context.Context, id int64, settings customergroups.Settings) (string, error) {
	if id == settings.DefaultID {
		return "Imposta un altro gruppo predefinito prima di eliminare questo gruppo.", nil
	}
	if settings.GuestID != nil && id == *settings.GuestID {
		return "Disattiva l’uso di questo gruppo per gli ospiti prima di eliminarlo.", nil
	}
	assigned, err := db.Table("customers").WhereEq("group_id", id).Exists(ctx)
	if assigned && err == nil {
		return "Assegna i clienti del gruppo a un altro gruppo prima di eliminarlo.", nil
	}
	return "", err
}

func render(r *web.Request, id int64, draft *input, issues validation.Errors) *web.Response {
	props, err := db.TransactionValue(db.Writer(r), func(ctx context.Context) (inertia.Props, error) {
		settings, err := customergroups.Configuration.SharedLock().First[customergroups.Settings](ctx)
		if err != nil {
			return nil, err
		}
		var current customergroups.Group
		var deleteBlocked string
		if id != 0 {
			current, err = customergroups.Groups.Find[customergroups.Group](ctx, id)
			if err != nil {
				return nil, err
			}
			current.Tiers, err = customergroups.Tiers.WhereEq("group_id", id).OrderBy("minimum_quantity").Get[customergroups.Tier](ctx)
			if err != nil {
				return nil, err
			}
			deleteBlocked, err = deletionBlocked(ctx, id, settings)
			if err != nil {
				return nil, err
			}
		}

		form := input{NameIT: current.NameIT, NameEN: current.NameEN, Revision: &settings.Revision,
			Enabled: &current.QuantityDiscountsEnabled, ForGuests: current.QuantityDiscountsForGuests}
		for _, tier := range current.Tiers {
			form.Tiers = append(form.Tiers, tierInput{int(tier.MinimumQuantity), fmt.Sprintf("%d,%02d", tier.BasisPoints/100, tier.BasisPoints%100)})
		}
		if draft != nil {
			form = *draft
		}
		if len(issues.Messages("revision")) == 0 && (form.Revision == nil || *form.Revision != settings.Revision) {
			issues.Add("revision", "I gruppi cliente sono cambiati. Riapri la scheda prima di salvare.")
		}
		return inertia.Props{"form": form, "group": current, "isDefault": id == settings.DefaultID,
			"isGuestGroup": settings.GuestID != nil && *settings.GuestID == id, "deleteBlocked": deleteBlocked}, nil
	})
	if err != nil {
		return web.Fail(err)
	}
	props["action"], props["csrfToken"] = editorPath(id), r.Session().Token()
	props["canWrite"] = adminaccess.Current(r).Has(adminaccess.CustomersWrite)
	props["notice"] = r.Session().Get("group_notice")
	if len(issues) != 0 {
		props["issues"] = issues
		status := http.StatusUnprocessableEntity
		if len(issues.Messages("revision")) != 0 {
			status = http.StatusConflict
		}
		return inertia.Render("Admin/Customers/GroupEditor", props).WithStatus(status)
	}
	return inertia.Render("Admin/Customers/GroupEditor", props)
}
