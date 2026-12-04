package feature_test

import (
	"fmt"
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestAttributeDirectoriesAndVersionedEditors(t *testing.T) {
	admin := tests.NewAdmin(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const groups = "/admin/catalog/attribute-groups"
	const attributes = "/admin/catalog/attributes"
	admin.Get(attributes+"/new").AssertProp("choices", []any{})
	admin.Post(attributes+"/new", url.Values{"name": {"Taglia"}}).AssertUnprocessable().
		AssertProp("issues.group_id.0", "Scegli un gruppo di attributi esistente.")
	admin.WithoutRedirects().Post(groups+"/new", url.Values{"name": {"Dimensioni"}, "name_en": {"Dimensions"}}).
		AssertStatus(302)
	groupID := catalogID(t, admin, "catalog_attribute_groups", "name", "Dimensioni")
	groupURL := fmt.Sprintf("%s/%d", groups, groupID)
	admin.Get(groupURL).AssertInertia("Admin/Catalog/AttributeForm").AssertProp("entry.revision", 0).
		AssertProp("entry.name_en", "Dimensions")
	for i := 1; i <= 20; i++ {
		if _, err := db.Table("catalog_attribute_groups").InsertGetID(admin.Context(), db.Values{
			"name": fmt.Sprintf("Gruppo %02d", i), "sort_order": i,
		}); err != nil {
			t.Fatal(err)
		}
	}
	admin.Get(groups).AssertProp("rows.total", 21).AssertProp("rows.data.0.id", groupID).
		AssertProp("rows.last_page", 2)
	admin.Get(groups+"?page=2").AssertProp("rows.data.0.name", "Gruppo 20").AssertProp("querySuffix", "?page=2")
	admin.Get(groups + "?page=99").AssertRedirect(groups + "?page=2")
	admin.Post(groupURL, url.Values{"_method": {"PUT"}, "name": {"Misure"}, "name_en": {"Measures"}, "revision": {"0"}}).
		AssertRedirect(groupURL)
	admin.Post(groupURL, url.Values{"_method": {"PUT"}, "name": {"Modifica superata"}, "revision": {"0"}}).
		AssertUnprocessable().AssertProp("entry.name", "Modifica superata").
		AssertProp("issues.revision.0", "La voce è cambiata. Riapri la scheda prima di riprovare.")
	form := url.Values{"name": {"Larghezza"}, "name_en": {"Width"}, "group_id": {strconv.FormatInt(groupID, 10)}, "sort_order": {"10"}}
	admin.WithoutRedirects().Post(attributes+"/new", form).AssertStatus(302)
	attributeID := catalogID(t, admin, "catalog_attributes", "name", "Larghezza")
	attributeURL := fmt.Sprintf("%s/%d", attributes, attributeID)
	admin.Get(attributes).AssertProp("rows.data.0.group_name", "Misure")
	admin.Post(groupURL, url.Values{"_method": {"DELETE"}, "confirm": {"true"}, "revision": {"1"}}).
		AssertUnprocessable().AssertProp("issues.confirm.0", "La voce è usata da attributi o prodotti.")

	admin.PostJSON("/admin/settings/roles", map[string]any{"name": "Lettura prodotti", "permissions": []string{"products.read"}}).
		AssertRedirect("/admin/settings/roles")
	roleID := catalogID(t, admin, "admin_roles", "name", "Lettura prodotti")
	reader := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &roleID
	}))
	auditor := admin.NewBrowser().ActingAs(&reader)
	auditor.Get(groups).AssertOK()
	auditor.Get(attributeURL).AssertProp("canWrite", false)
	auditor.Get(attributes + "/new").AssertForbidden()
	auditor.Post(attributes+"/new", form).AssertForbidden()

	admin.Post(attributeURL, url.Values{"_method": {"DELETE"}, "revision": {"0"}}).
		AssertUnprocessable().AssertProp("issues.confirm.0", "Conferma l’eliminazione della voce.")
	admin.Post(attributeURL, url.Values{"_method": {"DELETE"}, "confirm": {"true"}, "revision": {"0"}}).
		AssertRedirect(attributes)
	admin.Get(attributeURL).AssertNotFound()
	admin.Post(groupURL, url.Values{"_method": {"DELETE"}, "confirm": {"true"}, "revision": {"1"}}).
		AssertRedirect(groups)
}

