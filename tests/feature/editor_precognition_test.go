package feature_test

import (
	"fmt"
	"testing"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestEditorPrecognition(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner).WithPrecognition()
	const products = "/admin/catalog/products"
	const customers = "/admin/catalog/customers"
	const coupons = "/admin/settings/coupons/new"
	for _, tc := range []struct{ path, key, bad, good, message string }{
		{products, "model", "bad code", "abc-12", "Inserisci un codice modello valido, fino a 64 caratteri."},
		{products, "slug", "?", "hello-world", "Usa lettere minuscole, numeri e trattini."},
		{customers, "email", "invalid", "ada@example.test", "Inserisci un indirizzo email valido."},
		{coupons, "code", "!", "SALE", "Usa fino a 40 lettere, numeri, trattini o underscore, iniziando con una lettera o un numero."},
		{coupons, "value", "101", "100", "Inserisci un importo positivo o una percentuale fino al 100%."},
	} {
		t.Run(tc.key, func(t *testing.T) {
			c := admin.WithHeader("Precognition-Validate-Only", tc.key)
			c.PostJSON(tc.path, map[string]string{tc.key: tc.bad, "kind": "percent"}).AssertUnprocessable().AssertJSONPath("errors."+tc.key+".0", tc.message)
			c.PostJSON(tc.path, map[string]string{tc.key: tc.good, "kind": "percent"}).AssertSuccessfulPrecognition()
		})
	}
	admin.WithHeader("Precognition-Validate-Only", "value").PostJSON(coupons, map[string]string{"value": "101", "kind": "fixed"}).AssertSuccessfulPrecognition()

	customer := createVerifiedCustomer(t, shop, "existing@example.test", models.PrivateCustomer)
	shop = shop.ActingAs(&customer).WithPrecognition().WithHeader("Precognition-Validate-Only", "label")
	shop.PostJSON("/account/addresses", map[string]string{"label": ""}).AssertUnprocessable().AssertJSONPath("errors.label.0", "Inserisci un nome per l’indirizzo.")
	shop.PostJSON("/account/addresses", map[string]string{"label": "Casa"}).AssertSuccessfulPrecognition()
	url := fmt.Sprintf("%s/%d", customers, customer.ID)
	admin.WithHeader("Precognition-Validate-Only", "email").PutJSON(url, map[string]string{"email": "new@example.test"}).AssertSuccessfulPrecognition()
	admin.WithHeader("Precognition-Validate-Only", "label").PostJSON(url+"/addresses", map[string]string{"label": "Casa"}).AssertSuccessfulPrecognition()
}
