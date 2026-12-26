package customerdirectory

import (
	"context"
	"net/url"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/pagination"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/checkout"
	"app/support/customerfields"
	"app/support/customergroups"
	"app/support/customerrecords"
	"app/support/customerregistration"
	"app/support/fiscal"
)

var customers = db.Table("customers")

func Create(r *web.Request) *web.Response {
	groupID, err := customergroups.Configuration.Value[int64](r, "default_customer_group_id")
	if err != nil {
		return web.Fail(err)
	}
	return renderEditor(r, models.Customer{Active: true, CustomerType: models.PrivateCustomer, GroupID: groupID})
}

func Edit(r *web.Request) *web.Response {
	customer, err := findCustomer(r)
	if err != nil {
		return web.Fail(err)
	}
	return renderEditor(r, customer)
}

type createInput struct {
	Kind     models.CustomerType            `json:"customer_type"`
	GroupID  int64                          `json:"group_id"`
	Active   bool                           `json:"active"`
	Password string                         `json:"password"`
	Values   customerfields.SubmittedValues `json:"values"`
}

func (input *createInput) Rules() validation.Rules {
	return validation.For(input, rule.Field(&input.Password,
		rule.Required.Message("Enter the initial password."),
		rule.Min(12).Message("Use at least 12 characters."),
		rule.Message(hash.Password, "The password cannot exceed :max bytes."),
		rule.Confirmed.Message("The passwords do not match."),
	))
}

func Store(r *web.Request) *web.Response {
	if r.IsPrecognitive() {
		return checkEmail(r)
	}
	input, err := r.Validate[createInput]()
	if err != nil {
		return web.Fail(err)
	}
	hashed, err := hash.Make(r, input.Password)
	if err != nil {
		return web.Fail(err)
	}
	id, err := db.TransactionValue(r, func(ctx context.Context) (int64, error) {
		if _, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.CustomersCreate); err != nil {
			return 0, err
		}
		if _, err := fiscal.Lock(ctx); err != nil {
			return 0, err
		}
		if err := requireGroup(ctx, input.GroupID); err != nil {
			return 0, err
		}
		values, err := validateProfile(ctx, input.Kind, input.Values.Strings())
		if err != nil {
			return 0, err
		}
		values["active"], values["group_id"], values["password"] = input.Active, input.GroupID, hashed
		now := date.Now(ctx)
		values["created_at"], values["updated_at"] = now, now
		return customers.InsertGetID(ctx, values)
	})
	if db.IsUniqueViolation(err) {
		return web.Invalid("email", lang.Get(r, "An account with this email address already exists."))
	}
	return saved(r, id, "", lang.Get(r, "Customer created."), err)
}

func renderEditor(r *web.Request, customer models.Customer) *web.Response {
	editor := customerrecords.Editor{CustomerID: customer.ID, Administrative: true}
	policy, err := editor.Policy(r)
	if err != nil {
		return web.Fail(err)
	}
	groups, err := customergroups.Groups.Select("id", "name_it").OrderBy("name_it").Get[customergroups.Group](r)
	if err != nil {
		return web.Fail(err)
	}
	props := inertia.Props{
		"customer": customer, "values": profile(&customer), "active": customer.Active, "revision": customer.Revision,
		"groupID": customer.GroupID, "groups": groups, "accountFields": customerfields.Fields(customerfields.Account),
		"accountModes":            policy.Choices(customerfields.Account),
		"emailVerificationExempt": customer.EmailVerificationExempt,
	}
	query := r.URL.Query()
	switch tab := query.Get("tab"); tab {
	case "addresses", "billing", "access":
		props["initialTab"] = tab
	}
	if customer.ID > 0 {
		if !customer.Active {
			pending, err := customerregistration.Pending(r, customer.ID)
			if err != nil {
				return web.Fail(err)
			}
			props["pendingConfirmation"] = pending
		}
		addresses, err := editor.Addresses(r)
		if err != nil {
			return web.Fail(err)
		}
		billing, err := editor.Billing(r)
		if err != nil {
			return web.Fail(err)
		}
		values := policy.Visible(customerfields.Billing, customer.CustomerType, billing.Data.V)
		if billing.Revision == nil {
			settings, err := fiscal.Load(r)
			if err != nil {
				return web.Fail(err)
			}
			values["billing_country"] = settings.Country
		}
		props["addresses"], props["addressLimit"] = addresses, customerrecords.AddressLimit
		props["billing"], props["billingValues"] = billing, values
		props["billingFields"] = customerfields.FormProps(policy, customerfields.Billing, customer.CustomerType)
		if adminaccess.Current(r).Has(adminaccess.ReturnsRead) {
			cases, err := checkout.Returns.WhereIn("order_id", checkout.Orders.WhereEq("customer_id", customer.ID).Select("id")).OrderByDesc("id").Get[checkout.ReturnCase](r)
			if err != nil {
				return web.Fail(err)
			}
			props["returnCases"] = cases
		}
		if adminaccess.Current(r).Has(adminaccess.OrdersRead) {
			if tab := query.Get("tab"); tab == "orders" || (tab == "" && query.Has("orders_page")) {
				props["initialTab"] = "orders"
			}
			page := r.PageNamed("orders_page", 20)
			props["orders"] = inertia.Lazy(func(ctx context.Context) (*pagination.Paginator[customerOrder], error) {
				return customerOrders(ctx, customer.ID, page)
			})
		}
	}
	return inertia.Render("Admin/Customers/Editor", props)
}

func customerOrders(ctx context.Context, customerID int64, page pagination.Page) (*pagination.Paginator[customerOrder], error) {
	query := checkout.WithStatus(checkout.Orders.WhereEq("customer_id", customerID).
		Select("id", "reference", "status", "gross_cents", "created_at")).OrderByDesc("id")
	orders, err := query.Paginate[customerOrder](ctx, page)
	if err != nil {
		return nil, err
	}
	if orders.CurrentPage() > orders.LastPage() {
		page.Number = orders.LastPage()
		orders, err = query.Paginate[customerOrder](ctx, page)
		if err != nil {
			return nil, err
		}
	}
	return orders.Appends(url.Values{"tab": {"orders"}}), nil
}

type customerOrder struct {
	ID            int64                         `json:"id"`
	Reference     string                        `json:"reference"`
	Status        string                        `json:"status"`
	GrossCents    int64                         `json:"gross_cents,string"`
	Currency      string                        `json:"currency"`
	DisplayStatus db.JSON[checkout.OrderStatus] `json:"display_status"`
	PickupOrder   bool                          `json:"pickup_order"`
	CreatedAt     time.Time                     `json:"created_at"`
}

func findCustomer(r *web.Request) (models.Customer, error) {
	id, err := r.PathInt("customer")
	if err != nil || id < 1 {
		return models.Customer{}, web.Errorf(404, "Cliente inesistente.")
	}
	return customers.Find[models.Customer](r, id)
}

func saved(r *web.Request, id int64, tab, message string, err error) *web.Response {
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", message)
	if tab != "" {
		return web.RedirectRoute("catalog.customers.edit", "customer", id, "tab", tab)
	}
	return web.RedirectRoute("catalog.customers.edit", "customer", id)
}
