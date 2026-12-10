package feature_test

import (
	"fmt"
	"testing"

	"app/database/factories"
	"app/tests"
)

func TestProductSpecificationsAndDirectedRecommendations(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	const attributes = "/admin/catalog/attributes"
	admin.PostJSON(attributes+"/groups", map[string]any{"name": "Dimensioni", "name_en": "Dimensions"}).AssertRedirect(attributes)
	group := catalogID(t, admin, "catalog_attribute_groups", "name", "Dimensioni")
	admin.PostJSON(attributes+"/items", map[string]any{"name": "Capacità", "name_en": "Capacity", "group_id": group}).AssertRedirect(attributes)
	attribute := catalogID(t, admin, "catalog_attributes", "name", "Capacità")
	admin.Get(attributes).AssertInertia("Admin/Catalog/Attributes").AssertProp("rows.data.0.group_id", group)
	admin.PostJSON("/admin/catalog/references/categories", map[string]any{"name": "Borracce"}).AssertRedirect("/admin/catalog/references")
	category := catalogID(t, admin, "catalog_categories", "slug", "borracce")
	taxClass := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	makeProduct := func(slug, status string, categoryID any) map[string]any {
		data := catalogProductData(slug, slug)
		data["status"], data["price"], data["stock"], data["tax_class_id"], data["category_id"] = status, "10,00", 10, taxClass, categoryID
		admin.WithoutRedirects().PostJSON(productsPath, data).AssertStatus(302)
		return data
	}
	source := makeProduct("borraccia", "published", category)
	makeProduct("accessorio", "published", category)
	makeProduct("futuro", "draft", category)
	makeProduct("diverso", "published", nil)
	sourceID := catalogID(t, admin, "catalog_products", "slug", "borraccia")
	futureID := catalogID(t, admin, "catalog_products", "slug", "futuro")
	otherID := catalogID(t, admin, "catalog_products", "slug", "diverso")
	editPath := fmt.Sprintf("%s/%d", productsPath, sourceID)
	admin.Get(fmt.Sprintf("%s/related-candidates?q=borraccia&product_id=%d", productsPath, sourceID)).AssertJSON([]any{})
	admin.Get(productsPath+"/related-candidates?q=FUTU").AssertJSONPath("0.id", futureID)
	source["revision"], source["related_mode"] = 0, "category"
	const sizes = `<table><thead><tr><th scope="col"><p>Taglia</p></th></tr></thead><tbody><tr><th scope="row"><p>Larghezza</p></th><td colspan="2"><p>59,5</p></td></tr></tbody></table>`
	source["description"], source["description_rich"] = "<p><strong>Acciaio</strong><script>hidden()</script></p>"+sizes, true
	source["attributes"] = []map[string]any{{"attribute_id": attribute, "value": "500 ml", "value_en": "500 ml"}}
	admin.PutJSON(editPath, source).AssertRedirect(editPath)
	admin.Get(editPath).AssertProp("attributes.0.attribute_id", attribute).AssertProp("product.related_mode", "category")
	shop.Get("/products/borraccia").AssertProp("specifications.0.group_name", "Dimensioni").
		AssertProp("specifications.0.name", "Capacità").AssertProp("specifications.0.value", "500 ml").
		AssertProp("related.0.slug", "accessorio").AssertProp("related.0.price_cents", 1000).
		AssertProp("product.description_rich", true).AssertProp("product.description", "<p><strong>Acciaio</strong></p>"+sizes)
	admin.DeleteJSON(fmt.Sprintf("%s/items/%d", attributes, attribute), nil).AssertUnprocessable()
	source["revision"], source["related_ids"] = 1, []int64{futureID}
	admin.PutJSON(editPath, source).AssertRedirect(editPath)
	shop.Get("/products/borraccia").AssertProp("related", []any{})
	source["revision"], source["related_ids"] = 2, []int64{otherID, futureID}
	admin.PutJSON(editPath, source).AssertRedirect(editPath)
	shop.Get("/products/borraccia").AssertProp("related.0.slug", "diverso")
	shop.Get("/products/diverso").AssertProp("related", []any{})
	source["revision"], source["related_ids"] = 3, []int64{sourceID}
	admin.PutJSON(editPath, source).AssertUnprocessable()
	shop.Get("/products/borraccia").AssertProp("related.0.slug", "diverso")
	delete(source, "related_ids")
	delete(source, "attributes")
	source["name"] = "Borraccia aggiornata"
	admin.PutJSON(editPath, source).AssertRedirect(editPath)
	shop.Get("/products/borraccia").AssertProp("specifications.0.value", "500 ml").AssertProp("related.0.slug", "diverso")
}
