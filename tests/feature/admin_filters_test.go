package feature_test

import (
	"testing"

	"go.laravel.com/webtest"

	"app/database/factories"
	"app/tests"
)

func TestAdminListReloadsReturnFiltersAndResultsWithoutLookupTables(t *testing.T) {
	for _, test := range []struct {
		url, component, list, filters, choices string
	}{
		{"/admin/catalog/products", "Admin/Catalog/Products", "products", "filters", "references"},
		{"/admin/catalog/customers", "Admin/Customers/Index", "customers", "filters", "groups"},
		{"/admin/orders", "Admin/Orders/Index", "orders", "filters", "statuses"},
		{"/admin/catalog/colors", "Admin/Catalog/Colors", "values", "filter", "brands"},
	} {
		t.Run(test.component, func(t *testing.T) {
			client := tests.NewAdmin(t)
			owner := client.Create(factories.User.State(factories.Admin))
			page := client.ActingAs(&owner).Get(test.url + "?q=prova").AssertOK().AssertInertia(test.component)
			page.AssertInertiaMatches(func(props *webtest.JSON) { props.Has(test.choices).Etc() })
			page.ReloadOnly(test.list, test.filters, "filterIssues").
				AssertOK().AssertProp(test.filters+".q", "prova").AssertProp(test.list+".total", 0).
				AssertPropMissing(test.choices).AssertPropMissing("pageSizes")
		})
	}
}
