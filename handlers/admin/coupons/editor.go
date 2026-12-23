package coupons

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/support/adminaccess"
	"app/support/coupons"
	"app/support/fiscal"
)

func Create(r *web.Request) *web.Response { return render(r, 0, nil, nil) }

func Edit(r *web.Request) *web.Response {
	id, ok := couponID(r)
	if !ok {
		return web.Abort(404)
	}
	return render(r, id, nil, nil)
}

func StoreFromEditor(r *web.Request) *web.Response { return submit(r, 0) }

func UpdateFromEditor(r *web.Request) *web.Response {
	id, ok := couponID(r)
	if !ok {
		return web.Abort(404)
	}
	return submit(r, id)
}

func submit(r *web.Request, id int64) *web.Response {
	if r.IsPrecognitive() {
		return checkDiscount(r)
	}
	filter, err := readFilters(r)
	if err != nil {
		return web.Fail(err)
	}
	var form input
	err = r.BindInto(&form)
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
	return web.Redirect(path+"/"+strconv.FormatInt(savedID, 10)+filter.suffix()).With("coupon_notice", lang.Get(r, "Coupon saved."))
}

func render(r *web.Request, id int64, draft *input, issues validation.Errors) *web.Response {
	filter, err := readFilters(r)
	if err != nil {
		return web.Fail(err)
	}
	props, err := db.TransactionValue(db.Writer(r), func(ctx context.Context) (inertia.Props, error) {
		currency, err := fiscal.SettingsTable.WhereEq("id", 1).SharedLock().Value[string](ctx, "currency")
		if err != nil {
			return nil, err
		}
		form := input{Kind: "percent", Currency: currency}
		var current coupons.Coupon
		action := path + "/new"
		if id != 0 {
			current, err = coupons.List().WhereEq("id", id).First[coupons.Coupon](ctx)
			if err != nil {
				return nil, err
			}
			form = input{Code: current.Code, Kind: current.Kind, Value: fmt.Sprintf("%d,%02d", current.Value/100, current.Value%100), Currency: currency,
				ExpiresOn: current.ExpiresOn, Active: current.Active, UsageLimit: current.UsageLimit, Revision: &current.Revision}
			action = path + "/" + strconv.FormatInt(id, 10)
		}
		if draft != nil {
			form = *draft
		}
		return inertia.Props{"coupon": current, "form": form, "currency": currency,
			"action": action + filter.suffix(), "backPath": path + filter.suffix()}, nil
	})
	if err != nil {
		return web.Fail(err)
	}
	props["csrfToken"], props["canWrite"] = r.Session().Token(), adminaccess.Current(r).Has(adminaccess.PromotionsWrite)
	props["notice"] = r.Session().Get("coupon_notice")
	if len(issues) != 0 {
		props["issues"] = issues
		status := http.StatusUnprocessableEntity
		if len(issues.Messages("revision")) > 0 || len(issues.Messages("currency")) > 0 {
			status = http.StatusConflict
		}
		return inertia.Render("Admin/Coupons/Editor", props).WithStatus(status)
	}
	return inertia.Render("Admin/Coupons/Editor", props)
}

func couponID(r *web.Request) (int64, bool) {
	id, err := r.PathInt("coupon")
	return id, err == nil && id > 0
}
