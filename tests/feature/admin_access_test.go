package feature_test

import (
	"fmt"
	"net/url"
	"slices"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/database/factories"
	"app/models"
	"app/support/adminaccess"
	"app/tests"
)

func TestAdministratorRolesProtectRoutesAndRevokeSessions(t *testing.T) {
	admin := tests.NewAdmin(t)
	const roles = "/admin/settings/roles"
	const staff = "/admin/settings/administrators"
	const password = "Una-password-di-prova-2026"
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	admin.AssertDatabaseHas("users", db.Values{"id": owner.ID, "admin_role_id": models.OwnerRoleID, "admin_active": true})
	admin.Get(roles).AssertInertia("Admin/Access/Roles").AssertProp("roles.0.protected", true)
	admin.Get(staff).AssertInertia("Admin/Access/Administrators").AssertProp("administrators.total", 1)

	ordersRole := map[string]any{"name": "Lettura ordini", "permissions": []string{"overview.read", "orders.read"}}
	admin.PostJSON(roles, ordersRole).AssertRedirect(roles)
	orderRoleID := catalogID(t, admin, "admin_roles", "name", "Lettura ordini")
	admin.PostJSON(roles, map[string]any{"name": "Sconosciuto", "permissions": []string{"unknown.write"}}).AssertUnprocessable()
	admin.PostJSON(roles, map[string]any{"name": "lettura ordini", "permissions": []string{}}).AssertUnprocessable()
	ownerRoleURL := fmt.Sprintf("%s/%d", roles, models.OwnerRoleID)
	admin.PutJSON(ownerRoleURL, map[string]any{"name": "Altro", "permissions": []string{}, "revision": 0}).AssertForbidden()
	admin.DeleteJSON(ownerRoleURL, map[string]any{"revision": 0}).AssertForbidden()
	admin.PutJSON(fmt.Sprintf("%s/%d", staff, owner.ID), map[string]any{
		"role_id": orderRoleID, "active": true, "revision": 0,
	}).AssertUnprocessable().AssertJSONPath("errors.active.0", "Deve rimanere almeno un proprietario attivo.")

	email := "lettore-ordini@example.test"
	admin.PostJSON(staff, map[string]any{"name": "Ada", "email": email, "password": password, "role_id": orderRoleID}).AssertRedirect(staff)
	staffID := catalogID(t, admin, "users", "email", email)
	staffURL := fmt.Sprintf("%s/%d", staff, staffID)
	roleURL := fmt.Sprintf("%s/%d", roles, orderRoleID)
	admin.DeleteJSON(roleURL, map[string]any{"revision": 0}).AssertUnprocessable()
	reader := admin.NewBrowser()
	reader.Post("/admin/login", credentials(email, password)).AssertRedirect("/admin")
	reader.Get("/admin").AssertProp("adminPermissions", []string{"orders.read", "overview.read"}).
		AssertProp("overview.orders.total", 0).AssertProp("sales.metric", "amount")
	reader.Get("/admin/orders").AssertOK()
	for _, path := range []string{
		"/admin/catalog/products", "/admin/catalog/customers", "/admin/media", "/admin/catalog/taxes",
		"/admin/settings/regional", "/admin/content/pages", "/admin/orders/drafts", "/admin/diagnostics", roles, staff,
	} {
		reader.Get(path).AssertForbidden()
	}
	reader.PostJSON("/admin/orders/1/events", map[string]any{"action": "payment"}).AssertForbidden()
	reader.PostJSON("/admin/orders/1/payment/refund", nil).AssertForbidden()
	reader.PutJSON("/admin/orders/1/status/current", nil).AssertForbidden()
	reader.PostJSON(staff, map[string]any{"role_id": models.OwnerRoleID}).AssertForbidden()

	ordersRole["revision"], ordersRole["permissions"] = 0, []string{"overview.read", "orders.write"}
	admin.PutJSON(roleURL, ordersRole).AssertRedirect(roles)
	admin.PutJSON(roleURL, ordersRole).AssertUnprocessable()
	reader.Get("/admin/orders").AssertRedirect("/admin/login")
	reader.Post("/admin/login", credentials(email, password)).AssertRedirect("/admin")
	reader.Get("/admin").AssertProp("adminPermissions", []string{"orders.read", "orders.write", "overview.read"})
	reader.PostJSON("/admin/orders/1/events", map[string]any{"action": "payment"}).AssertForbidden()
	reader.PostJSON("/admin/orders/1/events", map[string]any{"action": "shipment"}).AssertForbidden()
	reader.PostJSON("/admin/orders/1/payment/refund", nil).AssertForbidden()
	reader.PostJSON("/admin/orders/1/payment/reconcile", nil).AssertForbidden()
	reader.PutJSON("/admin/orders/1/status/current", nil).AssertForbidden()
	reader.WithoutRedirects().PostJSON("/admin/orders/drafts", map[string]any{}).AssertStatus(302)
	reader.Get("/admin/orders/drafts/customers?q=ada").AssertForbidden()
	reader.Get("/admin/orders/drafts/customers/1").AssertForbidden()
	draftID := catalogID(t, admin, "shop_order_drafts", "admin_id", staffID)
	draftURL := fmt.Sprintf("/admin/orders/drafts/%d", draftID)
	reader.PutJSON(draftURL, map[string]any{
		"revision": 0, "details": map[string]any{"customer_id": 1},
	}).AssertForbidden()
	for _, action := range []string{"customers", "customer:1"} {
		reader.Post(draftURL, url.Values{
			"_method": {"PUT"}, "native": {"true"}, "revision": {"0"}, "action": {action},
		}).AssertForbidden()
	}

	admin.PutJSON(staffURL, map[string]any{"role_id": orderRoleID, "active": false, "revision": 1}).AssertRedirect(staff)
	admin.PutJSON(staffURL, map[string]any{"role_id": orderRoleID, "active": true, "revision": 2}).AssertRedirect(staff)
	reader.Get("/admin/orders").AssertRedirect("/admin/login")
	admin.PutJSON(staffURL, map[string]any{"role_id": orderRoleID, "active": false, "revision": 3}).AssertRedirect(staff)
	reader.From("/admin/login").Post("/admin/login", credentials(email, password)).AssertRedirectBackWithErrors("email")
}

