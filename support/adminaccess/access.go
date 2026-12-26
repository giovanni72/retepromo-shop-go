package adminaccess

import (
	"context"
	"slices"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/models"
	"app/support/catalog"
)

type Permission string

const (
	ProductsPromotions  Permission = "products.promotions"
	VariantsCreate      Permission = "variants.create"
	VariantsDelete      Permission = "variants.delete"
	MediaPurge          Permission = "media.purge"
	CustomersActAs      Permission = "customers.impersonate"
	CustomersRecovery   Permission = "customers.recovery"
	CustomersCreate     Permission = "customers.create"
	ProductsDelete      Permission = "products.delete"
	ProductsBulk        Permission = "products.bulk"
	ProductsImport      Permission = "products.import"
	ProductsCreate      Permission = "products.create"
	GroupsRead          Permission = "groups.read"
	GroupsWrite         Permission = "groups.write"
	RegistrationRead    Permission = "registration.read"
	RegistrationWrite   Permission = "registration.write"
	StatusesRead        Permission = "statuses.read"
	StatusesWrite       Permission = "statuses.write"
	IntegrationsRead    Permission = "integrations.read"
	IntegrationsWrite   Permission = "integrations.write"
	PaymentMethodsRead  Permission = "payment_methods.read"
	PaymentMethodsWrite Permission = "payment_methods.write"
	ShippingRead        Permission = "shipping.read"
	ShippingWrite       Permission = "shipping.write"
	PromotionsRead      Permission = "promotions.read"
	PromotionsWrite     Permission = "promotions.write"
	PaymentsCollect     Permission = "payments.collect"
	PaymentsRefund      Permission = "payments.refund"
	PaymentsManage      Permission = "payments.manage"
	PaymentsRead        Permission = "payments.read"
	MockupsManage       Permission = "mockups.manage"
	MockupsApprove      Permission = "mockups.approve"
	OrdersStatus        Permission = "orders.status"
	OverviewRead        Permission = "overview.read"
	OperationsRead      Permission = "operations.read"
	SettingsRead        Permission = "settings.read"
	SettingsWrite       Permission = "settings.write"
	UsersRead           Permission = "users.read"
	UsersWrite          Permission = "users.write"
	RolesRead           Permission = "roles.read"
	RolesWrite          Permission = "roles.write"
	CategoriesRead      Permission = "categories.read"
	CategoriesWrite     Permission = "categories.write"
	BrandsRead          Permission = "brands.read"
	BrandsWrite         Permission = "brands.write"
	TaxesRead           Permission = "taxes.read"
	TaxesWrite          Permission = "taxes.write"
	ProductsRead        Permission = "products.read"
	ProductsWrite       Permission = "products.write"
	MediaRead           Permission = "media.read"
	MediaWrite          Permission = "media.write"
	PagesRead           Permission = "pages.read"
	PagesWrite          Permission = "pages.write"
	CustomersRead       Permission = "customers.read"
	CustomersWrite      Permission = "customers.write"
	ReturnsRead         Permission = "returns.read"
	ReturnsWrite        Permission = "returns.write"
	ReturnsApprove      Permission = "returns.approve"
	ReturnsReceive      Permission = "returns.receive"
	ReturnsSettings     Permission = "returns.settings"
	OrdersRead          Permission = "orders.read"
	OrdersWrite         Permission = "orders.write"
	EmailRead           Permission = "email.read"
	EmailWrite          Permission = "email.write"
)

const SessionVersionKey = "admin.access_version"

type Area struct {
	Label string     `json:"label"`
	Read  Permission `json:"read"`
	Write Permission `json:"write,omitempty"`
}