func TestDedicatedProductAttributesPreserveIdentityAndProtectTheProductRevision(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	ctx := admin.Context()
	group, err := db.Table("catalog_attribute_groups").InsertGetID(ctx, db.Values{"name": "Dettagli", "name_en": "Details"})
	if err != nil {
		t.Fatal(err)
	}
	material, err := db.Table("catalog_attributes").InsertGetID(ctx, db.Values{"group_id": group, "name": "Materiale", "name_en": "Material"})
	if err != nil {
		t.Fatal(err)
	}
	width, err := db.Table("catalog_attributes").InsertGetID(ctx, db.Values{"group_id": group, "name": "Larghezza", "name_en": "Width"})
	if err != nil {
		t.Fatal(err)
	}
	taxClass := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	product := catalogProductData("borsa-stampa", "BORSA-STAMPA")
	product["status"], product["tax_class_id"], product["stock"] = "published", taxClass, 3
	admin.WithoutRedirects().PostJSON(productsPath, product).AssertStatus(302)
	productID := catalogID(t, admin, "catalog_products", "slug", "borsa-stampa")
	productURL := fmt.Sprintf("%s/%d", productsPath, productID)
	base := productURL + "/attributes"
	materialURL := fmt.Sprintf("%s/%d", base, material)
	widthURL := fmt.Sprintf("%s/%d", base, width)
	admin.Get(base+"/new").AssertProp("choices.0.name", "Dettagli · Larghezza").AssertProp("entry.revision", 0)
	form := url.Values{
		"revision": {"0"}, "attribute_id": {strconv.FormatInt(material, 10)},
		"value": {"Cotone"}, "value_en": {"Cotton"}, "sort_order": {"-1"},
	}
	admin.Post(base+"/new", form).AssertUnprocessable().AssertProp("entry.value_en", "Cotton").
		AssertProp("issues.sort_order.0", "Inserisci una posizione da 0 a 999999.")
	form.Set("sort_order", "20")
	admin.Post(base+"/new", form).AssertRedirect(materialURL)
	admin.AssertDatabaseHas("catalog_product_attributes", db.Values{"product_id": productID, "attribute_id": material, "position": 20})
	admin.Get(base+"/new").AssertProp("choices.0.id", width).AssertProp("entry.revision", 1)
	product["revision"] = 0
	admin.PutJSON(productURL, product).AssertUnprocessable()

	form.Set("revision", "1")
	admin.Post(base+"/new", form).AssertUnprocessable().
		AssertProp("issues.attribute_id.0", "Questo attributo è già assegnato al prodotto.")
	form.Set("attribute_id", strconv.FormatInt(width, 10))
	form.Set("value", "20 centimetri")
	form.Set("value_en", "20 centimetres")
	form.Set("sort_order", "0")
	admin.Post(base+"/new", form).AssertRedirect(widthURL)
	admin.Get(productURL+"?section=attributes").AssertProp("attributes.0.attribute_id", width).
		AssertProp("attributes.0.sort_order", 0).AssertProp("attributes.1.sort_order", 20)
	shop.Get("/products/borsa-stampa").AssertProp("specifications.0.attribute_id", width).
		AssertProp("specifications.0.value_en", "20 centimetres").AssertProp("specifications.1.attribute_id", material)

	form.Set("_method", "PUT")
	form.Set("value", "Cotone biologico")
	admin.Post(materialURL, form).AssertUnprocessable().AssertProp("entry.attribute_id", material).
		AssertProp("issues.revision.0", "Il prodotto è cambiato. Riapri la scheda prima di riprovare.")
	form.Set("revision", "2")
	form.Set("value_en", "Organic cotton")
	form.Set("sort_order", "0")
	admin.Post(materialURL, form).AssertRedirect(materialURL)
	admin.AssertDatabaseHas("catalog_product_attributes", db.Values{"product_id": productID, "attribute_id": material, "value_en": "Organic cotton"})
	admin.AssertDatabaseHas("catalog_product_attributes", db.Values{"product_id": productID, "attribute_id": width, "value": "20 centimetri"})
	other := admin.Create(factories.CatalogProduct)
	admin.Get(fmt.Sprintf("%s/%d/attributes/%d", productsPath, other.ID, material)).AssertNotFound()

	admin.Post(materialURL, url.Values{"_method": {"DELETE"}, "confirm": {"true"}, "revision": {"2"}}).
		AssertUnprocessable().AssertProp("issues.revision.0", "Il prodotto è cambiato. Riapri la scheda prima di riprovare.")
	admin.Post(materialURL, url.Values{"_method": {"DELETE"}, "confirm": {"true"}, "revision": {"3"}}).
		AssertRedirect(productURL + "?section=attributes")
	admin.Get(materialURL).AssertNotFound()
	shop.Get("/products/borsa-stampa").AssertProp("specifications.0.attribute_id", width)
	admin.AssertDatabaseHas("catalog_attributes", db.Values{"id": material, "name": "Materiale"})
}
