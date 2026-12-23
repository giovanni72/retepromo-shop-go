package orderstatuses

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/support/adminaccess"
	"app/support/checkout"
	"app/support/fiscal"
)

func Create(r *web.Request) *web.Response { return render(r, 0, nil, nil) }

func Edit(r *web.Request) *web.Response {
	id, ok := statusID(r)
	if !ok {
		return web.Abort(404)
	}
	return render(r, id, nil, nil)
}

func StoreFromEditor(r *web.Request) *web.Response { return submit(r, 0) }

func UpdateFromEditor(r *web.Request) *web.Response {
	id, ok := statusID(r)
	if !ok {
		return web.Abort(404)
	}
	return submit(r, id)
}

func DestroyFromEditor(r *web.Request) *web.Response {
	id, ok := statusID(r)
	if !ok {
		return web.Abort(404)
	}
	form, err := r.Bind[deleteInput]()
	if err != nil {
		return web.Fail(err)
	}
	err = destroy(r, id, form, true)
	if invalid, ok := errors.AsType[*web.InputError](err); ok {
		return render(r, id, nil, invalid.Fields)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(path).WithStatus(http.StatusSeeOther).With("order_status_notice", lang.Get(r, "Order status deleted."))
}

func submit(r *web.Request, id int64) *web.Response {
	var form settingsInput
	err := r.BindInto(&form)
	var savedID int64
	if err == nil {
		savedID, err = save(r, id, form, true)
	}
	if invalid, ok := errors.AsType[*web.InputError](err); ok {
		return render(r, id, &form, invalid.Fields)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(editorPath(savedID)).WithStatus(http.StatusSeeOther).With("order_status_notice", lang.Get(r, "Order status saved."))
}

func render(r *web.Request, id int64, draft *settingsInput, issues validation.Errors) *web.Response {
	props, err := db.TransactionValue(db.Writer(r), func(ctx context.Context) (inertia.Props, error) {
		if _, err := fiscal.SettingsTable.SharedLock().Find[fiscal.Settings](ctx, 1); err != nil {
			return nil, err
		}
		revisions, err := checkout.LoadMethodRevisions(ctx)
		if err != nil {
			return nil, err
		}
		form := settingsInput{Color: "#64748b", PaymentRevision: &revisions.Payment}
		status := checkout.OrderStatus{Role: checkout.StatusCustom}
		var use statusUse
		if id != 0 {
			status, err = checkout.OrderStatuses.Find[checkout.OrderStatus](ctx, id)
			if err != nil {
				return nil, err
			}
			use, err = references(ctx, status)
			if err != nil {
				return nil, err
			}
			form = settingsInput{
				Production: status.Production,
				LockEdits:  status.LockEdits, Description: status.Description, Disabled: status.Disabled, Hidden: status.Hidden, IsDefault: status.IsDefault, Notify: status.Notify,
				SubjectIt: status.SubjectIt, SubjectEn: status.SubjectEn, BodyIt: status.BodyIt, BodyEn: status.BodyEn,
				Icon: status.Icon, ShowSummary: status.ShowSummary, ShowTracking: status.ShowTracking,
				NameIT: status.NameIT, NameEN: status.NameEN, Color: status.Color, SortOrder: status.SortOrder,
				Revision: &status.Revision, PaymentRevision: &revisions.Payment}
		}
		if draft != nil {
			form = *draft
		}
		return inertia.Props{"form": form, "status": status, "references": use}, nil
	})
	if err != nil {
		return web.Fail(err)
	}
	props["action"], props["csrfToken"] = editorPath(id), r.Session().Token()
	props["canWrite"] = adminaccess.Current(r).Has(adminaccess.StatusesWrite)
	props["notice"] = r.Session().Get("order_status_notice")
	if len(issues) != 0 {
		props["issues"] = issues
		code := http.StatusUnprocessableEntity
		if len(issues.Messages("revision")) > 0 || len(issues.Messages("payment_revision")) > 0 {
			code = http.StatusConflict
		}
		return inertia.Render("Admin/Orders/StatusEditor", props).WithStatus(code)
	}
	return inertia.Render("Admin/Orders/StatusEditor", props)
}

type paymentReference struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type statusUse struct {
	Payments []paymentReference `json:"payments"`
	Orders   bool               `json:"orders"`
}

func references(ctx context.Context, status checkout.OrderStatus) (statusUse, error) {
	var use statusUse
	var err error
	use.Payments, err = checkout.Methods.WhereEq("initial_status_id", status.ID).Select("id", "name").
		OrderBy("name").OrderBy("id").Get[paymentReference](ctx)
	if err != nil {
		return statusUse{}, err
	}
	use.Orders, err = checkout.Orders.WhereEq("display_status_id", status.ID).Exists(ctx)
	if err != nil || use.Orders {
		return use, err
	}
	use.Orders, err = checkout.OrderStatusHistory.WhereEq("status_id", status.ID).Exists(ctx)
	return use, err
}

func editorPath(id int64) string {
	if id == 0 {
		return path + "/new"
	}
	return path + "/" + strconv.FormatInt(id, 10)
}