var Areas = []Area{
	{"Customer groups and markups", GroupsRead, GroupsWrite},
	{"Customer registration and fields", RegistrationRead, RegistrationWrite},
	{"Order status setup", StatusesRead, StatusesWrite},
	{"Koala integrations", IntegrationsRead, IntegrationsWrite},
	{"Payment method settings", PaymentMethodsRead, PaymentMethodsWrite},
	{"Shipping method settings", ShippingRead, ShippingWrite},
	{"Coupon codes", PromotionsRead, PromotionsWrite},
	{"Dashboard overview", OverviewRead, ""},
	{"Administration tools", OperationsRead, ""},
	{"General store settings", SettingsRead, SettingsWrite},
	{"Administrator accounts", UsersRead, UsersWrite},
	{"Administrator roles", RolesRead, RolesWrite},
	{"Product category list", CategoriesRead, CategoriesWrite},
	{"Product brand list", BrandsRead, BrandsWrite},
	{"Tax configuration", TaxesRead, TaxesWrite},
	{"Products and attributes", ProductsRead, ProductsWrite},
	{"Media library access", MediaRead, MediaWrite},
	{"Pages and banners", PagesRead, PagesWrite},
	{"Customer records", CustomersRead, CustomersWrite},
	{"Order records", OrdersRead, OrdersWrite},
	{"Returns and support", ReturnsRead, ReturnsWrite},
	{"Emails and sending log", EmailRead, EmailWrite},
}

type Action struct {
	Label    string     `json:"label"`
	Key      Permission `json:"key"`
	Requires Permission `json:"requires"`
}

var Actions = []Action{
	{"Promotions and special prices for products and variants", ProductsPromotions, ProductsRead},
	{"Create variants", VariantsCreate, ProductsRead},
	{"Delete variants", VariantsDelete, ProductsWrite},
	{"Media maintenance and permanent deletion", MediaPurge, MediaWrite},
	{"Act on behalf of the customer", CustomersActAs, CustomersRead},
	{"Recover and revoke customer access", CustomersRecovery, CustomersRead},
	{"Create customers", CustomersCreate, CustomersRead},
	{"Delete products", ProductsDelete, ProductsWrite},
	{"Bulk product changes", ProductsBulk, ProductsRead},
	{"Import catalogue products", ProductsImport, ProductsRead},
	{"Create products", ProductsCreate, ProductsRead},
	{"Record payments received", PaymentsCollect, PaymentsRead},
	{"Issue refunds", PaymentsRefund, PaymentsRead},
	{"Approve returns", ReturnsApprove, ReturnsRead},
	{"Record receipts and restocking", ReturnsReceive, ReturnsRead},
	{"Configure after-sales support", ReturnsSettings, SettingsWrite},
	{"Manage online payments", PaymentsManage, PaymentsRead},
	{"View payment details", PaymentsRead, OrdersRead},
	{"Order status and shipping", OrdersStatus, OrdersRead},
	{"Manage mockups", MockupsManage, OrdersRead},
	{"Approve mockups manually", MockupsApprove, OrdersRead},
}

// Labels returns the areas and actions in the reader's language.
func Labels(ctx context.Context) ([]Area, []Action) {
	areas, actions := slices.Clone(Areas), slices.Clone(Actions)
	for i := range areas {
		areas[i].Label = lang.Get(ctx, areas[i].Label)
	}
	for i := range actions {
		actions[i].Label = lang.Get(ctx, actions[i].Label)
	}
	return areas, actions
}

var Roles = db.Table("admin_roles")
var Users = db.Table("users")

type Role struct {
	ID          int64                 `json:"id"`
	Name        string                `json:"name"`
	Permissions db.JSON[[]Permission] `json:"permissions"`
	Revision    int64                 `json:"revision"`
}

func (role Role) Owner() bool { return role.ID == models.OwnerRoleID }

func (role Role) Has(permission Permission) bool {
	return role.Owner() || slices.Contains(role.Permissions.V, permission)
}

func (role Role) MayGrant(target Role) bool {
	if role.Owner() {
		return true
	}
	if target.Owner() {
		return false
	}
	for _, permission := range target.Permissions.V {
		if !role.Has(permission) {
			return false
		}
	}
	return true
}

func (role Role) Keys() []Permission {
	if !role.Owner() {
		return slices.Clone(role.Permissions.V)
	}
	keys := make([]Permission, 0, len(Areas)*2)
	for _, area := range Areas {
		keys = append(keys, area.Read)
		if area.Write != "" {
			keys = append(keys, area.Write)
		}
	}
	for _, action := range Actions {
		keys = append(keys, action.Key)
	}
	return keys
}

