package feature_test

import (
	"fmt"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestCatalogOptionValuesCanBeSearchedAndManagedAcrossPages(t *testing.T) {
	client := tests.NewAdmin(t)
	admin := client.ActingAs(new(client.Create(factories.User.State(factories.Admin))))
	const options = "/admin/catalog/options"
	initial := make([]string, 51)
	for i := range initial {
		initial[i] = fmt.Sprintf("Colore %02d", i+1)
	}
	admin.PostJSON(options, map[string]any{"name": "Tonalità", "name_en": "Shades", "sort_order": 10, "values": initial}).AssertRedirect(options)
	admin.PostJSON(options, map[string]any{"name": "Taglia", "sort_order": 2}).AssertRedirect(options)
	color := catalogID(t, client, "catalog_options", "name", "Tonalità")
	size := catalogID(t, client, "catalog_options", "name", "Taglia")
	url := fmt.Sprintf("%s/%d", options, color)
	sizeURL := fmt.Sprintf("%s/%d", options, size)
	admin.Get(options).AssertProp("options.data.0.id", size).AssertProp("options.data.1.name_en", "Shades")
	admin.Get(url).AssertInertia("Admin/Catalog/OptionForm").AssertProp("values.total", 51).AssertProp("values.last_page", 2).
		AssertProp("values.data.0.name", "Colore 01").AssertProp("nextOrder", 51)
	admin.Get(url+"?page=2").AssertProp("values.data.0.name", "Colore 51").AssertProp("values.current_page", 2)

	last := catalogID(t, client, "catalog_option_values", "name", "Colore 51")
	update := fmt.Sprintf("%s/values/%d", url, last)
	rename := map[string]any{"value_name": "Lilla", "value_name_en": "Light purple 100%", "value_sort_order": 51}
	admin.PutJSON(fmt.Sprintf("%s/values/%d", sizeURL, last), rename).AssertNotFound()
	admin.PutJSON(update+"?q=Colore+51&page=2", rename).AssertRedirect(url + "?page=2")
	admin.Get(url+"?q=PURPLE").AssertProp("values.total", 1).AssertProp("values.data.0.id", last)
	admin.Get(url+"?q=%25").AssertProp("values.total", 1).AssertProp("values.data.0.name", "Lilla")
	admin.Get(url + "?q=" + strings.Repeat("x", 81)).AssertStatus(400)
	admin.Get(url+"?q=Colore").AssertProp("values.total", 50)
	admin.Get(url+"?q=Color").AssertProp("values.total", 50)

	admin.PostJSON(url+"/values?q=lilla", map[string]any{"value_name": "LILLA", "value_sort_order": 4}).AssertUnprocessable()
	admin.PostJSON(url+"/values?q=lilla", map[string]any{"value_name": "Porpora", "value_name_en": "Lilla", "value_sort_order": 4}).
		AssertRedirect(url + "?q=lilla")
	admin.Get(url+"?q=lilla").AssertProp("values.total", 2).AssertProp("values.data.0.name", "Porpora")
	admin.DeleteJSON(update, map[string]any{"confirm": false}).AssertUnprocessable()
	admin.DeleteJSON(update+"?q=purple", map[string]any{"confirm": true}).AssertRedirect(url + "?q=purple")
	admin.Get(url+"?q=purple").AssertProp("values.total", 0)
	admin.Get(url + "?page=99").AssertRedirect(url + "?page=2")
	admin.DeleteJSON(update, map[string]any{"confirm": true}).AssertNotFound()

	const roles = "/admin/settings/roles"
	admin.PostJSON(roles, map[string]any{"name": "Lettore opzioni", "permissions": []string{"products.read"}}).AssertRedirect(roles)
	role := catalogID(t, client, "admin_roles", "name", "Lettore opzioni")
	reader := client.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &role
	}))
	readOnly := client.NewBrowser().ActingAs(&reader)
	readOnly.Get(url).AssertOK()
	readOnly.PutJSON(url, map[string]any{"name": "Tonalità"}).AssertForbidden()
	readOnly.PostJSON(url+"/values", rename).AssertForbidden()
	readOnly.DeleteJSON(url, map[string]any{"confirm": true}).AssertForbidden()
	admin.DeleteJSON(url, map[string]any{"confirm": true}).AssertRedirect(options)
	admin.AssertDatabaseMissing("catalog_option_values", db.Values{"option_id": color})
	admin.Get(url).AssertNotFound()
	admin.PostJSON(url+"/values", rename).AssertNotFound()
	admin.PutJSON(url, map[string]any{"name": "Tonalità"}).AssertNotFound()
	admin.DeleteJSON(url, map[string]any{"confirm": true}).AssertNotFound()
}
