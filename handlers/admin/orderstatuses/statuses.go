package orderstatuses

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/checkout"
	"app/support/fiscal"
	"app/support/operationlog"
)

const path = "/admin/settings/order-statuses"
const systemStatus = "The status is linked to a store operation."

func Index(r *web.Request) *web.Response {
	page, err := checkout.OrderStatuses.OrderBy("sort_order").OrderBy("id").Paginate[checkout.OrderStatus](r, r.Page(20))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Orders/Statuses", inertia.Props{
		"statuses": page.WithQueryString(), "canWrite": adminaccess.Current(r).Has(adminaccess.StatusesWrite),
		"notice": r.Session().Get("order_status_notice"),
	})
}

type settingsInput struct {
	Production      bool   `json:"production"`
	LockEdits       bool   `json:"lock_edits"`
	Description     string `json:"description" db:"description"`
	Disabled        bool   `json:"disabled" db:"disabled"`
	Hidden          bool   `json:"hidden" db:"hidden"`
	IsDefault       bool   `json:"is_default" db:"is_default"`
	Notify          bool   `json:"notify" db:"notify"`
	SubjectIt       string `json:"subject_it" db:"subject_it"`
	SubjectEn       string `json:"subject_en" db:"subject_en"`
	BodyIt          string `json:"body_it" db:"body_it"`
	BodyEn          string `json:"body_en" db:"body_en"`
	Icon            string `json:"icon" db:"icon"`
	ShowSummary     bool   `json:"show_summary" db:"show_summary"`
	ShowTracking    bool   `json:"show_tracking" db:"show_tracking"`
	Options         bool   `json:"options"`
	NameIT          string `json:"name_it"`
	NameEN          string `json:"name_en"`
	Color           string `json:"color"`
	SortOrder       int    `json:"sort_order"`
	Revision        *int64 `json:"revision"`
	PaymentRevision *int64 `json:"payment_revision"`
}

type deleteInput struct {
	Revision        *int64 `json:"revision"`
	PaymentRevision *int64 `json:"payment_revision"`
	Confirm         bool   `json:"confirm"`
}

func Store(r *web.Request) *web.Response { return saveLegacy(r, 0) }

func Update(r *web.Request) *web.Response {
	id, ok := statusID(r)
	if !ok {
		return web.Abort(404)
	}
	return saveLegacy(r, id)
}

func Destroy(r *web.Request) *web.Response {
	id, ok := statusID(r)
	if !ok {
		return web.Abort(404)
	}
	form, err := r.Bind[deleteInput]()
	if err != nil {
		return web.Fail(err)
	}
	return saved(r, destroy(r, id, form, false))
}

func saveLegacy(r *web.Request, id int64) *web.Response {
	form, err := r.Bind[settingsInput]()
	if err != nil {
		return web.Fail(err)
	}
	_, err = save(r, id, form, false)
	return saved(r, err)
}