func TestDelegatedAdministratorCannotGrantOrChangeHigherPermissions(t *testing.T) {
	admin := tests.NewAdmin(t)
	const roles = "/admin/settings/roles"
	const staff = "/admin/settings/administrators"
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	admin.PostJSON(roles, map[string]any{"name": "Delegato", "permissions": []string{"roles.write", "users.write", "brands.read"}}).AssertRedirect(roles)
	roleID := catalogID(t, admin, "admin_roles", "name", "Delegato")
	delegate := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &roleID
	}))
	operator := admin.NewBrowser().ActingAs(&delegate)
	operator.Get("/admin").AssertInertia("Admin/Dashboard").
		AssertProp("adminPermissions", []string{"brands.read", "roles.read", "roles.write", "users.read", "users.write"})
	operator.Get(roles).AssertProp("templates", []any{})
	operator.Get("/admin/catalog/references").AssertOK().AssertProp("entries.categories", []any{})
	operator.PostJSON("/admin/catalog/references/brands", map[string]any{"name": "Prova"}).AssertForbidden()
	operator.PostJSON("/admin/catalog/references/categories", map[string]any{"name": "Prova"}).AssertForbidden()
	operator.PostJSON(roles, map[string]any{"name": "Indebito", "permissions": []string{"orders.write"}}).AssertForbidden()
	operator.PutJSON(fmt.Sprintf("%s/%d", staff, owner.ID), map[string]any{"role_id": roleID, "active": false, "revision": 0}).AssertForbidden()
	operator.PostJSON(staff, map[string]any{
		"name": "Proprietario indebito", "email": "non-creato@example.test",
		"password": "Una-password-di-prova-2026", "role_id": models.OwnerRoleID,
	}).AssertForbidden()
	operator.PostJSON(roles, map[string]any{"name": "Lettura marchi", "permissions": []string{"brands.read"}}).AssertRedirect(roles)
	subordinate := catalogID(t, admin, "admin_roles", "name", "Lettura marchi")
	operator.PostJSON(staff, map[string]any{
		"name": "Lettore marchi", "email": "lettore-marchi@example.test",
		"password": "Una-password-di-prova-2026", "role_id": subordinate,
	}).AssertRedirect(staff)
}

