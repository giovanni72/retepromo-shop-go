package coupons

import (
	"context"
	"database/sql"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/handlers/admin/livevalidation"
	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/coupons"
	"app/support/fiscal"
	"app/support/operationlog"
)

const path = "/admin/settings/coupons"
const maxUsageLimit = 1_000_000_000

type input struct {
	Code       string `json:"code"`
	Kind       string `json:"kind"`
	Value      string `json:"value"`
	Currency   string `json:"currency"`
	ExpiresOn  string `json:"expires_on"`
	UsageLimit *int64 `json:"usage_limit"`
	Active     bool   `json:"active"`
	Revision   *int64 `json:"revision"`
}

type filters struct {
	Search string `json:"q"`
	Status string `json:"status"`
}

const invalidCodeMessage = "Use up to 40 letters, numbers, hyphens or underscores, starting with a letter or number."
const invalidValueMessage = "Enter a positive amount or a percentage up to 100%."

func readFilters(r *web.Request) (filters, error) {
	var filter filters
	if err := r.QueryInto(&filter); err != nil {
		return filter, err
	}
	filter.Search = strings.TrimSpace(filter.Search)
	var invalid validation.Errors
	catalog.CheckText(r, &invalid, "q", filter.Search, 40, false, false)
	if filter.Status != "" && filter.Status != "active" && filter.Status != "inactive" {
		filter.Status = ""
	}
	if len(invalid) != 0 {
		return filter, &web.InputError{Fields: invalid}
	}
	return filter, nil
}

func (filter filters) suffix() string {
	query := url.Values{}
	if filter.Search != "" {
		query.Set("q", filter.Search)
	}
	if filter.Status != "" {
		query.Set("status", filter.Status)
	}
	if len(query) == 0 {
		return ""
	}
	return "?" + query.Encode()
}

func Index(r *web.Request) *web.Response {
	filter, err := readFilters(r)
	if err != nil {
		return web.Fail(err)
	}
	query := coupons.List().OrderBy("code").OrderBy("id")
	if filter.Search != "" {
		query = query.WhereRaw("strpos(code, upper(?)) > 0", filter.Search)
	}
	if filter.Status != "" {
		query = query.WhereEq("active", filter.Status == "active")
	}
	currency, err := fiscal.SettingsTable.WhereEq("id", 1).Value[string](r, "currency")
	if err != nil {
		return web.Fail(err)
	}
	page, err := query.Paginate[coupons.Coupon](r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Coupons/Index", inertia.Props{"coupons": page.WithQueryString(),
		"currency": currency, "filters": filter, "suffix": filter.suffix(), "canWrite": adminaccess.Current(r).Has(adminaccess.PromotionsWrite)})
}

func Store(r *web.Request) *web.Response { return saveLegacy(r, 0) }

func Update(r *web.Request) *web.Response {
	id, ok := couponID(r)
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
	inertia.Flash(r, "toast", lang.Get(r, "Coupon saved."))
	return web.RedirectRoute("catalog.coupons")
}

func save(r *web.Request, id int64, form input, native bool) (int64, error) {
	code, value, expires, err := form.validated(r)
	if err != nil {
		return 0, err
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.PromotionsWrite); err != nil {
			return err
		}
		settings, err := fiscal.Lock(ctx)
		if err != nil {
			return err
		}
		if native && form.Currency == "" {
			return catalog.Invalid("currency", lang.Get(r, "Reload the card to check the store currency."))
		}
		if native || form.Kind == "fixed" {
			if err := settings.CheckCurrency(r, form.Currency); err != nil {
				return err
			}
		}
		values := db.Values{"code": code, "kind": form.Kind, "value": value, "expires_on": expires, "usage_limit": form.UsageLimit, "active": form.Active}
		if id == 0 {
			id, err = coupons.Coupons.InsertGetID(ctx, values)
			return err
		}
		entry := coupons.Coupons.WhereEq("id", id)
		current, err := entry.Value[int64](ctx, "revision")
		if err != nil {
			return err
		}
		if form.Revision == nil || *form.Revision != current {
			return catalog.Invalid("revision", lang.Get(r, "The coupon has changed. Charge and try again."))
		}
		values["revision"] = current + 1
		count, err := entry.WhereEq("revision", current).Update(ctx, values)
		if err == nil && count != 1 {
			return sql.ErrNoRows
		}
		return err
	})
	if db.IsUniqueViolation(err) {
		return 0, catalog.Invalid("code", lang.Get(r, "There is already a coupon with this code."))
	}
	return id, err
}

func discountValue(kind, raw string) (int64, bool) {
	value, valid := catalog.PriceCents(raw)
	return value, valid && value > 0 && (kind != "percent" || value <= 10000)
}

func checkDiscount(r *web.Request) *web.Response {
	var form input
	return web.Fail(r.ValidateInto(&form,
		livevalidation.Text(&form.Code, invalidCodeMessage, func(code string) bool { _, ok := coupons.Normalize(code); return ok }),
		livevalidation.Text(&form.Value, invalidValueMessage, func(value string) bool { _, ok := discountValue(form.Kind, value); return ok })))
}

func (form input) validated(ctx context.Context) (string, int64, *string, error) {
	var invalid validation.Errors
	code, validCode := coupons.Normalize(form.Code)
	if !validCode {
		invalid.Add("code", lang.Get(ctx, invalidCodeMessage))
	}
	if form.Kind != "fixed" && form.Kind != "percent" {
		invalid.Add("kind", lang.Get(ctx, "Choose a discount type."))
	}
	value, valid := discountValue(form.Kind, form.Value)
	if !valid {
		invalid.Add("value", lang.Get(ctx, invalidValueMessage))
	}
	var expires *string
	if form.ExpiresOn != "" {
		if expiration, err := time.Parse(time.DateOnly, form.ExpiresOn); err != nil || expiration.Year() == 0 {
			invalid.Add("expires_on", lang.Get(ctx, "Enter a valid date."))
		}
		expires = &form.ExpiresOn
	}
	if form.UsageLimit != nil && (*form.UsageLimit <= 0 || *form.UsageLimit > maxUsageLimit) {
		invalid.Add("usage_limit", lang.Get(ctx, "Enter a limit from 1 to 1,000,000,000."))
	}
	if len(invalid) != 0 {
		return "", 0, nil, &web.InputError{Fields: invalid}
	}
	return code, value, expires, nil
}
