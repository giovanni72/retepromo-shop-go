package orderdrafts

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/cart"
	"app/support/catalog"
	"app/support/checkout"
)

func editUnsaved(r *web.Request, id int64, input draftUpdate, details checkout.DraftDetails, issues validation.Errors) *web.Response {
	draft, err := checkout.AdminDrafts.Find[checkout.AdminDraft](r, id)
	if err != nil {
		return web.Fail(err)
	}
	if draft.PublishedOrderID != nil {
		return web.RedirectRoute("orders.show", "order", *draft.PublishedOrderID)
	}
	if len(details.Lines) > cart.ItemLimit {
		return web.Invalid("details.lines", lang.Get(r, "The order contains too many articles."))
	}
	if details.Customer.Kind != models.BusinessCustomer {
		details.Customer.Kind = models.PrivateCustomer
	}
	details.PriceMode = draft.Details.V.PriceMode
	if details.Locale == "" {
		details.Locale = draft.Details.V.Locale
	}
	if draft.OrderID != nil {
		details.CustomerID = draft.Details.V.CustomerID
		details.CouponCode = draft.Details.V.CouponCode
	}
	section := editorSection(input.Section)
	props := inertia.Props{"section": section}
	if issues != nil {
		props["previewIssues"] = issues
	}
	if *input.Revision != draft.Revision {
		props["previewIssues"] = map[string][]string{"review": {lang.Get(r, "The draft has changed. Reopen it to continue.")}}
		props["stale"] = true
		input.Action = ""
	}
	draft.Revision = *input.Revision
	draft.Details.V = details

	if err := applyEditorAction(r, &draft, input, props); err != nil {
		return web.Fail(err)
	}
	response := renderEditor(r, draft, props, false)
	if issues != nil || props["stale"] == true {
		return response.WithStatus(http.StatusUnprocessableEntity)
	}
	return response
}

func applyEditorAction(r *web.Request, draft *checkout.AdminDraft, input draftUpdate, props inertia.Props) error {
	action, value, _ := strings.Cut(input.Action, ":")
	details := &draft.Details.V
	switch action {
	case "":
	case "refresh":
		props["section"] = "customer"
	case "items", "add":
		items, err := searchItems(r, input.ItemSearch)
		if err != nil {
			return err
		}
		props["section"], props["itemSearch"], props["itemsFound"] = "items", input.ItemSearch, items
		if action == "items" {
			return nil
		}
		for _, item := range items {
			if value != fmt.Sprintf("%d:%d", item.ProductID, item.VariantID) {
				continue
			}
			key := cart.ItemKey{ProductID: item.ProductID, VariantID: item.VariantID}
			if len(details.Lines) < cart.ItemLimit && !slices.ContainsFunc(details.Lines, func(line checkout.DraftLine) bool { return line.ConfigurationID == "" && line.ItemKey == key }) {
				quantity := catalog.FirstQuantity(item.MinimumQuantity, item.Packs)
				details.Lines = append(details.Lines, checkout.DraftLine{ItemKey: key, Quantity: quantity, Name: item.Name, Code: item.Code})
			}
			return nil
		}
		props["previewIssues"] = map[string][]string{"details.lines": {lang.Get(r, "Search for the item again to add it.")}}
	case "remove":
		index, err := strconv.Atoi(value)
		if err == nil && index >= 0 && index < len(details.Lines) {
			details.Lines = slices.Delete(details.Lines, index, index+1)
		}
		props["section"] = "items"
	case "customers", "customer":
		if draft.OrderID != nil {
			return nil
		}
		if err := adminaccess.Require(r, adminaccess.CustomersRead); err != nil {
			return err
		}
		props["section"] = "customer"
		if action == "customers" {
			customers, err := searchCustomers(r, input.CustomerSearch)
			if err != nil {
				return err
			}
			props["customerSearch"], props["customersFound"] = input.CustomerSearch, customers
		} else if customerID, err := strconv.ParseInt(value, 10, 64); err == nil && customerID > 0 {
			customer, err := checkout.LoadCustomerDetails(r, customerID)
			if err != nil {
				return err
			}
			details.CustomerID, details.Customer = &customerID, customer
		}
	case "detach":
		if draft.OrderID == nil {
			details.CustomerID = nil
		}
		props["section"] = "customer"
	default:
		return catalog.Invalid("review", lang.Get(r, "Choose an action available for the draft."))
	}
	return nil
}

func editorSection(section string) string {
	switch section {
	case "items", "customer", "addresses", "methods":
		return section
	default:
		return ""
	}
}
