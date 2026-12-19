package feature_test

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/database/factories"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/operationlog"
	"app/tests"
)

const operationLogPath = "/admin/operations"

func TestAdminOperationLogRecordsChangesAndRestrictsAccess(t *testing.T) {
	client := tests.NewAdmin(t)
	client.Get(operationLogPath).AssertRedirect("/admin/login")
	initial, err := db.Table("operation_events").WhereEq("area", "access").Count(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	owner := client.Create(factories.User.State(factories.Admin))
	admin := client.ActingAs(&owner)
	const roles = "/admin/settings/roles"
	admin.PostJSON(roles, map[string]any{"name": "Lettore registro", "permissions": []string{"operations.read"}}).AssertRedirect(roles)
	roleID := catalogID(t, client, "admin_roles", "name", "Lettore registro")
	reader := client.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &roleID
	}))
	admin.PostJSON(roles, map[string]any{"name": "Lettore catalogo", "permissions": []string{"products.read"}}).AssertRedirect(roles)
	otherRoleID := catalogID(t, client, "admin_roles", "name", "Lettore catalogo")
	other := client.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &otherRoleID
	}))
	client.NewBrowser().ActingAs(&other).Get(operationLogPath).AssertForbidden()
	logReader := client.NewBrowser().ActingAs(&reader)
	logReader.Get(operationLogPath + "/missing").AssertNotFound()
	logReader.Get(operationLogPath + "?area=unknown").AssertStatus(400)
	logReader.Get(operationLogPath + "?page=1000001").AssertStatus(400)

	const refs = "/admin/catalog/references"
	const confidential = "private-catalog-test-title"
	admin.PostJSON(refs+"/categories", map[string]any{"name": confidential}).AssertRedirect(refs)
	id := catalogID(t, client, "catalog_categories", "slug", confidential)
	category := fmt.Sprintf("%s/categories/%d", refs, id)
	admin.PutJSON(category, map[string]any{"name": confidential, "active": false}).AssertRedirect(refs)
	admin.DeleteJSON(category, nil).AssertRedirect(refs)
	result := logReader.Get(operationLogPath+"?area=catalog").AssertHeader("Cache-Control", "no-store").
		AssertInertia("Admin/Operations").AssertProp("events.total", 3)
	for i, action := range []string{"DELETE", "UPDATE", "INSERT"} {
		key := fmt.Sprintf("events.data.%d", i)
		result.AssertProp(key+".action", action).AssertProp(key+".resource", "catalog_categories").
			AssertProp(key+".resource_key", strconv.FormatInt(id, 10)).AssertProp(key+".administrator_id", owner.ID)
	}
	if strings.Contains(result.Body, confidential) {
		t.Fatal("operation history contains a catalog field value")
	}
	logReader.Get(operationLogPath+"?area=pages").AssertProp("events.total", 0)
	logReader.Get(operationLogPath+"?area=access").AssertProp("events.total", initial+5).AssertPropMissing("events.data.1.role_change")

	// A background write on the same connection must not inherit the web actor.
	if err := db.Table("catalog_categories").Insert(client.Context(), db.Values{"name": "Automatico", "slug": "automatico"}); err != nil {
		t.Fatal(err)
	}
	logReader.Get(operationLogPath+"?area=catalog").AssertProp("events.data.0.administrator_id", nil)
}

func TestAdminOperationLogIsAtomicAppendOnlyAndPaginated(t *testing.T) {
	client := tests.NewAdmin(t)
	owner := client.Create(factories.User.State(factories.Admin))
	admin := client.ActingAs(&owner)
	before, err := db.Table("operation_events").Count(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	var categories []db.Values
	for i := range 21 {
		name := fmt.Sprintf("Test categoria %02d", i)
		categories = append(categories, db.Values{"name": name, "slug": fmt.Sprintf("test-categoria-%02d", i)})
	}
	if err := db.Table("catalog_categories").Insert(client.Context(), categories...); err != nil {
		t.Fatal(err)
	}
	rejected := errors.New("operation rejected")
	err = operationlog.Transaction(operationlog.WithActor(client.Context(), owner.ID), func(ctx context.Context) error {
		if err := db.Table("catalog_categories").Insert(ctx, db.Values{"name": "Annullata", "slug": "annullata"}); err != nil {
			return err
		}
		return rejected
	})
	if !errors.Is(err, rejected) {
		t.Fatalf("want rollback, got %v", err)
	}
	client.AssertDatabaseMissing("catalog_categories", db.Values{"slug": "annullata"})
	client.AssertDatabaseCount("operation_events", int(before)+len(categories))
	for _, sql := range []string{
		"UPDATE operation_events SET resource_key = 'changed'",
		"DELETE FROM operation_events",
		"TRUNCATE operation_events",
	} {
		if _, err := db.Exec(client.Context(), sql); err == nil {
			t.Fatalf("journal accepted %q", sql)
		}
	}
	first := admin.Get(operationLogPath+"?area=catalog").AssertProp("events.total", 21).AssertProp("events.current_page", 1)
	next := first.Prop[string]("events.next_page_url")
	if !strings.Contains(next, "area=catalog") {
		t.Fatalf("pagination dropped the area filter: %q", next)
	}
	admin.Get(operationLogPath+"?area=catalog&page=2").
		AssertProp("events.total", 21).AssertProp("events.current_page", 2).
		AssertProp("events.data.0.administrator_id", nil).AssertPropMissing("events.data.1")
}

func TestSupportRoleHistory(t *testing.T) {
	client := tests.NewAdmin(t)
	owner := client.Create(factories.User.State(factories.Admin))
	svc := services.From(client.Context())
	svc.Managed = true
	svc.ManagedShopID = "test-shop"
	token, err := adminaccess.IssueSupport(client.Context(), 42, "https://central.test/admin/shops")
	if err != nil {
		t.Fatal(err)
	}
	client.PostJSON("/admin/support", map[string]string{"token": token}).AssertOK()
	const roles = "/admin/settings/roles"
	client.PostJSON(roles, map[string]any{"name": "Staff", "permissions": []string{"orders.read"}}).AssertRedirect(roles)
	id := catalogID(t, client, "admin_roles", "name", "Staff")
	client.PutJSON(fmt.Sprintf("%s/%d", roles, id), map[string]any{"revision": 0, "name": "Staff", "permissions": []string{"products.read"}}).AssertRedirect(roles)
	result := client.Get(operationLogPath+"?area=access").AssertOK().AssertProp("events.data.0.administrator_id", owner.ID).AssertProp("events.data.0.support.central_id", 42).AssertProp("events.data.0.support.shop", "test-shop").AssertProp("events.data.0.role_change.added.0", "products.read").AssertProp("events.data.0.role_change.removed.0", "orders.read").AssertProp("events.data.0.role_change.assigned", 0)
	session := result.Prop[string]("events.data.0.support.session")
	if session == "" || strings.Contains(result.Body, token) {
		t.Fatal("identificatore di assistenza non valido")
	}
	result.AssertProp("events.data.1.support.session", session)
	if err := adminaccess.RevokeSupport(client.Context()); err != nil {
		t.Fatal(err)
	}
	client.GetJSON(operationLogPath).AssertUnauthorized()
	other := client.NewBrowser().ActingAs(&owner)
	other.PostJSON(roles, map[string]any{"name": "Locale", "permissions": []string{"roles.read"}}).AssertRedirect(roles)
	other.Get(operationLogPath + "?area=access").AssertPropMissing("events.data.0.support")
}
