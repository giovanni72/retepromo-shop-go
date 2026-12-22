package feature_test

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"regexp"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/lang"
	"go.laravel.com/laraveltest"
	"go.laravel.com/storage"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/mails"
	"app/models"
	"app/support/media"
	"app/tests"
)

// Compare layout markers independently of HTML wrapping and inline CSS spacing.
func emailLayoutMarkup(html string) string {
	html = strings.Join(strings.Fields(html), " ")
	html = strings.ReplaceAll(html, " />", ">")
	spacing := strings.NewReplacer(": ", ":", "; ", ";", " !important", "!important", `style=" `, `style="`)
	return regexp.MustCompile(`style="[^"]*"`).ReplaceAllStringFunc(html, spacing.Replace)
}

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
	d.OuterBackground = "#edf1f7"
	d.Legal = "Forma <script>test</script>"
	d.Instagram = "https://example.test/forma"
	form := map[string]any{"revision": 0, "design": &d, "logo_media_id": logo, "kind": "reset", "locale": "en"}
	draft := admin.PostJSON(edit+"/preview", form).AssertOK().JSON[map[string]string]()
	desktop := "@media only screen and (min-width:744px){"
	_, rules, ok := strings.Cut(draft["html"], desktop)
	end := regexp.MustCompile(`(?m)^\s*}`).FindStringIndex(rules)
	if !ok || end == nil {
		t.Fatal("media query desktop mancante o incompleta")
	}
	rules = rules[:end[0]]
	if !strings.Contains(rules, "background-color:#edf1f7!important") || strings.Count(draft["html"], "#edf1f7") != 1 {
		t.Fatal("lo sfondo esterno deve essere applicato solo su desktop")
	}
	if !strings.Contains(rules, ".art{width:174px!important}") || !strings.Contains(draft["html"], ".art{width:88px!important}") {
		t.Fatal("larghezza illustrazione desktop o mobile mancante")
	}
	if draft["logo_width"] != "160" {
		t.Fatal("logo piccolo ingrandito o assente")
	}
	markup := emailLayoutMarkup(draft["html"])
	for _, v := range []string{`class="canvas" bgcolor="#ffffff"`, `class="pad hero" bgcolor="#ebf4f2"`, `class="pad" bgcolor="#ffffff"`, "#007762", "Reset your account password", "Need help?", "alfa@example.test", "Forma &lt;script&gt;", "https://example.test/forma", "data:image/png;base64,"} {
		if !strings.Contains(markup, v) {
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
	msg := (mails.CustomerPasswordReset{URL: "https://example.test/demo", English: true, Layout: layout}).Build(admin.Context())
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
	if !strings.Contains(light["html"], "background:#ff6600;color:#000000") || !strings.Contains(emailLayoutMarkup(light["html"]), "once.<br>If") {
		t.Fatal("contrasto o a capo del recupero password mancanti")
	}

	d.OuterBackground = "red;background:url(test)"
	admin.PutJSON(edit, form).AssertUnprocessable()
	admin.PostJSON(edit+"/preview", form).AssertUnprocessable()
	d.OuterBackground = ""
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
		for _, locale := range []string{"it", "en", "fr", "de", "es"} {
			body := map[string]any{"revision": 0, "kind": kind["kind"], "locale": locale, "design": design}
			preview := admin.PostJSON(path+"/template/preview", body).AssertOK().JSON[map[string]string]()
			html := emailLayoutMarkup(preview["html"])
			for _, marker := range []string{`max-width:720px;`, `<meta name="color-scheme" content="light">`, `color-scheme:only light`, `<body bgcolor="#ffffff"`, `background-color:#ffffff!important`, `class="outer" bgcolor="#ffffff" style="background-color:#ffffff;padding:0"`, `border-radius:0;overflow:hidden`, `@media only screen and (min-width:744px)`} {
				if !strings.Contains(html, marker) {
					t.Errorf("tema chiaro assente in %s (%s): %s", kind["kind"], locale, marker)
				}
			}
			if !strings.Contains(html, `<html lang="`+locale+`">`) || !strings.Contains(html, "Stampa Alfa") || !strings.Contains(html, "data:image/png;base64,") || strings.Contains(html, "ZgotmplZ") || strings.Contains(html, "cid:") || !strings.Contains(preview["text"], design.Contact) {
				t.Errorf("modello %s in %s incompleto", kind["kind"], locale)
			}
		}
	}
	admin.AssertDatabaseCount("shop_order_receipts", 0)
}

