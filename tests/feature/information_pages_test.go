package feature_test

import (
	"fmt"
	"testing"

	"app/database/factories"
	"app/tests"
)

func TestInformationPagesPublishNavigationTranslationsAndSafeHTML(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	const path = "/admin/content/pages"
	admin.Get(path).AssertInertia("Admin/Content/Pages")
	input := map[string]any{"slug": "informazioni", "name": "Informazioni", "header_menu": true, "footer_menu": true,
		"body": `<style>p{color:red}</style><p><u>Sottolineato</u> <s>Barrato</s></p><table style="width:100%"><caption>Dati</caption><tbody><tr><th scope="row">Misure</th><td colspan="2">40 cm</td></tr></tbody></table>`,
		"rich": true, "name_en": "Information", "seo_description_en": "Read about the shop"}
	admin.WithoutRedirects().PostJSON(path, input).AssertStatus(302)
	id := catalogID(t, admin, "store_pages", "slug", "informazioni")
	edit := fmt.Sprintf("%s/%d", path, id)
	shop.Get("/pages/informazioni").AssertNotFound()
	shop.Get("/").AssertProp("contentNavigation", []any{})
	input["revision"], input["published"] = 0, true
	admin.PutJSON(edit, input).AssertRedirect(edit)
	const safe = `<p><u>Sottolineato</u> <s>Barrato</s></p><table><caption>Dati</caption><tbody><tr><th scope="row">Misure</th><td colspan="2">40 cm</td></tr></tbody></table>`
	shop.Get("/pages/informazioni").AssertInertia("Shop/Content/Page").AssertProp("body", safe).AssertProp("rich", true)
	shop.Get("/en/pages/informazioni").AssertProp("name", "Information").AssertProp("body", safe).AssertProp("seoDescription", "Read about the shop")
	shop.Get("/").AssertProp("contentNavigation.0.slug", "informazioni")
	input["revision"], input["slug"], input["body"], input["rich"] = 1, "nuove-informazioni", "Il testo <strong>rimane letterale</strong>.", false
	admin.PutJSON(edit, input).AssertRedirect(edit)
	shop.WithoutRedirects().Get("/pages/informazioni").AssertStatus(301).AssertRedirect("/pages/nuove-informazioni")
	shop.Get("/pages/nuove-informazioni").AssertProp("body", "Il testo <strong>rimane letterale</strong>.").AssertProp("rich", false)
	admin.PostJSON(path, map[string]any{"slug": "informazioni", "name": "Altra pagina"}).AssertUnprocessable()
	admin.DeleteJSON(edit, map[string]any{"revision": 1, "confirm": true}).AssertUnprocessable()
	admin.DeleteJSON(edit, map[string]any{"revision": 2, "confirm": true}).AssertRedirect(path)
	shop.Get("/pages/informazioni").AssertNotFound()
}