func NormalizePermissions(ctx context.Context, input []Permission) ([]Permission, error) {
	selected := make(map[Permission]bool, len(Areas)*2)
	for _, permission := range input {
		for {
			i := slices.IndexFunc(Actions, func(a Action) bool { return a.Key == permission })
			if i < 0 {
				break
			}
			selected[permission] = true
			permission = Actions[i].Requires
		}
		if !slices.ContainsFunc(Areas, func(area Area) bool {
			return area.Read == permission || (area.Write != "" && area.Write == permission)
		}) {
			return nil, catalog.Invalid("permissions", lang.Get(ctx, "Select available permissions."))
		}
		selected[permission] = true
		if strings.HasSuffix(string(permission), ".write") {
			selected[Permission(strings.TrimSuffix(string(permission), ".write")+".read")] = true
		}
	}
	result := make([]Permission, 0, len(selected))
	for key := range selected {
		result = append(result, key)
	}
	slices.Sort(result)
	return result, nil
}

type contextKey struct{}

func WithRole(ctx context.Context, role Role) context.Context {
	return context.WithValue(ctx, contextKey{}, role)
}

func Current(ctx context.Context) Role {
	role, _ := ctx.Value(contextKey{}).(Role)
	return role
}

func Load(ctx context.Context, user *models.User) (Role, error) {
	if !user.CanAccessAdmin() {
		return Role{}, auth.Allow(false)
	}
	return Roles.Find[Role](ctx, *user.AdminRoleID)
}

func Require(ctx context.Context, permissions ...Permission) error {
	role := Current(ctx)
	return auth.Allow(slices.ContainsFunc(permissions, role.Has))
}

func RequireAny(permissions ...Permission) web.Middleware {
	return web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
		if err := Require(r, permissions...); err != nil {
			return web.Fail(err)
		}
		return next(r)
	})
}

func RequireOwner(r *web.Request, next web.Next) *web.Response {
	if err := auth.Allow(Current(r).Owner()); err != nil {
		return web.Fail(err)
	}
	return next(r)
}

func CurrentSession(r *web.Request, user *models.User) bool {
	version, _ := r.Session().Value[int64](SessionVersionKey)
	return version == user.AdminAccessVersion
}

func LockActor(ctx context.Context, user *models.User, required Permission) (Role, error) {
	return authorizeActor(ctx, user, required, true)
}

// CheckActor must run inside the write transaction so role and session changes wait for it to finish.
func CheckActor(ctx context.Context, required Permission) (Role, error) {
	return authorizeActor(ctx, models.CurrentUser(ctx), required, false)
}

func authorizeActor(ctx context.Context, user *models.User, required Permission, exclusive bool) (Role, error) {
	fresh, err := lockedAccount(ctx, user, exclusive)
	if err != nil {
		return Role{}, err
	}
	role, err := Load(ctx, &fresh)
	if err != nil {
		return Role{}, err
	}
	return role, auth.Allow(role.Has(required))
}

func lockAccount(ctx context.Context, user *models.User) (models.User, error) {
	return lockedAccount(ctx, user, true)
}

func lockedAccount(ctx context.Context, user *models.User, exclusive bool) (models.User, error) {
	if user == nil {
		return models.User{}, auth.Allow(false)
	}
	roles, users := Roles.SharedLock(), Users.SharedLock()
	if exclusive {
		roles, users = Roles.LockForUpdate(), Users.LockForUpdate()
	}
	if _, err := roles.Find[Role](ctx, models.OwnerRoleID); err != nil {
		return models.User{}, err
	}
	fresh, err := users.Find[models.User](ctx, user.ID)
	if err != nil {
		return models.User{}, err
	}
	if !fresh.CanAccessAdmin() || fresh.AdminAccessVersion != user.AdminAccessVersion {
		return models.User{}, auth.Allow(false)
	}
	return fresh, nil
}