func TestAdminPermissionMatrix(t *testing.T) {
	admin := tests.NewAdmin(t)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	routes := map[string]string{
		"promotions.read": "/settings/coupons", "shipping.read": "/settings/shipping", "payment_methods.read": "/settings/payments", "statuses.read": "/settings/order-statuses", "registration.read": "/settings/customer-fields",
		"groups.read": "/catalog/customer-groups", "users.read": "/settings/administrators", "roles.read": "/settings/roles", "orders.read": "/orders",
		"products.read": "/catalog/products", "customers.read": "/catalog/customers", "media.read": "/media",
		"pages.read": "/content/pages", "settings.read": "/settings/regional", "operations.read": "/operations",
		"email.read": "/settings/email", "taxes.read": "/settings/taxes",
	}
	for _, area := range adminaccess.Areas {
		permissions, err := adminaccess.NormalizePermissions([]adminaccess.Permission{area.Read})
		if err != nil || len(permissions) != 1 || permissions[0] != area.Read {
			t.Fatalf("lettura %s: %v", area.Read, err)
		}
		if area.Write != "" {
			both, err := adminaccess.NormalizePermissions([]adminaccess.Permission{area.Write})
			if err != nil || !slices.Equal(both, []adminaccess.Permission{area.Read, area.Write}) {
				t.Fatalf("modifica %s: %v", area.Write, both)
			}
		}
		name := "Test " + string(area.Read)
		admin.PostJSON("/admin/settings/roles", map[string]any{"name": name, "permissions": permissions}).AssertRedirect("/admin/settings/roles")
		id := catalogID(t, admin, "admin_roles", "name", name)
		user := admin.Create(factories.User.State(func(_ *factory.Faker, u *models.User) { u.IsAdmin, u.AdminActive, u.AdminRoleID = true, true, &id }))
		browser := admin.NewBrowser().ActingAs(&user)
		for key, path := range routes {
			response := browser.Get("/admin" + path)
			if string(area.Read) == key {
				response.AssertOK()
			} else {
				response.AssertForbidden()
			}
		}
		browser.PostJSON("/admin/settings/roles", nil).AssertForbidden()
		browser.PostJSON("/admin/orders/1/payment/refund", nil).AssertForbidden()
		browser.DeleteJSON("/admin/catalog/products/1", nil).AssertForbidden()
	}
}

func TestSpecificAdminActionsAreIndependent(t *testing.T) {
	admin := tests.NewAdmin(t)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	const roles = "/admin/settings/roles"
	admin.PostJSON(roles, map[string]any{"name": "Redazione", "permissions": []string{"products.write", "customers.write", "media.write", "settings.write", "products.bulk"}}).AssertRedirect(roles)
	id := catalogID(t, admin, "admin_roles", "name", "Redazione")
	user := admin.Create(factories.User.State(func(_ *factory.Faker, u *models.User) { u.IsAdmin, u.AdminActive, u.AdminRoleID = true, true, &id }))
	editor := admin.NewBrowser().ActingAs(&user)
	for _, path := range []string{"catalog/products/new", "catalog/products/import", "catalog/customers/new", "catalog/customers/1/recovery", "catalog/customer-groups", "settings/coupons", "settings/shipping", "settings/payments", "catalog/checkout-methods"} {
		editor.Get("/admin/" + path).AssertForbidden()
	}
	editor.DeleteJSON("/admin/catalog/products/1", nil).AssertForbidden()
	editor.PutJSON("/admin/catalog/products/bulk", map[string]any{"delete": true, "confirm": true, "products": []map[string]int{{"id": 1, "revision": 0}}}).AssertForbidden()
	editor.PostJSON("/admin/media/files/1/purge", nil).AssertForbidden()
	editor.PostJSON("/admin/media/maintenance", nil).AssertForbidden()
	editor.PostJSON("/admin/catalog/customers/1/access", nil).AssertForbidden()
	for _, action := range adminaccess.Actions {
		keys, err := adminaccess.NormalizePermissions([]adminaccess.Permission{action.Key})
		if err != nil || !slices.Contains(keys, action.Requires) || !slices.Contains(keys, action.Key) {
			t.Fatalf("%s: %v %v", action.Key, keys, err)
		}
	}
}

func TestRoleTemplatesAreEditableAndLimited(t *testing.T) {
	client := tests.NewAdmin(t)
	owner := client.Create(factories.User.State(factories.Admin))
	admin := client.ActingAs(&owner)
	const path = "/admin/settings/roles"
	result := admin.Get(path).AssertOK()
	templates := result.Prop[[]adminaccess.RoleTemplate]("templates")
	if len(templates) != 9 {
		t.Fatalf("modelli disponibili: %d", len(templates))
	}
	for _, template := range templates {
		if template.Name == "Proprietario" || slices.Contains(template.Permissions, adminaccess.RolesWrite) || slices.Contains(template.Permissions, adminaccess.UsersWrite) {
			t.Fatal(template.Name)
		}
		if template.Name == "Magazziniere" && (!slices.Contains(template.Permissions, adminaccess.OrdersStatus) || slices.Contains(template.Permissions, adminaccess.PaymentsRefund)) {
			t.Fatal(template.Name)
		}
		admin.PostJSON(path, map[string]any{"name": "Test " + template.Name, "permissions": template.Permissions}).AssertRedirect(path)
	}
}
