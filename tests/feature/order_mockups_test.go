package feature_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/handlers/configurator/mockups"
	p "app/internal/configprotocol"
	"app/models"
	"app/services"
	"app/support/checkout"
	"app/support/customization"
	"app/tests"
)

func TestOrderMockupReview(t *testing.T) {
	env := laraveltest.Env(map[string]string{"APP_URL": "https://shop.example.test", "MAIL_MAILER": "smtp", "MAIL_HOST": "smtp.example.test", "MAIL_PORT": "465", "MAIL_ENCRYPTION": "tls"})
	shop := tests.New(t, env)
	admin := tests.AdminOnSharedDatabase(t, shop, env)
	shop.Get("/mockup?version=unknown").AssertNotFound()
	useRulesSocket(t, shop, admin)
	outgoing := mailtest.New(admin)
	staff := mailtest.New(shop)
	ctx := shop.Context()
	if _, err := checkout.SettingsTable.WhereEq("id", 1).Update(ctx, db.Values{"notification_recipients": db.NewJSON([]string{"staff@example.test"})}); err != nil {
		t.Fatal(err)
	}
	customer := createVerifiedCustomer(t, shop, "client@example.test", models.PrivateCustomer)
	browser := shop.NewBrowser().ActingAs(&customer)
	insert := func(cart int, lines []any) string {
		t.Helper()
		id, err := checkout.Orders.InsertGetID(ctx, db.Values{"customer_id": customer.ID, "cart_id": cart, "cart_revision": 1, "gross_cents": 100, "created_at": time.Now(), "display_status_id": catalogID(t, admin, "shop_order_statuses", "role", "awaiting"),
			"snapshot": db.NewJSON(map[string]any{"email": "client@example.test", "lines": lines})})
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("/admin/orders/%d", id)
	}
	neutral := insert(1, []any{map[string]any{"configuration_id": "neutral"}})
	order := insert(2, []any{map[string]any{}, map[string]any{"prints": []any{map[string]any{}}}})
	endpoint := order + "/mockup"
	admin.Get(endpoint + "/1").AssertRedirect("/admin/login")
	withRulesVersion(admin.NewBrowser()).ActingAs(new(admin.Create(factories.User))).PostJSON(endpoint, map[string]any{"action": "send"}).AssertForbidden()
	admin = withRulesVersion(admin).ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	asRole := func(name string) *laraveltest.Client {
		t.Helper()
		role := catalogID(t, admin, "admin_roles", "name", name)
		user := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
			user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &role
		}))
		return withRulesVersion(admin.NewBrowser()).ActingAs(&user)
	}
	designer := asRole("Grafico")
	designer.Get(order).AssertOK().AssertProp("adminPermissions", []string{"mockups.manage", "orders.read"})
	designer.PostJSON(order+"/events", map[string]any{"action": "payment"}).AssertForbidden()
	designer.PostJSON("/admin/orders/drafts", map[string]any{}).AssertForbidden()
	state := func(want string) { t.Helper(); admin.Get(order).AssertOK().AssertProp("mockup.state", want) }
	admin.Get(neutral).AssertProp("mockup.state", "none")
	state("to_prepare")
	production := catalogID(t, admin, "shop_order_statuses", "name_it", "In produzione")
	start := map[string]any{"status_id": production, "status_revision": 0, "commercial_revision": 0}
	designer.PutJSON(order+"/status/current", start).AssertForbidden()
	admin.PutJSON(order+"/status/current", start).AssertUnprocessable().AssertInvalid("status_id")
	start["override"] = true
	start["comment"] = "Urgente"
	admin.PutJSON(order+"/status/current", start).AssertUnprocessable()
	delete(start, "override")
	admin.PutJSON(neutral+"/status/current", start).AssertRedirect(neutral)
	admin.Get("/admin/orders?sort=created&dir=desc").AssertProp("orders.data.0.mockup_state", "to_prepare")
	data := func(version int) map[string]any {
		return map[string]any{"action": "send", "version": version, "revision": 0}
	}
	admin.PostJSON(endpoint, data(0)).AssertUnprocessable()
	form := url.Values{"action": {"upload"}, "version": {"0"}, "revision": {"0"}, "caption": {"Fronte"}}
	admin.WithHeader("Accept", "application/json").Upload(endpoint, form, webtest.File{Field: "file", Name: "fake.pdf", Content: []byte("not pdf")}).AssertUnprocessable()
	for _, broken := range []webtest.File{
		{Field: "file", Name: "troncato.pdf", Content: []byte("%PDF-1.7\n")},
		{Field: "file", Name: "troncato.png", Content: []byte("\x89PNG\r\n\x1a\n")},
	} {
		admin.WithHeader("Accept", "application/json").Upload(endpoint, form, broken).AssertUnprocessable().AssertInvalid("mockup")
	}
	form.Set("caption", "Testo\x00non valido")
	admin.WithHeader("Accept", "application/json").Upload(endpoint, form, webtest.FakeImage("file", "logo.png", 2, 2)).AssertUnprocessable().AssertInvalid("mockup")
	form.Set("caption", "Fronte")
	designer.Upload(endpoint, form, webtest.FakeImage("file", "logo.png", 2, 2)).AssertRedirect(order)
	file := fmt.Sprint(admin.Get(order).Prop[int64]("mockup.files.0.id"))
	admin.Get(endpoint + "/" + file).AssertOK()
	const roles = "/admin/settings/roles"
	admin.PostJSON(roles, map[string]any{"name": "Lettore ordini", "permissions": []string{"orders.read"}}).AssertRedirect(roles)
	reader := asRole("Lettore ordini")
	admin.PostJSON(roles, map[string]any{"name": "Approvatore", "permissions": []string{"mockups.approve"}}).AssertRedirect(roles)
	admin.PostJSON(roles, map[string]any{"name": "Editor ordini", "permissions": []string{"orders.write"}}).AssertRedirect(roles)
	approver := asRole("Approvatore")
	writer := asRole("Editor ordini")
	writer.PostJSON(endpoint, data(1)).AssertForbidden()
	for _, action := range []string{"upload", "send", "remove", "reopen"} {
		approver.PostJSON(endpoint, map[string]any{"action": action, "version": 1, "revision": 0}).AssertForbidden()
	}
	reader.Get("/admin/module-assets/product-configurator/" + services.From(admin.Context()).ConfiguratorViews().Digest + "/current").AssertOK()
	reader.Get(endpoint + "/" + file).AssertOK()
	reader.PostJSON(endpoint, data(1)).AssertForbidden()
	disabled := tests.AdminOnSharedDatabase(t, shop)
	useRulesSocket(t, disabled)
	disabled = withRulesVersion(disabled).ActingAs(new(disabled.Create(factories.User.State(factories.Admin))))
	disabled.PostJSON(endpoint, data(1)).AssertUnprocessable()
	admin.Get(order).AssertProp("mockup.version", 1).AssertProp("mockup.state", "to_prepare")
	admin.Get(neutral + "/mockup/" + file).AssertNotFound()
	admin.PostJSON(endpoint, data(0)).AssertUnprocessable()
	invite := func(version int) string {
		t.Helper()
		designer.PostJSON(endpoint, data(version)).AssertRedirect(order)
		sent := outgoing.Sent[mockups.Message]()
		if len(sent) == 0 {
			t.Fatal("invio mockup mancante")
		}
		last := sent[len(sent)-1]
		if !last.HasTo("client@example.test") {
			t.Fatal("destinatario errato")
		}
		return strings.TrimPrefix(last.Mailable.URL, "https://shop.example.test")
	}
	receipt := "/account/orders/" + strings.TrimPrefix(order, "/admin/orders/")
	preview := receipt + "/proof/" + file
	browser.Get(preview).AssertNotFound()
	link := invite(1)
	browser.Get("/account/orders?filter=proof").AssertProp("orders.total", 1).AssertProp("orderCounts.proof", 1)
	browser.Get(receipt).AssertOK().AssertProp("order.customer_proof", "awaiting_confirmation").AssertProp("proof.files.0.filename", "logo.png").AssertPropMissing("proof.history")
	browser.Get(preview+"?preview=1").AssertOK().AssertHeader("Content-Type", "image/png")
	stranger := createVerifiedCustomer(t, shop, "other@example.test", models.PrivateCustomer)
	shop.NewBrowser().ActingAs(&stranger).Get(preview).AssertNotFound()
	shop.NewBrowser().Get(strings.Replace(preview, "/account/orders/", "/checkout/receipt/", 1)).AssertNotFound()
	response := map[string]any{"version": 2, "revision": 0, "decision": "confirmed", "confirm": false}
	browser.PostJSON(receipt+"/proof", response).AssertUnprocessable().AssertInvalid("confirm")
	response["confirm"] = true
	state("awaiting_confirmation")
	shop.Get(link).AssertOK().AssertSee("logo.png").AssertSee("Fronte").
		AssertHeader("Cache-Control", "no-store").AssertHeader("Referrer-Policy", "no-referrer").AssertHeader("X-Frame-Options", "DENY")
	svc := services.From(shop.Context())
	original := svc.Configurator
	for _, test := range []struct {
		name    string
		result  p.Result
		status  int
		minimum int
	}{
		{"legacy", p.Result{Issue: &p.Issue{Field: "operation"}}, 200, 5},
		{"custom", p.Result{Mockup: &p.MockupPolicy{MinimumNotes: 20, MaximumNotes: 500}}, 200, 20},
		{"missing", p.Result{}, 503, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			engine, _ := rulesSocket(t, func(in p.Request) p.Result {
				if in.Operation != "mockup" {
					t.Errorf("unexpected operation %s", in.Operation)
				}
				result := test.result
				result.Version = p.Version
				return result
			})
			svc.Configurator = customization.External(engine)
			defer func() { svc.Configurator = original }()
			response := shop.Get(link).AssertStatus(test.status)
			if test.minimum > 0 {
				response.AssertSee(fmt.Sprintf(`minlength="%d"`, test.minimum))
			}
			if test.minimum == 20 {
				shop.Post(link, url.Values{"decision": {"revision"}, "notes": {"Prova breve"}}).AssertStatus(422)
			}
		})
	}
	download := strings.Replace(link, "/mockup?", "/mockup/files/"+file+"?", 1)
	shop.Get(download).AssertOK()
	const settings = "/admin/settings"
	initial := admin.Get(settings).AssertProp("current.mockup_enabled", true)
	toggle := func(enabled bool) {
		t.Helper()
		admin.Post(settings, url.Values{"_method": {"PUT"}, "section": {"storefront"}, "configurator_version": {initial.Prop[string]("configuratorViews.digest")}, "mockup_enabled": {fmt.Sprint(enabled)}}).AssertRedirect(settings + "?section=storefront")
		admin.Get(settings).AssertProp("current.mockup_enabled", enabled)
	}
	reader.PutJSON(settings+"/artwork", map[string]any{"mockup_enabled": false}).AssertForbidden()
	toggle(false)
	admin.Get(order).AssertOK().AssertProp("mockup", nil)
	admin.Get("/admin/orders?mockup=revision").AssertProp("mockupEnabled", false).AssertProp("orders.total", 2).AssertPropMissing("orders.data.0.mockup_state")
	admin.Get(endpoint + "/" + file).AssertNotFound()
	admin.PostJSON(endpoint, data(2)).AssertNotFound()
	shop.Get(link).AssertStatus(410)
	shop.Get(download).AssertNotFound()
	shop.Post(link, url.Values{"decision": {"confirmed"}}).AssertStatus(410)
	outgoing.AssertSentTimes[mockups.Message](1)
	staff.AssertNothingSent()
	paused := insert(3, []any{map[string]any{"prints": []any{map[string]any{}}}})
	admin.AssertDatabaseCount("order_mockups", 2)
	toggle(true)
	admin.Get(paused).AssertOK().AssertProp("mockup", nil)
	admin.Get("/admin/orders?mockup=none").AssertOK().AssertProp("orders.total", 2).
		AssertProp("orders.data.0.mockup_state", "none").AssertProp("orders.data.1.mockup_state", "none")
	state("awaiting_confirmation")
	shop.Get(download).AssertOK()
	pending := db.Table("order_mockups").WhereEq("state", "awaiting_confirmation")
	expires, err := pending.Value[time.Time](ctx, "expires_at")
	if err != nil {
		t.Fatal(err)
	}
	if delta := expires.Sub(shop.Now()); delta < 7*24*time.Hour-time.Minute || delta > 7*24*time.Hour+time.Minute {
		t.Fatalf("durata link inattesa: %v", delta)
	}
	if _, err := pending.Update(ctx, db.Values{"expires_at": shop.Now().Add(-time.Minute)}); err != nil {
		t.Fatal(err)
	}
	shop.Get(link).AssertStatus(410)
	shop.Get(download).AssertNotFound()
	shop.Post(link, url.Values{"decision": {"confirmed"}}).AssertStatus(410)
	if _, err := pending.Update(ctx, db.Values{"expires_at": expires}); err != nil {
		t.Fatal(err)
	}
	shop.Post(link, url.Values{"decision": {"revision"}, "notes": {"no"}}).AssertStatus(422)
	shop.Post(link, url.Values{"decision": {"revision"}, "notes": {"Spostare a destra"}}).AssertOK()
	state("revision")
	admin.Get("/admin/orders?mockup=revision").AssertProp("orders.total", 1).AssertProp("orders.data.0.mockup_state", "revision")
	admin.Get("/admin/orders?mockup=bad").AssertUnprocessable()
	admin.Get(order).AssertProp("mockup.notes", "Spostare a destra")
	confirm := url.Values{"decision": {"confirmed"}}
	shop.Post(link, confirm).AssertStatus(410)
	shop.Get(download).AssertNotFound()
	link = invite(3)
	next := invite(4)
	shop.Get(link).AssertStatus(410)
	browser.PostJSON(receipt+"/proof", response).AssertUnprocessable().AssertInvalid("decision")
	response["version"] = 5
	browser.PostJSON(receipt+"/proof", response).AssertRedirect(receipt)
	browser.Get(receipt).AssertProp("proof.files.0.version", 5).AssertProp("proof.files.1.version", 4).AssertProp("order.customer_proof", "confirmed")
	shop.Post(next, confirm).AssertStatus(410)
	state("confirmed")
	admin.PostJSON(endpoint, data(6)).AssertUnprocessable()
	staff.AssertSentTimes[mockups.Message](2)
	designer.PostJSON(endpoint, map[string]any{"action": "reopen", "version": 6, "revision": 0}).AssertRedirect(order)
	link = invite(7)
	designer.PostJSON(endpoint, map[string]any{"action": "remove", "file_id": file, "version": 8, "revision": 0}).AssertRedirect(order)
	shop.Get(link).AssertStatus(410)
	state("to_prepare")
	admin.PostJSON(endpoint, data(9)).AssertUnprocessable()
	manual := map[string]any{"action": "confirm", "confirm": true, "channel": "WhatsApp", "notes": "Approvata da Mario", "version": 9, "revision": 0}
	admin.PostJSON(endpoint, manual).AssertUnprocessable()
	form.Set("version", "9")
	admin.Upload(endpoint, form, webtest.FakeImage("file", "new.png", 2, 2)).AssertRedirect(order)
	form.Set("version", "10")
	admin.Upload(endpoint, form, webtest.File{Field: "file", Name: "retro.pdf", Content: []byte("%PDF-1.7\nRetro\n%%EOF\n")}).AssertRedirect(order)
	link = invite(11)
	shop.Get(link).AssertOK().AssertSee("new.png").AssertSee("retro.pdf")
	admin.PostJSON(endpoint, manual).AssertUnprocessable()
	manual["version"] = 12
	manual["channel"] = "non valido"
	admin.PostJSON(endpoint, manual).AssertUnprocessable()
	manual["channel"] = "WhatsApp"
	designer.PostJSON(endpoint, manual).AssertForbidden()
	writer.PostJSON(endpoint, manual).AssertForbidden()
	approver.PostJSON(endpoint, manual).AssertRedirect(order)
	state("confirmed")
	browser.Get(receipt).AssertProp("proof.events.0.it", "Bozza grafica disponibile").AssertPropMissing("proof.events.0.actor").AssertPropMissing("proof.events.0.message").AssertPropMissing("proof.notes")
	admin.PutJSON(order+"/status/current", start).AssertRedirect(order)
	admin.Get(order).AssertProp("order.fulfillment_status", "preparing").AssertProp("mockup.history.12.message", "Conferma manuale tramite WhatsApp · Approvata da Mario")
	shop.Get(link).AssertStatus(410)
	admin.PostJSON(endpoint, manual).AssertUnprocessable()
	if _, err := checkout.Orders.WhereEq("cart_id", 2).Update(ctx, db.Values{"status": "cancelled", "display_status_id": catalogID(t, admin, "shop_order_statuses", "role", "cancelled"), "status_revision": 2}); err != nil {
		t.Fatal(err)
	}
	shop.Post(link, confirm).AssertStatus(410)
	shop.Get(link).AssertStatus(410)
	admin.PostJSON(endpoint, data(12)).AssertNotFound()
	if _, err := checkout.Orders.WhereEq("cart_id", 2).Update(ctx, db.Values{"commercial_revision": 1, "status": "placed", "display_status_id": catalogID(t, admin, "shop_order_statuses", "role", "awaiting"), "status_revision": 3}); err != nil {
		t.Fatal(err)
	}
	shop.Post(link, confirm).AssertStatus(410)
	admin.Get(order).AssertProp("mockup.version", 0).AssertProp("mockup.revision", 1).AssertProp("mockup.files", []any{})
	waiting := insert(4, []any{map[string]any{"prints": []any{map[string]any{}}}})
	admin.PostJSON(waiting+"/events", map[string]any{"action": "preparation", "confirm": true, "request_key": "11111111111111111111111111111111", "tracking_revision": 0, "commercial_revision": 0, "status_revision": 0}).AssertRedirect(waiting)
	ship := map[string]any{"action": "shipment", "confirm": true, "tracking_carrier": "Corriere", "request_key": "22222222222222222222222222222222", "tracking_revision": 0, "commercial_revision": 0, "status_revision": 1}
	admin.PostJSON(waiting+"/events", ship).AssertUnprocessable().AssertJSONPath("errors.action.0", "Il mockup della revisione corrente deve essere confermato.")
	admin.PostJSON(neutral+"/events", ship).AssertRedirect(neutral)

	admin.Post(settings, url.Values{"_method": {"PUT"}, "section": {"checkout"}, "order_rules[revision]": {"0"}, "order_rules[allow_override]": {"true"}, "order_rules[mockup_shipping]": {"true"}}).AssertRedirect(settings + "?section=checkout")
	ship["override"] = true
	admin.PostJSON(waiting+"/events", ship).AssertUnprocessable()
	ship["reason"] = "Via libera del titolare"
	admin.PostJSON(waiting+"/events", ship).AssertRedirect(waiting)
	admin.AssertDatabaseHas("shop_order_events", db.Values{"note": "Deroga spedizione · Via libera del titolare"})

	browser.Get(preview).AssertNotFound()
	guestOrder := insert(5, []any{map[string]any{"prints": []any{map[string]any{}}}})
	const token = "guest-proof-receipt"
	if _, err := checkout.Orders.WhereEq("cart_id", 5).Update(ctx, db.Values{"customer_id": nil, "guest_token": token}); err != nil {
		t.Fatal(err)
	}
	endpoint = guestOrder + "/mockup"
	order = guestOrder
	form.Set("version", "0")
	admin.Upload(endpoint, form, webtest.FakeImage("file", "guest.png", 2, 2)).AssertRedirect(order)
	link = invite(1)
	guest := shop.NewBrowser().WithSession(map[string]any{"shop_guest_receipt": token})
	url := "/checkout/receipt/" + strings.TrimPrefix(guestOrder, "/admin/orders/")
	guest.Get(url).AssertOK().AssertProp("proof.files.0.filename", "guest.png")
	response = map[string]any{"version": 2, "revision": 0, "decision": "revision", "notes": "no"}
	guest.PostJSON(url+"/proof", response).AssertUnprocessable().AssertInvalid("notes")
	response["notes"] = "Ingrandire il logo"
	guest.PostJSON(url+"/proof", response).AssertRedirect(url)
	guest.Get(url).AssertProp("proof.notes", "Ingrandire il logo")
	shop.Post(link, confirm).AssertStatus(410)

	link = invite(3)
	for _, tc := range []struct{ locale, button string }{
		{"en", "I approve the mockup"},
		{"fr", "Je confirme la maquette"},
		{"de", "Entwurf freigeben"},
		{"es", "Confirmo la maqueta"},
		{"it", "Confermo il mockup"},
	} {
		if _, err := db.Exec(ctx, `UPDATE shop_orders SET snapshot=jsonb_set(snapshot,'{locale}',to_jsonb(?::text)) WHERE cart_id=5`, tc.locale); err != nil {
			t.Fatal(err)
		}
		shop.Get(link).AssertOK().AssertSee(tc.button).AssertSee(`lang="` + tc.locale + `"`)
	}
	shop.Post(link, confirm).AssertOK().AssertSee("Mockup confermato")
	guest.Get(url).AssertProp("order.customer_proof", "confirmed").AssertPropMissing("proof.notes")
	response["version"] = 4
	guest.PostJSON(url+"/proof", response).AssertUnprocessable().AssertInvalid("decision")
}

func TestMockupMailUsesOrderLanguage(t *testing.T) {
	shop := tests.New(t)
	for code, subject := range map[string]string{"fr": "Maquette de la commande A1", "de": "Entwurf zur Bestellung A1", "es": "Maqueta del pedido A1"} {
		message := (mockups.Message{Locale: code, Reference: "A1"}).Build(shop.Context())
		if message.Subject != subject {
			t.Errorf("%s: %q", code, message.Subject)
		}
	}
}