func TestEmailTemplateIgnoresLegacyDarkBackground(t *testing.T) {
	admin := tests.NewAdmin(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	legacy := map[string]any{"name": "Stampa Beta", "accent": "#007762", "canvas": "#131927", "width": 150, "align": "center", "footer": true}
	if _, err := mails.Templates.WhereEq("id", 1).Update(admin.Context(), db.Values{"revision": 1, "design": db.NewJSON(legacy)}); err != nil {
		t.Fatal(err)
	}
	page := admin.Get("/admin/settings/email?view=template").AssertPropMissing("emailTemplate.design.canvas").AssertProp("emailTemplate.design.outer_background", "#ffffff").AssertProp("emailTemplate.design.art_style", "classic").AssertProp("emailTemplate.design.art", false)
	html := page.Prop[string]("preview.html")
	if strings.Contains(html, "#131927") || !strings.Contains(html, "background:#007762") || !strings.Contains(html, "Stampa Beta") || !strings.Contains(html, `<body bgcolor="#ffffff"`) {
		t.Fatal("lo sfondo salvato deve essere ignorato mantenendo marchio e pulsanti")
	}
}

func TestEmailIllustrationStyles(t *testing.T) {
	admin := tests.NewAdmin(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const path = "/admin/settings/email"
	const edit = path + "/template"
	admin.Get(path).AssertProp("emailTemplate.design.art_style", "classic")
	design := mails.DefaultDesign()
	design.Accent = "#007762"
	form := map[string]any{"revision": 0, "design": &design, "kind": "reset", "locale": "it"}
	design.ArtStyle = "unknown"
	admin.PutJSON(edit, form).AssertUnprocessable()
	admin.PostJSON(edit+"/preview", form).AssertUnprocessable()
	seen := map[string]bool{}
	for revision, style := range []string{"classic", "line", "stationery", "seal"} {
		design.ArtStyle = style
		form["revision"] = revision
		admin.PutJSON(edit, form).AssertRedirect(path + "?view=template")
		admin.Get(path).AssertProp("emailTemplate.design.art_style", style)
		layout, err := mails.LoadLayout(admin.Context())
		if err != nil {
			t.Fatal(err)
		}
		for _, kind := range []string{"reset", "receipt"} {
			msg := (mails.CustomerPasswordReset{Layout: layout}).Build(admin.Context())
			if kind == "receipt" {
				msg = (mails.OrderReceipt{Layout: layout}).Build(admin.Context())
			}
			art, ok := msg.Inline["illustration"]
			if !ok {
				t.Fatalf("illustrazione assente %s %s", style, kind)
			}
			data, err := art.Read(admin.Context())
			if err != nil {
				t.Fatal(err)
			}
			encoded := base64.StdEncoding.EncodeToString(data)
			form["kind"] = kind
			html := admin.PostJSON(edit+"/preview", form).AssertOK().JSON[map[string]string]()["html"]
			if len(data) == 0 || seen[encoded] || !strings.Contains(html, encoded) {
				t.Fatalf("illustrazione duplicata o diversa dalla bozza %s %s", style, kind)
			}
			seen[encoded] = true
		}
	}
}

func TestEmailLogoUsesOriginalForHighDensityDisplays(t *testing.T) {
	admin := tests.NewAdmin(t, laraveltest.FakeDisk(media.Disk))
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	logo := admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, nil, webtest.FakeImage("image", "wide-logo.png", 1250, 316)).AssertStatus(201).JSON[media.File]().ID
	if _, err := db.Table("store_identity").WhereEq("id", 1).Update(admin.Context(), db.Values{"logo_media_id": logo}); err != nil {
		t.Fatal(err)
	}
	design := mails.DefaultDesign()
	design.Width = 240
	const path = "/admin/settings/email"
	admin.PutJSON(path+"/template", map[string]any{"revision": 0, "design": design}).AssertRedirect(path + "?view=template")
	preview := admin.Get(path).AssertProp("preview.logo_width", "720").Prop[string]("preview.html")
	if !strings.Contains(emailLayoutMarkup(preview), `width:44px!important;max-width:44px!important;height:auto!important`) {
		t.Fatal("larghezza della miniatura prodotto non vincolata")
	}
	layout, err := mails.LoadLayout(admin.Context())
	if err != nil {
		t.Fatal(err)
	}
	msg := (mails.OrderReceipt{Layout: layout}).Build(admin.Context())
	data, err := msg.Inline["logo"].Read(admin.Context())
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != 720 || cfg.Height != 182 || !strings.Contains(emailLayoutMarkup(msg.HTML), `src="cid:logo" width="240" style="width:240px!important;max-width:100%!important;height:auto!important`) || !strings.Contains(preview, base64.StdEncoding.EncodeToString(data)) {
		t.Fatalf("logo email inatteso %dx%d: %v", cfg.Width, cfg.Height, err)
	}

	file, err := media.Files.Find[media.File](admin.Context(), logo)
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.Use(media.Disk).Delete(admin.Context(), file.Original()); err != nil {
		t.Fatal(err)
	}
	admin.Get(path).AssertProp("preview.logo_width", "320")
}

func TestMailUsesRecipientLanguageAcrossJobs(t *testing.T) {
	client := tests.NewAdmin(t)
	ctx := lang.WithLocale(client.Context(), "en")
	for _, tc := range []struct {
		locale, title string
	}{
		{"", "Attiva il tuo account"},
		{"en", "Activate your account"},
		{"it", "Attiva il tuo account"},
		{"unsupported", "Attiva il tuo account"},
	} {
		message := (mails.CustomerActivation{Locale: tc.locale}).Build(ctx)
		if message.Subject != tc.title {
			t.Fatalf("%q -> %q", tc.locale, message.Subject)
		}
	}
	reset := (mails.CustomerPasswordReset{}).Build(ctx)
	if reset.Subject != "Reimposta la password del tuo account" {
		t.Fatal(reset.Subject)
	}
}
