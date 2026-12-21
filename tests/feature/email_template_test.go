package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/mails"
	"app/models"
	"app/support/media"
	"app/tests"
)

func TestEmailTemplatePreviewAndPersistence(t *testing.T) {
	admin := tests.NewAdmin(t, laraveltest.FakeDisk(media.Disk))
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const path = "/admin/settings/email"
	const edit = path + "/template"
	if _, err := db.Table("store_identity").WhereEq("id", 1).Update(admin.Context(), db.Values{"name": "Negozio Alfa", "contact_email": "alfa@example.test"}); err != nil {
		t.Fatal(err)
	}
	admin.Get(path+"?view=template").AssertProp("emailTemplate.design.width", 156).AssertSee("Negozio Alfa")
	logo := admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, nil, webtest.FakeImage("image", "shop-logo.png", 160, 40)).AssertStatus(201).JSON[media.File]().ID
	d := mails.DefaultDesign()
	d.Accent = "#007762"
	d.Legal = "Forma <script>test</script>"
	d.Instagram = "https://example.test/forma"
	form := map[string]any{"revision": 0, "design": &d, "logo_media_id": logo, "kind": "reset", "locale": "en"}
	draft := admin.PostJSON(edit+"/preview", form).AssertOK().JSON[map[string]string]()
	for _, v := range []string{"#007762", "Reset your account password", "Need help?", "alfa@example.test", "Forma &lt;script&gt;", "https://example.test/forma", "data:image/png;base64,"} {
		if !strings.Contains(draft["html"], v) {
			t.Errorf("anteprima senza %q", v)
		}
	}
	if strings.Contains(draft["html"], "ZgotmplZ") || strings.Contains(draft["html"], "cid:") || strings.Contains(draft["html"], "<script>") {
		t.Fatal("anteprima non valida")
	}
	admin.Get(path).AssertProp("emailTemplate.revision", 0)
	admin.PutJSON(edit, form).AssertRedirect(path + "?view=template")
	admin.PutJSON(edit, form).AssertUnprocessable()
	if used, err := media.Used(admin.Context(), logo); err != nil || !used {
		t.Fatal("logo non protetto", err)
	}
	saved := admin.Get(path+"?template=reset&locale=en").AssertProp("emailTemplate.revision", 1).Prop[string]("preview.html")
	if saved != draft["html"] {
		t.Fatal("Il modello salvato differisce dalla bozza")
	}
	layout, err := mails.LoadLayout(admin.Context())
	if err != nil {
		t.Fatal(err)
	}
	msg := (mails.CustomerPasswordReset{URL: "https://example.test/demo", English: true, Layout: layout}).Build()
	if len(msg.Inline) != 2 || !strings.Contains(msg.HTML, "cid:logo") || !strings.Contains(msg.Text, "alfa@example.test") {
		t.Fatal("logo o assistenza mancanti")
	}
	form["revision"] = 1
	const roles = "/admin/settings/roles"
	admin.PostJSON(roles, map[string]any{"name": "Solo email", "permissions": []string{"email.read", "email.write"}}).AssertRedirect(roles)
	roleID := catalogID(t, admin, "admin_roles", "name", "Solo email")
	user := admin.Create(factories.User.State(func(_ *factory.Faker, u *models.User) {
		u.IsAdmin, u.AdminActive, u.AdminRoleID = true, true, &roleID
	}))
	editor := admin.NewBrowser().ActingAs(&user)
	form["logo_media_id"] = nil
	editor.PutJSON(edit, form).AssertForbidden()
	form["logo_media_id"] = logo
	editor.PostJSON(edit+"/preview", form).AssertOK()
	d.Accent = "#ff6600"
	light := admin.PostJSON(edit+"/preview", form).AssertOK().JSON[map[string]string]()
	if !strings.Contains(light["html"], "background:#ff6600;color:#000000") || !strings.Contains(light["html"], "once.<br>If") {
		t.Fatal("contrasto o a capo del recupero password mancanti")
	}

	d.Privacy = "javascript:alert(1)"
	admin.PutJSON(edit, form).AssertUnprocessable()
	admin.PostJSON(edit+"/preview", form).AssertUnprocessable()
	d.Privacy = ""
	d.Accent = "red;background:url(test)"
	admin.PutJSON(edit, form).AssertUnprocessable()
	d.Accent = "#123456"
	form["logo_media_id"] = 999999
	admin.PutJSON(edit, form).AssertUnprocessable()
	form["logo_media_id"] = nil
	d.Art, d.Footer, d.Help, d.Social = false, false, false, false
	admin.PutJSON(edit, form).AssertRedirect(path + "?view=template")
	minimal := admin.Get(path + "?template=reset").Prop[string]("preview.html")
	for _, v := range []string{"data:image", "alfa@example.test", "Instagram", "Forma"} {
		if strings.Contains(minimal, v) {
			t.Errorf("elemento disattivato ancora visibile: %q", v)
		}
	}
}

func TestAllEmailPreviewsUseSameStoreLayout(t *testing.T) {
	admin := tests.NewAdmin(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const path = "/admin/settings/email"
	types := admin.Get(path).Prop[[]map[string]string]("templates")
	if len(types) < 17 {
		t.Fatal("mancano modelli per ordini o account")
	}
	design := mails.DefaultDesign()
	design.Name = "Stampa Alfa"
	design.Contact = "stampa@example.test"
	for _, kind := range types {
		for _, locale := range []string{"it", "en"} {
			body := map[string]any{"revision": 0, "kind": kind["kind"], "locale": locale, "design": design}
			preview := admin.PostJSON(path+"/template/preview", body).AssertOK().JSON[map[string]string]()
			html := preview["html"]
			if !strings.Contains(html, `<html lang="`+locale+`">`) || !strings.Contains(html, "Stampa Alfa") || !strings.Contains(html, "data:image/png;base64,") || strings.Contains(html, "ZgotmplZ") || strings.Contains(html, "cid:") || !strings.Contains(preview["text"], design.Contact) {
				t.Errorf("modello %s in %s incompleto", kind["kind"], locale)
			}
		}
	}
	admin.AssertDatabaseCount("shop_order_receipts", 0)
}
