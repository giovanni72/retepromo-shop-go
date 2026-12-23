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
	{"Gruppi clienti e ricarichi", GroupsRead, GroupsWrite},
	{"Registrazione e campi clienti", RegistrationRead, RegistrationWrite},
	{"Configurazione stati ordine", StatusesRead, StatusesWrite},
	{"Integrazioni Koala", IntegrationsRead, IntegrationsWrite},
	{"Metodi di pagamento", PaymentMethodsRead, PaymentMethodsWrite},
	{"Metodi di spedizione", ShippingRead, ShippingWrite},
	{"Coupon", PromotionsRead, PromotionsWrite},
	{"Dashboard", OverviewRead, ""},
	{"Strumenti amministrativi", OperationsRead, ""},
	{"Impostazioni generali", SettingsRead, SettingsWrite},
	{"Amministratori", UsersRead, UsersWrite},
	{"Ruoli", RolesRead, RolesWrite},
	{"Categorie", CategoriesRead, CategoriesWrite},
	{"Marchi", BrandsRead, BrandsWrite},
	{"Fiscalità", TaxesRead, TaxesWrite},
	{"Prodotti e attributi", ProductsRead, ProductsWrite},
	{"Libreria media", MediaRead, MediaWrite},
	{"Pagine e banner", PagesRead, PagesWrite},
	{"Clienti", CustomersRead, CustomersWrite},
	{"Ordini", OrdersRead, OrdersWrite},
	{"Email e registro invii", EmailRead, EmailWrite},
}

type Action struct {
	Label    string     `json:"label"`
	Key      Permission `json:"key"`
	Requires Permission `json:"requires"`
}

var Actions = []Action{
	{"Promozioni e prezzi speciali di prodotti e varianti", ProductsPromotions, ProductsRead},
	{"Creazione varianti", VariantsCreate, ProductsRead},
	{"Eliminazione varianti", VariantsDelete, ProductsWrite},
	{"Manutenzione e cancellazione definitiva media", MediaPurge, MediaWrite},
	{"Opera per conto del cliente", CustomersActAs, CustomersRead},
	{"Recupero e revoca accesso clienti", CustomersRecovery, CustomersRead},
	{"Creazione clienti", CustomersCreate, CustomersRead},
	{"Eliminazione prodotti", ProductsDelete, ProductsWrite},
	{"Modifiche massive prodotti", ProductsBulk, ProductsRead},
	{"Importazione prodotti", ProductsImport, ProductsRead},
	{"Creazione prodotti", ProductsCreate, ProductsRead},
	{"Registrazione incassi", PaymentsCollect, PaymentsRead},
	{"Rimborsi", PaymentsRefund, PaymentsRead},
	{"Gestione pagamenti online", PaymentsManage, PaymentsRead},
	{"Dettagli dei pagamenti", PaymentsRead, OrdersRead},
	{"Stato e spedizione ordini", OrdersStatus, OrdersRead},
	{"Gestione mockup", MockupsManage, OrdersRead},
	{"Approvazione manuale mockup", MockupsApprove, OrdersRead},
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
