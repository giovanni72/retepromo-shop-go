package orderdrafts

import (
	"errors"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/support/catalog"
	"app/support/checkout"
	"app/support/customerfields"
	"app/support/operationlog"
	"app/support/shoplocale"
)

func Index(r *web.Request) *web.Response {
	page, err := checkout.AdminDrafts.WhereNull("published_order_id").Select("id", "order_id", "revision", "updated_at").
		SelectRaw("coalesce(details->'customer'->'contact'->>'email', '') AS email").
		OrderByDesc("updated_at").OrderByDesc("id").Paginate[struct {
		checkout.AdminDraft
		Email string `json:"email"`
	}](r, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Orders/Drafts", inertia.Props{"drafts": page.WithQueryString(), "csrfToken": r.Session().Token()})
}

func Store(r *web.Request) *web.Response {
	var input struct {
		OrderID int64 `json:"order_id"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	id, err := checkout.OpenAdminDraft(r, models.CurrentUser(r).ID, input.OrderID)
	if err != nil {
		return web.Fail(err)
	}
	return web.RedirectRoute("orders.drafts.edit", "draft", id)
}

func Edit(r *web.Request) *web.Response {
	id, err := r.PathInt("draft")
	if err != nil {
		return web.Fail(err)
	}
	draft, err := checkout.AdminDrafts.Find[checkout.AdminDraft](r, id)
	if err != nil {
		return web.Fail(err)
	}
	if draft.PublishedOrderID != nil {
		return web.RedirectRoute("orders.show", "order", *draft.PublishedOrderID)
	}
	return renderEditor(r, draft, inertia.Props{"section": editorSection(r.URL.Query().Get("section"))}, r.URL.Query().Get("review") == "1")
}

func renderEditor(r *web.Request, draft checkout.AdminDraft, props inertia.Props, review bool) *web.Response {
	policy, err := customerfields.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	page, err := editorProps(r, policy)
	if err != nil {
		return web.Fail(err)
	}
	for key, value := range page {
		props[key] = value
	}
	languages, err := shoplocale.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	props["storeCodes"] = languages.Ordered()
	props["csrfToken"] = r.Session().Token()
	if _, ok := props["previewIssues"]; !ok {
		props["previewIssues"] = map[string][]string{}
	}
	if review {
		reason, _ := r.Session().OldInput("reason")
		props["reviewReason"], _ = reason.(string)
		snapshot, err := checkout.PreviewAdminDraft(r, draft)
		var invalid *web.InputError
		switch {
		case errors.As(err, &invalid):
			props["previewIssues"] = invalid.Fields
			draft.Details.V.Customer = draft.Details.V.Customer.SeparateBillingForEdit(policy, invalid.Fields)
		case err != nil:
			return web.Fail(err)
		default:
			digest, err := snapshot.Digest()
			if err != nil {
				return web.Fail(err)
			}
			token, err := crypt.Encrypt(r, checkout.AdminReview{DraftID: draft.ID, Revision: draft.Revision, AdminID: models.CurrentUser(r).ID,
				Digest: digest, ExpiresAt: date.Now(r).Add(20 * time.Minute)})
			if err != nil {
				return web.Fail(err)
			}
			benchmarks := map[int64]int64{}
			for _, line := range snapshot.Lines {
				if line.CatalogueUnitCents != line.UnitCents {
					benchmarks[line.ID] = line.CatalogueUnitCents
				}
			}
			props["review"] = map[string]any{"snapshot": snapshot, "token": token, "cataloguePrices": benchmarks}
		}
	}
	props["lineLooks"], err = lineLooks(r, draft.Details.V.Lines)
	if err != nil {
		return web.Fail(err)
	}
	props["draft"] = draft
	return inertia.Render("Admin/Orders/Editor", props)
}

func Update(r *web.Request) *web.Response {
	id, err := r.PathInt("draft")
	if err != nil {
		return web.Fail(err)
	}
	var input draftUpdate
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if input.Revision == nil {
		return web.Invalid("review", lang.Get(r, "Reopen the draft before you save it."))
	}
	details := input.Details.DraftDetails
	details.Customer = input.Details.Customer.Value()
	if input.Native && input.Action != "" {
		return editUnsaved(r, id, input, details, nil)
	}
	if err := checkout.SaveAdminDraft(r, id, *input.Revision, models.CurrentUser(r).ID, details); err != nil {
		var invalid *web.InputError
		if input.Native && errors.As(err, &invalid) {
			return editUnsaved(r, id, input, details, invalid.Fields)
		}
		return web.Fail(err)
	}
	args := []any{"draft", id}
	if input.Review {
		args = append(args, "review", "1")
	}
	if section := editorSection(input.Section); section != "" {
		args = append(args, "section", section)
	}
	if !input.Review {
		inertia.Flash(r, "toast", lang.Get(r, "Draft saved."))
	}
	return web.RedirectRoute("orders.drafts.edit", args...)
}

type draftUpdate struct {
	Revision *int64 `json:"revision"`
	Details  struct {
		checkout.DraftDetails
		Customer checkout.DetailsInput `json:"customer"`
	} `json:"details"`
	Review         bool   `json:"review"`
	Native         bool   `json:"native"`
	Section        string `json:"section"`
	Action         string `json:"action"`
	ItemSearch     string `json:"item_search"`
	CustomerSearch string `json:"customer_search"`
}

func Destroy(r *web.Request) *web.Response {
	id, err := r.PathInt("draft")
	if err != nil {
		return web.Fail(err)
	}
	var input struct {
		Revision *int64 `json:"revision"`
		Confirm  bool   `json:"confirm"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if !input.Confirm || input.Revision == nil {
		return web.Invalid("review", lang.Get(r, "Confirm deletion of the draft."))
	}
	deleted, err := operationlog.DeleteOne(r, checkout.AdminDrafts.WhereEq("id", id).WhereEq("revision", *input.Revision).WhereNull("published_order_id"))
	if err != nil {
		return web.Fail(err)
	}
	if deleted != 1 {
		return web.Invalid("review", lang.Get(r, "The draft has changed. Reopen it to continue."))
	}
	return web.RedirectRoute("orders.drafts")
}

func editorProps(r *web.Request, policy customerfields.Policy) (inertia.Props, error) {
	countries, err := checkout.Countries(r)
	if err != nil {
		return nil, err
	}
	methods, err := checkout.All(r)
	if err != nil {
		return nil, err
	}
	settings, err := checkout.LoadSettings(r)
	if err != nil {
		return nil, err
	}
	fields := map[models.CustomerType]map[string]any{}
	for _, kind := range []models.CustomerType{models.PrivateCustomer, models.BusinessCustomer} {
		shipping := customerfields.FormProps(policy, customerfields.Shipping, kind)
		shipping["countries"] = countries
		fields[kind] = map[string]any{
			"contact":  customerfields.FormProps(policy, customerfields.Account, kind),
			"shipping": shipping,
			"billing":  customerfields.FormProps(policy, customerfields.Billing, kind),
		}
	}
	return inertia.Props{"fields": fields, "methods": methods, "receiptEnabled": settings.OrderReceiptEnabled}, nil
}

func Publish(r *web.Request) *web.Response {
	id, err := r.PathInt("draft")
	if err != nil {
		return web.Fail(err)
	}
	var input struct {
		Token   string `json:"token"`
		Reason  string `json:"reason"`
		Confirm bool   `json:"confirm"`
		Email   bool   `json:"email"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	var invalid validation.Errors
	catalog.CheckText(r, &invalid, "reason", input.Reason, 1000, true, true)
	if !input.Confirm {
		invalid.Add("confirm", lang.Get(r, "Confirm the quote and stock update."))
	}
	if len(invalid) > 0 {
		return web.InvalidErrors(invalid)
	}
	review, err := crypt.Decrypt[checkout.AdminReview](r, input.Token)
	if err != nil || review.DraftID != id || review.AdminID != models.CurrentUser(r).ID {
		return web.Invalid("review", lang.Get(r, "Reopen the quote before confirming."))
	}
	orderID, err := checkout.PublishAdminDraft(r, review, input.Reason, input.Email)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Order confirmed."))
	return web.RedirectRoute("orders.show", "order", orderID)
}
