package feature_test

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/database/factories"
	"app/models"
	"app/support/checkout"
	"app/tests"
)

func TestOrderStatusEditorSharesRevisionWithPaymentsAndProtectsReferences(t *testing.T) {
	admin := tests.NewAdmin(t)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	const statuses = "/admin/settings/order-statuses"
	const methods = "/admin/catalog/checkout-methods"
	const newStatus = statuses + "/new"
	const methodName = "Contrassegno verifica"
	const name = "Controllo manuale"

	admin.NewBrowser().Get(newStatus).AssertRedirect("/admin/login")
	payment := map[string]any{"name": methodName, "kind": "cash_on_delivery", "fee_kind": "fixed", "fee": "0", "threshold": "0"}
	admin.PostJSON(methods, withMethodRevisions(t, admin, payment)).AssertRedirect(methods)
	methodID := catalogID(t, admin, "shop_checkout_methods", "name", methodName)
	method := fmt.Sprintf("%s/%d", methods, methodID)
	stalePayment := withMethodRevisions(t, admin, payment)
	revision := func(path string) string {
		page := admin.Get(path).AssertInertia("Admin/Orders/StatusEditor")
		return strconv.FormatInt(page.Prop[int64]("form.payment_revision"), 10)
	}

	form := url.Values{
		"name_it": {name}, "name_en": {"Manual review"}, "color": {"teal"}, "sort_order": {"14"},
		"payment_revision": {revision(newStatus)},
	}
	admin.Post(newStatus, form).AssertUnprocessable().AssertProp("issues.color.0", "Usa un colore esadecimale a sei cifre.").
		AssertProp("form.name_en", "Manual review")
	form.Set("options", "true")
	form.Set("notify", "true")
	form.Set("subject_it", "Ordine {ordine}")
	form.Set("color", "#0369A1")
	admin.WithoutRedirects().Post(newStatus, form).AssertStatus(http.StatusSeeOther)
	id := catalogID(t, admin, "shop_order_statuses", "name_it", name)
	editor := fmt.Sprintf("%s/%d", statuses, id)
	admin.Get(editor).AssertProp("status.color", "#0369a1").AssertProp("status.role", checkout.StatusCustom).AssertProp("form.subject_it", "Ordine {ordine}").AssertProp("form.notify", true)
	admin.PutJSON(method, stalePayment).AssertUnprocessable().AssertJSONPath("errors.method_revision.0",
		"La configurazione del metodo è cambiata. Ricarica la pagina prima di proseguire.")
	form.Set("payment_revision", revision(editor))
	form.Set("revision", "0")

	payment["initial_status_id"] = id
	admin.PutJSON(method, withMethodRevisions(t, admin, payment)).AssertRedirect(methods)
	form.Set("name_it", "Bozza obsoleta")
	admin.Post(editor, form).AssertStatus(http.StatusConflict).AssertProp("form.name_it", "Bozza obsoleta")
	admin.Get(editor).AssertProp("references.payments.0.id", methodID).AssertProp("references.payments.0.name", methodName)
	remove := url.Values{"revision": {"0"}, "payment_revision": {revision(editor)}, "confirm": {"true"}}
	admin.Post(editor+"/delete", remove).AssertUnprocessable().AssertProp("issues.confirm.0",
		"Lo stato è usato da un metodo di pagamento o nello storico degli ordini.")

	shipping := withMethodRevisions(t, admin, map[string]any{
		"name": "Ritiro verifica", "kind": "pickup", "fee_kind": "fixed", "fee": "0", "threshold": "0", "countries": []string{"IT"},
	})
	form.Set("name_it", "Verifica conclusiva")
	form.Set("payment_revision", revision(editor))
	admin.WithoutRedirects().Post(editor, form).AssertStatus(http.StatusSeeOther).AssertRedirect(editor)
	admin.PostJSON(methods, shipping).AssertRedirect(methods)
	admin.AssertDatabaseHas("shop_order_statuses", db.Values{"id": id, "name_it": "Verifica conclusiva", "revision": 1})
	admin.Post(editor+"/delete", remove).AssertStatus(http.StatusConflict)

	admin.PostJSON("/admin/settings/roles", map[string]any{"name": "Lettura impostazioni", "permissions": []string{"statuses.read"}}).
		AssertRedirect("/admin/settings/roles")
	roleID := catalogID(t, admin, "admin_roles", "name", "Lettura impostazioni")
	employee := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &roleID
	}))
	viewer := admin.NewBrowser().ActingAs(&employee)
	viewer.Get(editor).AssertProp("canWrite", false)
	viewer.Get(newStatus).AssertForbidden()
	viewer.Post(editor, form).AssertForbidden()
	viewer.Post(editor+"/delete", remove).AssertForbidden()

	payment["initial_status_id"] = nil
	admin.PutJSON(method, withMethodRevisions(t, admin, payment)).AssertRedirect(methods)
	remove.Set("revision", "1")
	remove.Set("payment_revision", revision(editor))
	admin.WithoutRedirects().Post(editor+"/delete", remove).AssertStatus(http.StatusSeeOther).AssertRedirect(statuses)
	admin.Get(editor).AssertNotFound()
}
