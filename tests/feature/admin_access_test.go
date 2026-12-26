package feature_test

import (
	"fmt"
	"net/url"
	"slices"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"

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
	admin.Get(staff).AssertInertia("Admin/Access/Administrators").AssertProp("administrators.total", 1).AssertProp("active", 1)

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
	reader.Get("/admin/payment-connections").AssertForbidden()
	reader.PostJSON("/admin/payment-connections", nil).AssertForbidden()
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
	admin.Get(staff).AssertProp("administrators.total", 2).AssertProp("active", 1)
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
		"returns.read": "/returns", "email.read": "/settings/email", "taxes.read": "/settings/taxes",
	}
	for _, area := range adminaccess.Areas {
		permissions, err := adminaccess.NormalizePermissions(t.Context(), []adminaccess.Permission{area.Read})
		if err != nil || len(permissions) != 1 || permissions[0] != area.Read {
			t.Fatalf("lettura %s: %v", area.Read, err)
		}
		if area.Write != "" {
			both, err := adminaccess.NormalizePermissions(t.Context(), []adminaccess.Permission{area.Write})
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
		keys, err := adminaccess.NormalizePermissions(t.Context(), []adminaccess.Permission{action.Key})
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
	if len(templates) != 10 {
		t.Fatalf("modelli disponibili: %d", len(templates))
	}
	for _, template := range templates {
		if template.Name == "Proprietario" || slices.Contains(template.Permissions, adminaccess.RolesWrite) || slices.Contains(template.Permissions, adminaccess.UsersWrite) {
			t.Fatal(template.Name)
		}
		if template.Name == "Operatore catalogo" && (!slices.Contains(template.Permissions, adminaccess.VariantsCreate) || slices.Contains(template.Permissions, adminaccess.VariantsDelete) || slices.Contains(template.Permissions, adminaccess.ProductsPromotions)) {
			t.Fatal(template.Name)
		}
		if template.Name == "Grafico" && !slices.Equal(template.Permissions, []adminaccess.Permission{adminaccess.MockupsManage, adminaccess.OrdersRead}) {
			t.Fatal(template)
		}
		if template.Name == "Magazziniere" && (!slices.Contains(template.Permissions, adminaccess.OrdersStatus) || slices.Contains(template.Permissions, adminaccess.PaymentsRefund)) {
			t.Fatal(template.Name)
		}
		admin.PostJSON(path, map[string]any{"name": "Test " + template.Name, "permissions": template.Permissions}).AssertRedirect(path)
	}
}

func TestRolePermissionOrderDoesNotRevokeSession(t *testing.T) {
	admin := tests.NewAdmin(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	id, err := adminaccess.Roles.InsertGetID(admin.Context(), db.Values{"name": "Migrato", "permissions": db.NewJSON([]string{"products.read", "orders.read", "products.read"})})
	if err != nil {
		t.Fatal(err)
	}
	user := admin.Create(factories.User.State(func(_ *factory.Faker, u *models.User) { u.IsAdmin, u.AdminActive, u.AdminRoleID = true, true, &id }))
	reader := admin.NewBrowser()
	reader.Post("/admin/login", credentials(user.Email, "password")).AssertRedirect("/admin")
	reader.Get("/admin/orders").AssertOK()
	path := fmt.Sprintf("/admin/settings/roles/%d", id)
	admin.PutJSON(path, map[string]any{"name": "Rinominato", "revision": 0, "permissions": []string{"orders.read", "products.read"}}).AssertRedirect("/admin/settings/roles")
	reader.Get("/admin/orders").AssertOK()
	admin.PutJSON(path, map[string]any{"name": "Rinominato", "revision": 1, "permissions": []string{"orders.read"}}).AssertRedirect("/admin/settings/roles")
	reader.Get("/admin/orders").AssertRedirect("/admin/login")
}

func TestAdminActionHTTPMatrix(t *testing.T) {
	for _, spec := range []struct {
		key, base, method, path string
		status                  int
	}{
		{"products.create", "products.write", "GET", "catalog/products/new", 200},
		{"products.import", "products.write", "GET", "catalog/products/import", 200},
		{"products.bulk", "products.write", "POST", "catalog/products/bulk", 422},
		{"products.delete", "products.write", "DELETE", "catalog/products/1", 422},
		{"customers.create", "customers.write", "GET", "catalog/customers/new", 200},
		{"customers.recovery", "customers.write", "GET", "catalog/customers/1/recovery", 404},
		{"media.purge", "media.write", "GET", "media/maintenance", 200},
		{"orders.status", "orders.write", "PUT", "orders/1/status/current", 422},
		{"payments.manage", "payments.read", "POST", "orders/1/attempts/1/session", 422},
		{"payments.refund", "payments.manage", "POST", "orders/1/payment/refund", 422},
		{"payments.collect", "orders.write", "POST", "orders/1/events", 422},
	} {
		t.Run(spec.key, func(t *testing.T) {
			admin := tests.NewAdmin(t)
			admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
			for _, permission := range []string{spec.base, spec.key} {
				const roles = "/admin/settings/roles"
				admin.PostJSON(roles, map[string]any{"name": permission, "permissions": []string{permission}}).AssertRedirect(roles)
				id := catalogID(t, admin, "admin_roles", "name", permission)
				user := admin.Create(factories.User.State(func(_ *factory.Faker, u *models.User) { u.IsAdmin, u.AdminActive, u.AdminRoleID = true, true, &id }))
				client := admin.NewBrowser().ActingAs(&user)
				status := spec.status
				if permission == spec.base {
					status = 403
				}
				path := "/admin/" + spec.path
				// Invalid submissions reach validation only for the authorized profile.
				switch spec.method {
				case "GET":
					client.Get(path).AssertStatus(status)
				case "PUT":
					client.PutJSON(path, map[string]any{}).AssertStatus(status)
				case "DELETE":
					client.DeleteJSON(path, map[string]any{}).AssertStatus(status)
				case "POST":
					data := map[string]any{}
					if spec.key == "payments.collect" {
						data["action"] = "payment"
					}
					client.PostJSON(path, data).AssertStatus(status)
				}
			}
		})
	}
}

func TestCatalogPromotionAndVariantPermissions(t *testing.T) {
	admin := tests.NewAdmin(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	operator := func(key string) *laraveltest.Client {
		t.Helper()
		const roles = "/admin/settings/roles"
		admin.PostJSON(roles, map[string]any{"name": key, "permissions": []string{"products.write", key}}).AssertRedirect(roles)
		id := catalogID(t, admin, "admin_roles", "name", key)
		user := admin.Create(factories.User.State(func(_ *factory.Faker, u *models.User) { u.IsAdmin, u.AdminActive, u.AdminRoleID = true, true, &id }))
		return admin.NewBrowser().ActingAs(&user)
	}
	editor, creator, remover, promoter := operator("promotions.write"), operator("variants.create"), operator("variants.delete"), operator("products.promotions")
	admin.PostJSON("/admin/catalog/options", map[string]any{"name": "Taglia", "values": []string{"S", "M"}}).AssertRedirect("/admin/catalog/options")
	axis := catalogID(t, admin, "catalog_options", "name", "Taglia")
	small := catalogID(t, admin, "catalog_option_values", "name", "S")
	input := catalogProductData("felpa", "FELPA")
	input["option_ids"] = []int64{axis}
	input["currency"], input["price_mode"] = "EUR", "inclusive"
	admin.WithoutRedirects().PostJSON(productsPath, input).AssertStatus(302)
	id := catalogID(t, admin, "catalog_products", "slug", "felpa")
	path := fmt.Sprintf("%s/%d", productsPath, id)
	variants := path + "/variants"
	input["revision"] = 0
	input["promotion"] = map[string]any{"mode": "variant", "enabled": true}
	editor.PutJSON(path, input).AssertForbidden()
	promoter.PutJSON(path, input).AssertRedirect(path)
	delete(input, "promotion")
	input["revision"] = 1
	row := map[string]any{"sku": "FELPA-S", "price": "14,50", "active": true, "stock": 10, "value_ids": []int64{small}}
	input["variants"] = []any{row}
	editor.PostJSON(variants, row).AssertForbidden()
	editor.PutJSON(path, input).AssertForbidden()
	creator.PutJSON(path, input).AssertRedirect(path)
	variant := catalogID(t, admin, "catalog_variants", "sku", "FELPA-S")
	url := fmt.Sprintf("%s/%d", variants, variant)
	input["revision"] = 2
	row["id"], row["revision"], row["special_price"] = variant, 0, "9,00"
	editor.PutJSON(path, input).AssertForbidden()
	editor.PutJSON(url, row).AssertForbidden()
	promoter.PutJSON(url, row).AssertRedirect(variants)
	delete(row, "special_price")
	input["revision"], row["revision"] = 3, 1
	editor.PutJSON(path, input).AssertRedirect(path)
	admin.AssertDatabaseHas("catalog_variants", db.Values{"id": variant, "special_cents": 900})
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": id, "promotion_enabled": true})
	input["revision"] = 4
	input["variants"] = []any{map[string]any{"id": variant, "revision": 2, "remove": true}}
	editor.PutJSON(path, input).AssertForbidden()
	creator.DeleteJSON(url, map[string]any{"revision": 2, "confirm": true}).AssertForbidden()
	remover.PutJSON(path, input).AssertRedirect(path)
	admin.AssertDatabaseMissing("catalog_variants", db.Values{"id": variant})
	delete(row, "id")
	delete(row, "revision")
	creator.PostJSON(variants, row).AssertRedirect(variants)
	variant = catalogID(t, admin, "catalog_variants", "sku", "FELPA-S")
	remover.DeleteJSON(fmt.Sprintf("%s/%d", variants, variant), map[string]any{"revision": 0, "confirm": true}).AssertRedirect(variants)
}
