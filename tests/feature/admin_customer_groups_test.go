package feature_test

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestAdminCustomerGroupEditorVerifiesRevisionAndProtectsAssignments(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	const groups = "/admin/catalog/customer-groups"
	const newGroup = groups + "/new"
	const email = "customer-group-native@example.test"
	existing := createVerifiedCustomer(t, shop, "original-customer-group@example.test", models.PrivateCustomer)
	admin.Get(groups).AssertProp("groups.data.0.tier_count", 0).AssertProp("defaultGroupID", 1)
	admin.Get(groups+"/1").AssertProp("form.name_it", "Clienti default").AssertProp("isBase", true)
	admin.Get(newGroup).AssertInertia("Admin/Customers/GroupEditor").AssertProp("form.revision", 0)

	form := url.Values{
		"group[name_it]": {"Installatori"}, "group[name_en]": {"Installers"}, "group[revision]": {"0"},
		"group[is_default]": {"true"}, "group[quantity_discounts_enabled]": {"true"},
	}
	admin.Post(newGroup, form).AssertUnprocessable().AssertProp("issues.tiers.0", "Aggiungi almeno una fascia per attivare gli sconti.")
	form.Set("add_tier", "true")
	admin.Post(newGroup, form).AssertOK().AssertProp("form.tiers.0.minimum_quantity", 0).AssertProp("form.name_it", "Installatori")
	admin.AssertDatabaseCount("customer_groups", 1)
	form.Del("add_tier")
	form.Set("group[tiers][0][minimum_quantity]", "3")
	form.Set("group[tiers][0][percentage]", "12,50")
	admin.WithoutRedirects().Post(newGroup, form).AssertStatus(http.StatusSeeOther)
	group := catalogID(t, admin, "customer_groups", "name_it", "Installatori")
	editor := fmt.Sprintf("%s/%d", groups, group)
	admin.Get(groups).AssertProp("defaultGroupID", group).AssertProp("guestGroupID", group).
		AssertProp("groups.data.1.tier_count", 1)
	admin.Post(groups+"/1/delete", url.Values{"revision": {"1"}, "confirm": {"true"}}).AssertUnprocessable().AssertProp("issues.delete.0", "Il gruppo base non può essere eliminato.")
	admin.Get("/admin/catalog/customers/new").AssertProp("groupID", group)

	password := "Native-registration-password!"
	shop.NewBrowser().Post("/register", url.Values{
		"first_name": {"Ada"}, "last_name": {"Rossi"}, "email": {email},
		"password": {password}, "password_confirmation": {password},
	}).AssertRedirect("/verify-email")
	admin.AssertDatabaseHas("customers", db.Values{"email": email, "group_id": group})
	admin.AssertDatabaseHas("customers", db.Values{"id": existing.ID, "group_id": 1})
	admin.Post(editor+"/delete", url.Values{"revision": {"1"}, "confirm": {"true"}}).
		AssertUnprocessable().AssertProp("issues.delete.0", "Imposta un altro gruppo predefinito prima di eliminare questo gruppo.")

	form.Del("group[is_default]")
	form.Del("group[quantity_discounts_enabled]")
	form.Set("group[name_it]", "Nome non salvato")
	admin.Post(editor, form).AssertStatus(http.StatusConflict).AssertProp("form.name_it", "Nome non salvato")
	form.Set("group[revision]", "1")
	form.Set("group[name_it]", "Clienti default")
	admin.Post(editor, form).AssertUnprocessable().AssertProp("issues.name_it.0", "Esiste già un gruppo con questo nome.")
	form.Set("group[name_it]", "Installatori")
	admin.WithoutRedirects().Post(editor, form).AssertStatus(http.StatusSeeOther).AssertRedirect(editor)
	admin.Get(editor).AssertProp("form.quantity_discounts_enabled", false).AssertProp("form.tiers.0.percentage", "12,50")

	admin.PostJSON("/admin/settings/roles", map[string]any{"name": "Lettura gruppi", "permissions": []string{"customers.read"}}).AssertRedirect("/admin/settings/roles")
	roleID := catalogID(t, admin, "admin_roles", "name", "Lettura gruppi")
	employee := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &roleID
	}))
	viewer := admin.NewBrowser().ActingAs(&employee)
	viewer.Get(editor).AssertProp("canWrite", false)
	viewer.Get(newGroup).AssertForbidden()
	viewer.Post(editor, form).AssertForbidden()
	viewer.Post(editor+"/delete", nil).AssertForbidden()

	oldDefault := groups + "/1"
	admin.Post(oldDefault, url.Values{
		"group[name_it]": {"Clienti default"}, "group[name_en]": {"Customers"}, "group[revision]": {"2"}, "group[is_default]": {"true"},
	}).AssertRedirect(oldDefault)
	admin.Get(groups).AssertProp("defaultGroupID", 1).AssertProp("guestGroupID", 1)
	remove := url.Values{"revision": {"3"}, "confirm": {"true"}}
	admin.Post(editor+"/delete", remove).AssertUnprocessable().
		AssertProp("issues.delete.0", "Assegna i clienti del gruppo a un altro gruppo prima di eliminarlo.")
	customer := catalogID(t, admin, "customers", "email", email)
	admin.PutJSON(fmt.Sprintf("/admin/catalog/customers/%d", customer),
		map[string]any{"group_id": 1, "revision": 0}).AssertRedirect("/admin/catalog/customers")
	admin.WithoutRedirects().Post(editor+"/delete", remove).AssertStatus(http.StatusSeeOther).AssertRedirect(groups)
	admin.Get(editor).AssertNotFound()
	admin.AssertDatabaseMissing("customer_group_quantity_tiers", db.Values{"group_id": group})
}