func save(r *web.Request, id int64, input settingsInput, native bool) (int64, error) {
	input.Color = strings.ToLower(input.Color)
	var invalid validation.Errors
	catalog.CheckText(r, &invalid, "name_it", input.NameIT, 120, true, false)
	catalog.CheckText(r, &invalid, "name_en", input.NameEN, 120, true, false)
	if checkout.PaymentLabel(input.NameIT, input.NameEN) {
		invalid.Add("name_it", lang.Get(r, "Paid is reserved for payment."))
	}
	if !checkout.ValidStatusColor(input.Color) {
		invalid.Add("color", lang.Get(r, "Use a six-digit hexadecimal color."))
	}
	if input.SortOrder < 0 || input.SortOrder > 9999 {
		invalid.Add("sort_order", lang.Get(r, "Enter a position from 0 to 9999."))
	}
	catalog.CheckText(r, &invalid, "description", input.Description, 500, false, true)
	catalog.CheckText(r, &invalid, "icon", input.Icon, 12, false, false)
	for key, value := range map[string]string{"subject_it": input.SubjectIt, "subject_en": input.SubjectEn} {
		catalog.CheckText(r, &invalid, key, value, 160, false, false)
	}
	for key, value := range map[string]string{"body_it": input.BodyIt, "body_en": input.BodyEn} {
		catalog.CheckText(r, &invalid, key, value, 3000, false, true)
	}
	if input.Hidden && input.Notify || (input.Disabled || input.Production) && input.IsDefault {
		invalid.Add("options", lang.Get(r, "An internal state cannot send emails and a deactivated or production status cannot be defaulted."))
	}
	if len(invalid) > 0 {
		return 0, &web.InputError{Fields: invalid}
	}

	savedID, err := operationlog.TransactionValue(r, func(ctx context.Context) (int64, error) {
		if err := lockConfiguration(ctx, models.CurrentUser(r), input.PaymentRevision, native); err != nil {
			return 0, err
		}
		values := db.Values{"name_it": input.NameIT, "name_en": input.NameEN, "color": input.Color, "sort_order": input.SortOrder}
		if input.Options {
			values["production"] = input.Production
			values["lock_edits"] = input.LockEdits
			values["description"] = input.Description
			values["disabled"] = input.Disabled
			values["hidden"] = input.Hidden
			values["is_default"] = input.IsDefault
			values["notify"] = input.Notify
			values["subject_it"] = input.SubjectIt
			values["subject_en"] = input.SubjectEn
			values["body_it"] = input.BodyIt
			values["body_en"] = input.BodyEn
			values["icon"] = input.Icon
			values["show_summary"] = input.ShowSummary
			values["show_tracking"] = input.ShowTracking
			if input.IsDefault {
				if _, err := checkout.OrderStatuses.WhereEq("is_default", true).Where("id", "<>", id).Update(ctx, db.Values{"is_default": false, "revision": db.Raw("revision + 1")}); err != nil {
					return 0, err
				}
			}
		}
		if id == 0 {
			count, err := checkout.OrderStatuses.Count(ctx)
			if err != nil {
				return 0, err
			}
			if count >= 1000 {
				return 0, catalog.Invalid("name_it", lang.Get(r, "It has been reached the limit of 1000 states order."))
			}
			return checkout.OrderStatuses.InsertGetID(ctx, values)
		}
		current, err := lockStatus(ctx, id, input.Revision)
		if err != nil {
			return 0, err
		}
		if input.Options {
			if current.Role == checkout.StatusCompleted {
				values["lock_edits"] = true
			}
			if current.Role != checkout.StatusCustom && (input.Disabled || input.Hidden || input.Production || !current.Manual() && (input.IsDefault || input.Notify && current.Role != checkout.StatusCompleted)) {
				return 0, catalog.Invalid("options", lang.Get(r, "This option is not available for system status."))
			}
			if input.Disabled || input.Production {
				used, err := checkout.Methods.WhereEq("initial_status_id", id).Exists(ctx)
				if err != nil {
					return 0, err
				}
				if used {
					return 0, catalog.Invalid("options", lang.Get(r, "Change the initial status of the payment method first."))
				}
			}
		}
		values["revision"] = current.Revision + 1
		_, err = checkout.OrderStatuses.WhereEq("id", id).Update(ctx, values)
		return id, err
	})
	switch catalog.Constraint(err) {
	case "shop_order_status_name_it":
		err = catalog.Invalid("name_it", lang.Get(r, "There is already a state with this Italian name."))
	case "shop_order_status_name_en":
		err = catalog.Invalid("name_en", lang.Get(r, "There is already a state with this English name."))
	}
	return savedID, err
}

func destroy(r *web.Request, id int64, input deleteInput, native bool) error {
	if !input.Confirm {
		return catalog.Invalid("confirm", lang.Get(r, "Confirm deletion of the state."))
	}
	err := operationlog.Transaction(r, func(ctx context.Context) error {
		if err := lockConfiguration(ctx, models.CurrentUser(r), input.PaymentRevision, native); err != nil {
			return err
		}
		status, err := lockStatus(ctx, id, input.Revision)
		if err != nil {
			return err
		}
		if status.Role != checkout.StatusCustom || status.IsDefault {
			return catalog.Invalid("confirm", lang.Get(ctx, systemStatus))
		}
		_, err = checkout.OrderStatuses.WhereEq("id", id).Delete(ctx)
		return err
	})
	if db.FailureOf(err) == db.ForeignKeyViolation {
		return catalog.Invalid("confirm", lang.Get(r, "The state is used by a payment method or in the order history."))
	}
	return err
}

func lockConfiguration(ctx context.Context, user *models.User, revision *int64, required bool) error {
	if _, err := adminaccess.LockActor(ctx, user, adminaccess.StatusesWrite); err != nil {
		return err
	}
	if _, err := fiscal.Lock(ctx); err != nil {
		return err
	}
	if !required && revision == nil {
		return nil
	}
	revisions, err := checkout.LoadMethodRevisions(ctx)
	if err != nil {
		return err
	}
	if revision == nil || *revision != revisions.Payment {
		return catalog.Invalid("payment_revision", lang.Get(ctx, "Order states or payment methods have changed. Open the card before saving."))
	}
	return nil
}

func lockStatus(ctx context.Context, id int64, revision *int64) (checkout.OrderStatus, error) {
	status, err := checkout.OrderStatuses.LockForUpdate().Find[checkout.OrderStatus](ctx, id)
	if err != nil {
		return status, err
	}
	if revision == nil || *revision != status.Revision {
		return status, catalog.Invalid("revision", lang.Get(ctx, "The state has changed. Reopen the card before saving."))
	}
	return status, nil
}

func statusID(r *web.Request) (int64, bool) {
	id, err := r.PathInt("status")
	return id, err == nil && id > 0
}

func saved(r *web.Request, err error) *web.Response {
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "updated order states."))
	return web.RedirectRoute("settings.order-statuses")
}
