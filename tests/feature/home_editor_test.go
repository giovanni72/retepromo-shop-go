package feature_test

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/database/migrations"
	"app/internal/shops"
	"app/models"
	"app/services"
	"app/support/homepage"
	"app/support/media"
	"app/tests"
)

const homeEditor = "/admin/content/home"
const homeVersions = homeEditor + "/versions"

func homeInput(revision int64, mode, title string) homepage.Input {
	return homepage.Input{Revision: &revision, Name: title, Mode: mode, Sections: homepage.Layout{{Kind: "columns", Tiles: []homepage.Tile{{Copy: homepage.Translation{"it": {Title: title, Alt: "Foto", Button: "Catalogo", Href: "/products"}, "en": {Title: "Welcome"}}}}}}}
}

func TestHomeEditorDraftVersionsAndSchedule(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin.Get(homeEditor).AssertRedirect("/admin/login")
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	admin.Get(homeEditor).AssertInertia("Admin/Content/HomeEditor").AssertProp("editor.revision", 0)
	draft := homeInput(0, "draft", "In lavorazione")
	admin.PostJSON(homeVersions, draft).AssertOK().AssertJSONPath("revision", 1)
	admin.Get(homeEditor).AssertProp("initial.sections.0.tiles.0.copy.it.title", "In lavorazione")
	shop.Get("/").AssertProp("customHome", false).AssertProp("showFeatured", true)
	admin.PostJSON(homeEditor+"/preview", map[string]any{"locale": "en", "sections": draft.Sections}).AssertOK().AssertJSONPath("0.tiles.0.copy.title", "Welcome")
	admin.PostJSON(homeVersions, draft).AssertUnprocessable()
	admin.PostJSON(homeVersions, homeInput(1, "published", "Pubblica")).AssertOK().AssertJSONPath("base", 2)
	shop.Get("/").AssertProp("customHome", true).AssertProp("sections.0.tiles.0.copy.title", "Pubblica").AssertPropMissing("sections.0.tiles.0.copy.en")
	shop.Get("/en").AssertProp("sections.0.tiles.0.copy.title", "Welcome").AssertProp("sections.0.tiles.0.copy.href", "/products")
	admin.GetJSON(homeVersions+"/1").AssertOK().AssertJSONPath("name", "In lavorazione")
	admin.DeleteJSON(homeVersions+"/2", map[string]any{"revision": 2}).AssertUnprocessable()
	campaign := homeInput(2, "scheduled", "Natale")
	now := date.Now(shop.Context())
	campaign.StartsAt = now.Add(time.Hour).Unix()
	campaign.EndsAt = now.Add(2 * time.Hour).Unix()
	admin.PostJSON(homeVersions, campaign).AssertOK()
	shop.Get("/").AssertProp("sections.0.tiles.0.copy.title", "Pubblica")
	*campaign.Revision = 3
	admin.PostJSON(homeVersions, campaign).AssertUnprocessable()
	shop.TravelTo(now.Add(90 * time.Minute))
	shop.Get("/").AssertProp("sections.0.tiles.0.copy.title", "Natale")
	shop.TravelTo(now.Add(3 * time.Hour))
	shop.Get("/").AssertProp("sections.0.tiles.0.copy.title", "Pubblica")
	admin.PostJSON(homeVersions, homeInput(3, "standard", "Standard")).AssertOK()
	shop.Get("/").AssertProp("customHome", false)
	admin.DeleteJSON(homeVersions+"/2", map[string]any{"revision": 4}).AssertOK()
	admin.GetJSON(homeVersions + "/2").AssertNotFound()
	admin.AssertDatabaseHas("operation_events", db.Values{"resource": "store_home_versions", "resource_key": "1", "administrator_id": owner.ID})
}

func TestHomeEditorAccessAndValidation(t *testing.T) {
	admin := tests.NewAdmin(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const roles = "/admin/settings/roles"
	admin.PostJSON(roles, map[string]any{"name": "Lettore pagine", "permissions": []string{"pages.read"}}).AssertRedirect(roles)
	id := catalogID(t, admin, "admin_roles", "name", "Lettore pagine")
	reader := admin.Create(factories.User.State(func(_ *factory.Faker, u *models.User) { u.IsAdmin, u.AdminActive, u.AdminRoleID = true, true, &id }))
	viewer := admin.NewBrowser().ActingAs(&reader)
	viewer.Get(homeEditor).AssertOK()
	viewer.Get("/admin/settings/translations/home?locale=en").AssertForbidden()
	viewer.PutJSON("/admin/settings/translations/home", map[string]any{}).AssertForbidden()
	item := homeInput(0, "published", "Home")
	viewer.PostJSON(homeVersions, item).AssertForbidden()
	viewer.DeleteJSON(homeVersions+"/1", map[string]any{"revision": 0}).AssertForbidden()
	item.Sections[0].Tiles[0].Image = 987654
	preview := map[string]any{"locale": "it", "sections": item.Sections}
	viewer.PostJSON(homeEditor+"/preview", preview).AssertOK().AssertJSONPath("0.tiles.0.image", "").AssertJSONPath("0.tiles.0.copy.title", "Home")
	invalid := admin.PostJSON(homeEditor+"/preview", preview).AssertUnprocessable().JSON[struct {
		Errors map[string][]string `json:"errors"`
	}]()
	if len(invalid.Errors["sections.0.tiles.0.image"]) == 0 {
		t.Fatal(invalid.Errors)
	}
	item.Sections[0].Tiles[0].Image = 0
	for _, url := range []string{"javascript:alert(1)", "//other.test", "https://user:pass@example.org"} {
		item.Sections[0].Tiles[0].Copy["fr"] = homepage.Copy{Href: url}
		admin.PostJSON(homeVersions, item).AssertUnprocessable()
	}
	item = homeInput(0, "template", "Home")
	admin.PostJSON(homeVersions, item).AssertForbidden()
	item.Mode = "published"
	item.Sections[0].Hidden = true
	admin.PostJSON(homeVersions, item).AssertUnprocessable()
	item.Sections = homepage.Layout{{Kind: "html"}}
	admin.PostJSON(homeVersions, item).AssertUnprocessable()
	item.Sections = homepage.Layout{{Kind: "divider", Layout: "space"}}
	admin.PostJSON(homeVersions, item).AssertUnprocessable()
	item.Sections = homepage.Layout{{Kind: "products", Source: "manual", Limit: 6, Columns: 3}}
	admin.PostJSON(homeVersions, item).AssertUnprocessable()
	admin.AssertDatabaseCount("store_home_versions", 0)
}

func TestHomeEditorQuoteDestination(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	quote := homepage.Translation{"it": {Button: "Richiedi un preventivo"}, "en": {Button: "Request a quote"}}
	item := homeInput(0, "draft", "Gadget promozionali")
	item.Sections = homepage.Layout{
		{Kind: "banners", Layout: "slider", Columns: 2},
		{Kind: "products", Source: "promotions", Columns: 4, Limit: 8},
		{Kind: "categories", Columns: 4, Limit: 8},
		{Kind: "products", Source: "new", Columns: 4, Limit: 4},
		{Kind: "columns", Tiles: []homepage.Tile{{Copy: quote}}},
	}
	admin.PostJSON(homeVersions, item).AssertOK()
	*item.Revision = 1
	assertIssue := func(field, message string) {
		t.Helper()
		result := admin.PostJSON(homeVersions, item).AssertUnprocessable().JSON[struct {
			Errors map[string][]string `json:"errors"`
		}]()
		if got := result.Errors[field]; len(got) != 1 || got[0] != message {
			t.Fatalf("expected %s %q, got %v", field, message, result.Errors)
		}
	}
	for _, mode := range []string{"published", "scheduled"} {
		item.Mode = mode
		assertIssue("sections.4.tiles.0.copy.it.href", "Sezione 5 · Colonna 1 · IT · Compila il campo Destinazione del pulsante «Richiedi un preventivo».")
	}
	shop.Get("/").AssertProp("customHome", false)
	item.Mode = "published"
	quote["it"] = homepage.Copy{Button: "Richiedi un preventivo", Href: "/products"}
	item.Sections[2].Copy = homepage.Translation{"it": {Button: "Esplora"}}
	assertIssue("sections.2.copy.it.href", "Sezione 3 · IT · Compila il campo Destinazione del pulsante «Esplora».")
	item.Sections[2].Copy = nil
	quote["en"] = homepage.Copy{Button: "Request a quote", Href: "javascript:alert(1)"}
	assertIssue("sections.4.tiles.0.copy.en.href", "Sezione 5 · Colonna 1 · EN · Destinazione non valida. Inserisci un percorso che inizi con / o un indirizzo HTTP o HTTPS completo.")
	quote["en"] = homepage.Copy{Button: "Request a quote"}
	admin.PostJSON(homeVersions, item).AssertOK().AssertJSONPath("revision", 2)
	shop.Get("/en").AssertProp("sections.0.tiles.0.copy.button", "Request a quote").AssertProp("sections.0.tiles.0.copy.href", "/products")
}

func TestHomeEditorMediaVisibility(t *testing.T) {
	shop := tests.New(t, laraveltest.FakeDisk(media.Disk))
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	ctx := shop.Context()
	id, err := media.Files.InsertGetID(ctx, db.Values{"folder_id": 1, "name": "copertina.png", "storage_key": "home-cover", "content_type": "image/png", "width": 900, "height": 480, "byte_size": 1, "created_at": date.Now(ctx)})
	if err != nil {
		t.Fatal(err)
	}
	if err = shop.Disk(media.Disk).Put(ctx, "home-cover/original", []byte("image")); err != nil {
		t.Fatal(err)
	}
	image := fmt.Sprintf("/catalog-media/%d/original", id)
	thumbnail := fmt.Sprintf("/catalog-media/%d/thumbnail", id)
	photos, err := media.Presentations(ctx, []string{thumbnail, image})
	if err != nil || photos[image].Width != 900 || photos[thumbnail].Width != 900 {
		t.Fatalf("image reused in multiple slots: %v, %v", photos, err)
	}
	link := fmt.Sprintf("/admin/media/files/%d", id)
	item := homeInput(0, "draft", "Copertina")
	item.Sections[0].Tiles[0].Image = id
	item.Mode = "published"
	item.Sections[0].Tiles[0].Copy["it"] = homepage.Copy{Title: "Copertina"}
	result := admin.PostJSON(homeVersions, item).AssertUnprocessable().JSON[struct {
		Errors map[string][]string `json:"errors"`
	}]()
	if len(result.Errors["sections.0.tiles.0.copy.it.alt"]) != 1 {
		t.Fatal(result.Errors)
	}
	item.Mode = "draft"
	item.Sections[0].Tiles[0].Copy["it"] = homepage.Copy{Title: "Copertina", Alt: "Foto"}
	admin.PostJSON(homeVersions, item).AssertOK()
	admin.Get(link).AssertJSONPath("uses.0.admin_url", homeEditor)
	admin.DeleteJSON(link, nil).AssertUnprocessable()
	shop.Get(image).AssertNotFound()
	admin.PostJSON(homeEditor+"/preview", map[string]any{"locale": "it", "sections": item.Sections}).AssertJSONPath("0.tiles.0.image", link+"/preview?original=1")
	*item.Revision = 1
	item.Mode = "published"
	item.Sections[0].End = date.Now(ctx).Add(time.Hour).Unix()
	admin.PostJSON(homeVersions, item).AssertOK()
	shop.Get("/").AssertProp("sections.0.tiles.0.image", image)
	shop.Get(image).AssertOK()
	shop.Travel(2 * time.Hour)
	shop.Get(image).AssertNotFound()
	shop.Get("/").AssertPropMissing("sections.0")
	*item.Revision = 2
	item.Sections[0].Hidden = true
	item.Sections[0].End = 0
	item.Sections = append(item.Sections, homeInput(0, "published", "Pubblica").Sections[0])
	admin.PostJSON(homeVersions, item).AssertOK()
	shop.Get(image).AssertNotFound()
	item.Mode = "scheduled"
	*item.Revision = 3
	item.Sections[0].Hidden = false
	item.StartsAt, item.EndsAt = date.Now(ctx).Add(time.Hour).Unix(), date.Now(ctx).Add(2*time.Hour).Unix()
	admin.PostJSON(homeVersions, item).AssertOK()
	shop.Get(image).AssertNotFound()
	shop.TravelTo(time.Unix(item.StartsAt, 0))
	shop.Get(image).AssertOK()
	shop.TravelTo(time.Unix(item.EndsAt, 0))
	shop.Get(image).AssertNotFound()
}

func TestHomeEditorPublicSelections(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	ctx := admin.Context()
	tax := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	cat, err := db.Table("catalog_categories").InsertGetID(ctx, db.Values{"name": "Tessile", "slug": "tessile", "active": true})
	if err != nil {
		t.Fatal(err)
	}
	brand, err := db.Table("catalog_brands").InsertGetID(ctx, db.Values{"name": "Forma", "slug": "forma", "active": true})
	if err != nil {
		t.Fatal(err)
	}
	for i, slug := range []string{"polo", "maglia", "riservato"} {
		data := catalogProductData(slug, fmt.Sprintf("C-%d", i))
		data["stock"], data["price"], data["category_ids"], data["brand_id"], data["tax_class_id"] = 12, "2,00", []int64{cat}, brand, tax
		if i < 2 {
			data["status"] = "published"
		}
		admin.WithoutRedirects().PostJSON(productsPath, data).AssertStatus(302)
	}
	admin.GetJSON(homeEditor+"/products?q=C-1").AssertOK().AssertJSONPath("0.slug", "maglia")
	admin.GetJSON(homeEditor + "/products?q=C-2").AssertOK().AssertJSONMissingPath("0")
	item := homeInput(0, "published", "Prodotti")
	item.Sections = homepage.Layout{
		{Kind: "products", Source: "manual", Products: []string{"polo", "riservato", "maglia"}, Limit: 3, Columns: 3},
		{Kind: "products", Source: "new", Categories: []string{"tessile"}, Brands: []string{"forma"}, Available: true, MaxPrice: 500, Limit: 1, Columns: 2},
		{Kind: "categories", Categories: []string{"tessile"}, Columns: 3, Limit: 6},
		{Kind: "brands", Brands: []string{"forma"}, Columns: 3, Limit: 6},
		{Kind: "banners", Layout: "slider", Columns: 1},
	}
	admin.PostJSON(homeVersions, item).AssertOK()
	shop.Get("/").AssertProp("sections.0.cards.0.slug", "polo").AssertProp("sections.0.cards.1.slug", "maglia").AssertPropMissing("sections.0.cards.2").
		AssertProp("sections.1.cards.0.slug", "maglia").AssertProp("sections.2.tiles.0.copy.href", "/catalog/tessile").AssertProp("sections.3.tiles.0.copy.href", "/brands/forma").AssertPropMissing("sections.4")
	group, err := db.Table("customer_groups").InsertGetID(ctx, db.Values{"name_it": "Ingrosso", "name_en": "Wholesale", "quantity_discounts_enabled": true})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Table("customer_group_quantity_tiers").Insert(ctx, db.Values{"group_id": group, "minimum_quantity": 4, "basis_points": 1000}); err != nil {
		t.Fatal(err)
	}
	customer := createVerifiedCustomer(t, shop, "homepage@example.test", models.PrivateCustomer)
	if _, err := db.Table("customers").WhereEq("id", customer.ID).Update(ctx, db.Values{"group_id": group}); err != nil {
		t.Fatal(err)
	}
	shop.NewBrowser().ActingAs(&customer).Get("/").AssertProp("sections.0.cards.1.tiers.0.quantity", 4).AssertProp("sections.1.cards.0.tiers.0.quantity", 4)
	shop.Get("/").AssertPropMissing("sections.0.cards.1.tiers.0")
	admin.PostJSON(homeEditor+"/preview", map[string]any{"locale": "it", "sections": item.Sections}).AssertOK().AssertJSONMissingPath("0.cards.1.tiers.0")
	if _, err := db.Table("catalog_brands").WhereEq("id", brand).Update(ctx, db.Values{"active": false}); err != nil {
		t.Fatal(err)
	}
	shop.Get("/").AssertProp("sections.0.kind", "categories").AssertPropMissing("sections.1")
}

func TestHomeEditorCentralModelsAreOptIn(t *testing.T) {
	central := tests.NewAdmin(t)
	if _, err := db.Exec(central.Context(), `CREATE TEMP TABLE store_home_editor (LIKE public.store_home_editor INCLUDING ALL) ON COMMIT DROP;
 INSERT INTO store_home_editor(id) VALUES(1);
 CREATE TEMP TABLE store_home_versions (LIKE public.store_home_versions INCLUDING ALL) ON COMMIT DROP`); err != nil {
		t.Fatal(err)
	}
	services.From(central.Context()).Network = &shops.Network{}
	central = central.ActingAs(new(central.Create(factories.User.State(factories.Admin))))
	central.PostJSON(homeVersions, homeInput(0, "draft", "Privato")).AssertOK()
	localImage := homeInput(1, "template", "Immagine locale")
	localImage.Sections[0].Tiles[0].Image = 123
	central.PostJSON(homeVersions, localImage).AssertUnprocessable()
	central.PostJSON(homeVersions, homeInput(1, "template", "Condiviso")).AssertOK()
	tenant := tests.NewAdmin(t)
	local := services.From(tenant.Context())
	local.Managed = true
	local.Central = &services.CentralCatalog{Context: func(context.Context) context.Context { return central.Context() }}
	bridge := local.CatalogHandler(func(context.Context) context.Context { return tenant.Context() })
	rec := httptest.NewRecorder()
	bridge.ServeHTTP(rec, httptest.NewRequest("POST", "/", strings.NewReader(`{"Action":"home_templates"}`)))
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "Privato") || !strings.Contains(rec.Body.String(), "Condiviso") {
		t.Fatal(rec.Code, rec.Body.String())
	}
	tenant = tenant.ActingAs(new(tenant.Create(factories.User.State(factories.Admin))))
	tenant.Get(homeEditor).AssertProp("templates.0.name", "Condiviso").AssertProp("editor.revision", 0)
	tenant.PostJSON(homeVersions, homeInput(0, "draft", "Modificato")).AssertOK()
	tenant.Get(homeEditor).AssertProp("templates.0.name", "Condiviso").AssertProp("initial.name", "Modificato")
}

func TestHomeEditorHiddenWorkAndCampaignWindows(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	item := homeInput(0, "published", "Pubblica")
	work := homepage.Translation{"it": {Button: "Incompleto", Href: "javascript:alert(1)"}}
	item.Sections = append(item.Sections, homepage.Section{Kind: "columns", Hidden: true, Tiles: []homepage.Tile{{Copy: work}}})
	admin.PostJSON(homeVersions, item).AssertUnprocessable()
	work["it"] = homepage.Copy{Button: "Incompleto"}
	admin.PostJSON(homeVersions, item).AssertOK()
	shop.Get("/").AssertProp("sections.0.tiles.0.copy.title", "Pubblica").AssertPropMissing("sections.1")
	item.Sections[1].Hidden = false
	*item.Revision = 1
	admin.PostJSON(homeVersions, item).AssertUnprocessable()

	now := date.Now(shop.Context()).Unix()
	item = homeInput(1, "published", "Scaduta")
	item.Sections[0].End = now
	admin.PostJSON(homeVersions, item).AssertUnprocessable()
	item.Mode, item.StartsAt, item.EndsAt = "scheduled", now, now+3600
	item.Sections[0].Start, item.Sections[0].End = item.EndsAt, 0
	admin.PostJSON(homeVersions, item).AssertUnprocessable()
	item.Sections[0].Start = now
	admin.PostJSON(homeVersions, item).AssertOK().AssertJSONPath("current", 2)
	shop.Get("/").AssertProp("sections.0.tiles.0.copy.title", "Scaduta")
	admin.PostJSON(homeVersions, homeInput(2, "standard", "Standard")).AssertOK().AssertJSONPath("current", 2)
	admin.DeleteJSON(homeVersions+"/2", map[string]any{"revision": 3}).AssertOK().AssertJSONPath("current", 3)
	shop.Get("/").AssertProp("customHome", false)
}

func TestHomeEditorLanguagesAndContent(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	item := homeInput(0, "published", "Domande")
	item.Sections = homepage.Layout{{Kind: "faq", Tiles: []homepage.Tile{{Copy: homepage.Translation{"it": {Title: "Dove?"}, "en": {Title: "Where?", Text: "Here."}}}}}}
	result := admin.PostJSON(homeVersions, item).AssertUnprocessable().JSON[struct {
		Errors map[string][]string `json:"errors"`
	}]()
	if msgs := result.Errors["sections.0.tiles.0.copy.it.text"]; len(msgs) != 1 || !strings.Contains(msgs[0], "Domanda 1") {
		t.Fatal(result.Errors)
	}
	if _, err := db.Table("store_identity").WhereEq("id", 1).Update(shop.Context(), db.Values{"primary_locale": "en", "english_enabled": true, "italian_enabled": false, "language_order": "en"}); err != nil {
		t.Fatal(err)
	}
	admin.PostJSON(homeVersions, item).AssertOK()
	shop.Get("/").AssertProp("sections.0.tiles.0.copy.text", "Here.")
	item = homeInput(1, "published", "Store")
	item.Sections[0].Tiles[0].Copy = homepage.Translation{"it": {Button: "Entra"}, "en": {Title: "Welcome"}}
	admin.PostJSON(homeVersions, item).AssertUnprocessable()
	item.Sections[0].Tiles[0].Copy["en"] = homepage.Copy{Title: "Welcome", Href: "/products"}
	admin.PostJSON(homeVersions, item).AssertOK()
	shop.Get("/").AssertProp("sections.0.tiles.0.copy.href", "/products")
	item = homeInput(2, "published", "Empty")
	item.Sections[0].Tiles[0].Copy = homepage.Translation{"en": {Title: "  "}}
	admin.PostJSON(homeVersions, item).AssertUnprocessable()
}

func TestHomeEditorCatalogPriceUsesAvailableVariants(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	admin.PostJSON("/admin/catalog/options", map[string]any{"name": "Taglia", "values": []string{"S", "M"}}).AssertRedirect("/admin/catalog/options")
	axis := catalogID(t, admin, "catalog_options", "name", "Taglia")
	small := catalogID(t, admin, "catalog_option_values", "name", "S")
	medium := catalogID(t, admin, "catalog_option_values", "name", "M")
	input := catalogProductData("felpa", "FELPA")
	input["status"] = "published"
	input["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	input["option_ids"] = []int64{axis}
	input["currency"], input["price_mode"] = "EUR", "inclusive"
	input["variants"] = []any{
		map[string]any{"sku": "felpa-s", "price": "14,50", "active": true, "stock": 10, "value_ids": []int64{small}},
		map[string]any{"sku": "felpa-m", "price": "1,00", "active": true, "stock": 0, "value_ids": []int64{medium}},
	}
	admin.WithoutRedirects().PostJSON(productsPath, input).AssertStatus(302)
	item := homeInput(0, "published", "Offerte")
	item.Sections = homepage.Layout{
		{Kind: "products", Source: "catalog", Limit: 6, Columns: 3, MaxPrice: 500},
		{Kind: "products", Source: "catalog", Limit: 6, Columns: 3, MaxPrice: 1450},
	}
	admin.PostJSON(homeVersions, item).AssertOK()
	shop.Get("/").AssertProp("sections.0.position", 1).AssertProp("sections.0.cards.0.slug", "felpa").AssertPropMissing("sections.1")
}

func TestHomeEditorEmptyColumnsAndLimits(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	item := homeInput(0, "published", "Regali")
	item.Sections[0].Tiles = append(item.Sections[0].Tiles, homepage.Tile{Copy: homepage.Translation{"it": {Href: "/products"}}})
	item.Sections[0].Layout = "wide-left"
	item.Sections = append(item.Sections, homepage.Section{Kind: "columns", Copy: homepage.Translation{"it": {Title: "Informazioni"}}, Tiles: []homepage.Tile{{}}})
	admin.PostJSON(homeVersions, item).AssertOK()
	shop.Get("/").AssertProp("sections.0.layout", "").AssertPropMissing("sections.0.tiles.1").AssertProp("sections.1.copy.title", "Informazioni")
	admin.GetJSON(homeVersions+"/1").AssertJSONPath("sections.0.layout", "wide-left").AssertJSONPath("sections.0.tiles.1.copy.it.href", "/products")
	*item.Revision = 1
	for range 5 {
		item.Sections = append(item.Sections, homepage.Section{Kind: "products", Source: "catalog", Columns: 4, Limit: 24})
	}
	admin.PostJSON(homeVersions, item).AssertUnprocessable()
	item.Sections[6].Hidden = true
	admin.PostJSON(homeVersions, item).AssertOK().AssertJSONPath("revision", 2)
	*item.Revision = 2
	for len(item.Sections) < 33 {
		item.Sections = append(item.Sections, homepage.Section{Kind: "divider", Layout: "space"})
	}
	admin.PostJSON(homeVersions, item).AssertUnprocessable()
	admin.Get(homeEditor).AssertProp("editor.revision", 2).AssertProp("editor.history.0.revision", 2).AssertProp("initial.name", "Regali")
}

func TestHomeEditorPersonalDraftsAndRecovery(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	first := admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	second := admin.NewBrowser().ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	first.PostJSON(homeVersions, homeInput(0, "draft", "Prima")).AssertOK()
	second.PostJSON(homeVersions, homeInput(0, "draft", "Seconda")).AssertOK()
	first.Get(homeEditor).AssertProp("initial.name", "Prima").AssertPropMissing("editor.history.1").AssertProp("editor.visible_revision", 1).AssertProp("editor.revision", 2)
	second.GetJSON(homeVersions + "/1").AssertNotFound()
	first.DeleteJSON(homeVersions+"/2", map[string]any{"revision": 2}).AssertNotFound()
	first.PostJSON(homeVersions, homeInput(1, "published", "Pubblica")).AssertOK()
	other := homeInput(2, "draft", "Recuperata")
	second.PostJSON(homeVersions, other).AssertUnprocessable()
	other.Fork = true
	second.PostJSON(homeVersions, other).AssertOK().AssertJSONPath("revision", 4)
	other.Mode = "published"
	second.PostJSON(homeVersions, other).AssertUnprocessable()
	second.Get(homeEditor).AssertProp("initial.name", "Recuperata")
	second.DeleteJSON(homeVersions+"/4", map[string]any{"revision": 4}).AssertOK()
	first.PostJSON(homeVersions, homeInput(3, "published", "Aggiornata")).AssertOK()
	shop.Get("/").AssertProp("sections.0.tiles.0.copy.title", "Aggiornata")
}

func TestHomeEditorReplaceLiveCampaignAtomically(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	now := date.Now(shop.Context()).Unix()
	admin.PostJSON(homeVersions, homeInput(0, "published", "Base")).AssertOK()
	live := homeInput(1, "scheduled", "Attiva")
	live.StartsAt, live.EndsAt = now-60, now+3600
	admin.PostJSON(homeVersions, live).AssertOK()
	next := homeInput(2, "scheduled", "Futura")
	next.StartsAt, next.EndsAt = live.EndsAt, now+7200
	admin.PostJSON(homeVersions, next).AssertOK()
	fix := homeInput(3, "scheduled", "Corretta")
	fix.Replace, fix.StartsAt, fix.EndsAt = 2, live.StartsAt, live.EndsAt+1
	admin.PostJSON(homeVersions, fix).AssertUnprocessable()
	shop.Get("/").AssertProp("sections.0.tiles.0.copy.title", "Attiva")
	fix.EndsAt = live.EndsAt
	admin.PostJSON(homeVersions, fix).AssertOK().AssertJSONPath("current", 4).AssertJSONPath("history.2.superseded", true)
	shop.Get("/").AssertProp("sections.0.tiles.0.copy.title", "Corretta")
	*fix.Revision = 4
	admin.PostJSON(homeVersions, fix).AssertUnprocessable()
	shop.TravelTo(time.Unix(live.EndsAt, 0))
	shop.Get("/").AssertProp("sections.0.tiles.0.copy.title", "Futura")
	shop.TravelTo(time.Unix(next.EndsAt, 0))
	shop.Get("/").AssertProp("sections.0.tiles.0.copy.title", "Base")
}

func TestHomeEditorStableSelectionsAndParentImages(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	ctx := shop.Context()
	create := func(table, slug string, parent int64) int64 {
		v := db.Values{"name": slug, "slug": slug, "active": true}
		if parent != 0 {
			v["parent_id"] = parent
		}
		id, err := db.Table(table).InsertGetID(ctx, v)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	parent := create("catalog_categories", "padre", 0)
	child := create("catalog_categories", "figlio", parent)
	brand := create("catalog_brands", "marchio", 0)
	input := catalogProductData("campione", "CAMP")
	input["status"], input["category_ids"], input["brand_id"], input["stock"] = "published", []int64{child}, brand, 22
	input["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	input["image_key"] = "/catalog/immagine.webp"
	admin.WithoutRedirects().PostJSON(productsPath, input).AssertStatus(302)
	id := catalogID(t, admin, "catalog_products", "slug", "campione")
	item := homeInput(0, "published", "Catalogo")
	item.Sections = homepage.Layout{
		{Kind: "products", Source: "manual", Products: []string{"campione"}, Limit: 3, Columns: 3},
		{Kind: "products", Source: "new", Categories: []string{"figlio"}, Brands: []string{"marchio"}, Limit: 3, Columns: 3},
		{Kind: "categories", Categories: []string{"padre"}, Limit: 3, Columns: 3},
		{Kind: "brands", Brands: []string{"marchio"}, Limit: 3, Columns: 3},
	}
	admin.PostJSON(homeVersions, item).AssertOK()
	for _, change := range []struct {
		table, slug string
		id          int64
	}{{"catalog_products", "aggiornato", id}, {"catalog_brands", "nuovo-marchio", brand}, {"catalog_categories", "nuovo-padre", parent}, {"catalog_categories", "nuovo-figlio", child}} {
		if _, err := db.Table(change.table).WhereEq("id", change.id).Update(ctx, db.Values{"slug": change.slug}); err != nil {
			t.Fatal(err)
		}
	}
	admin.PostJSON(homeEditor+"/preview", map[string]any{"locale": "it", "sections": item.Sections}).AssertOK().AssertJSONPath("0.cards.0.slug", "aggiornato")
	input["model"] = "ALTRO"
	admin.WithoutRedirects().PostJSON(productsPath, input).AssertStatus(302)
	admin.GetJSON(homeVersions+"/1").AssertJSONPath("sections.0.products.0", fmt.Sprintf("@%d", id))
	shop.Get("/").AssertProp("sections.0.cards.0.slug", "aggiornato").AssertProp("sections.1.cards.1.slug", "aggiornato").
		AssertProp("sections.2.tiles.0.copy.href", "/catalog/nuovo-padre").AssertProp("sections.2.tiles.0.image", "/catalog/immagine.webp").
		AssertProp("sections.3.tiles.0.copy.href", "/brands/nuovo-marchio")
}

func TestHomeEditorNewLanguagesAndTranslationCentre(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const path = "/admin/settings/translations/home"
	admin.PutJSON(presentationPath+"/languages", map[string]any{"primary": "en", "english": true, "italian": false, "order": "en", "revision": 0}).AssertRedirect(presentationPath)
	item := homeInput(0, "published", "En")
	item.Sections[0].Tiles[0].Copy = homepage.Translation{"en": {Title: "Only English"}}
	admin.PostJSON(homeVersions, item).AssertOK()
	admin.PutJSON(presentationPath+"/languages", map[string]any{"primary": "en", "english": true, "italian": true, "order": "en,it,fr", "revision": 1}).AssertRedirect(presentationPath)
	shop.Get("/it").AssertProp("sections.0.tiles.0.copy.title", "Only English")
	shop.Get("/fr").AssertProp("sections.0.tiles.0.copy.title", "Only English")
	admin.Get(path+"?locale=fr").AssertInertia("Admin/Settings/HomeTranslations").AssertProp("rows.1.source.title", "Only English")
	body := map[string]any{"locale": "fr", "version": 1, "revision": 1, "texts": []homepage.Copy{{}, {Title: "Français", Button: "Voir", Href: "/products"}}}
	admin.WithoutRedirects().PutJSON(path, body).AssertStatus(302)
	shop.Get("/fr").AssertProp("sections.0.tiles.0.copy.title", "Français")
	admin.PutJSON(path, body).AssertUnprocessable()
	admin.PutJSON(presentationPath+"/languages", map[string]any{"primary": "it", "english": true, "italian": true, "order": "it,en,fr", "revision": 2}).AssertRedirect(presentationPath)
	shop.Get("/").AssertProp("sections.0.tiles.0.copy.title", "Only English")
	admin.PostJSON(homeEditor+"/preview", map[string]any{"locale": "it", "sections": admin.GetJSON(homeVersions + "/2").JSON[homepage.Template]().Sections}).AssertOK().AssertJSONPath("0.tiles.0.copy.title", "Only English")
}

func TestHomeEditorPartialLinksStayInDraft(t *testing.T) {
	admin := tests.NewAdmin(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	item := homeInput(0, "draft", "Bozza")
	for i, link := range []string{"senza-percorso", "https://"} {
		item.Sections[0].Tiles[0].Copy["it"] = homepage.Copy{Title: "Lavoro", Button: "Apri", Href: link}
		*item.Revision = int64(i)
		admin.PostJSON(homeEditor+"/preview", map[string]any{"locale": "it", "sections": item.Sections}).AssertOK().AssertJSONPath("0.tiles.0.copy.title", "Lavoro").AssertJSONPath("0.tiles.0.copy.href", "")
		item.Mode = "published"
		admin.PostJSON(homeVersions, item).AssertUnprocessable()
		item.Mode = "draft"
		admin.PostJSON(homeVersions, item).AssertOK()
	}
	admin.GetJSON(homeVersions+"/2").AssertJSONPath("sections.0.tiles.0.copy.it.href", "https://")
	*item.Revision = 2
	item.Sections[0].Tiles[0].Copy["it"] = homepage.Copy{Href: "javascript:alert(1)"}
	admin.PostJSON(homeVersions, item).AssertUnprocessable()
}

func TestHomeEditorPaginationAndPruning(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	ctx := shop.Context()
	id, err := media.Files.InsertGetID(ctx, db.Values{"folder_id": 1, "name": "vecchia.png", "storage_key": "home-old", "content_type": "image/png", "width": 900, "height": 480, "byte_size": 1, "created_at": date.Now(ctx)})
	if err != nil {
		t.Fatal(err)
	}
	old := homeInput(0, "draft", "Vecchia")
	old.Sections[0].Tiles[0].Image = id
	admin.PostJSON(homeVersions, old).AssertOK()
	admin.PostJSON(homeVersions, homeInput(1, "published", "Base")).AssertOK()
	live := homeInput(2, "scheduled", "Attiva")
	now := date.Now(ctx).Unix()
	live.StartsAt, live.EndsAt = now-60, now+3600
	admin.PostJSON(homeVersions, live).AssertOK()
	for i := int64(3); i < 25; i++ {
		admin.PostJSON(homeVersions, homeInput(i, "draft", fmt.Sprint(i))).AssertOK()
	}
	admin.GetJSON(homeVersions+"?page=0").AssertJSONPath("more", true).AssertJSONPath("history.19.revision", 6).AssertJSONMissingPath("history.20").AssertJSONPath("prunable", 3)
	admin.GetJSON(homeVersions+"?page=1").AssertJSONPath("more", false).AssertJSONPath("history.4.revision", 1)
	admin.DeleteJSON(homeEditor+"/archive", map[string]any{"revision": 25}).AssertOK().AssertJSONPath("prunable", 0).AssertJSONPath("current", 3).AssertJSONPath("base", 2)
	admin.GetJSON(homeVersions + "/1").AssertNotFound()
	admin.AssertDatabaseMissing("store_home_media", db.Values{"media_id": id})
	admin.GetJSON(homeVersions + "/6").AssertOK()
}

func TestHomeEditorUpgradeLegacyVersions(t *testing.T) {
	ctx := tests.New(t).Context()
	err := db.Transaction(ctx, func(ctx context.Context) error {
		_, err := db.Exec(ctx, `CREATE TEMP TABLE store_home_editor(id int PRIMARY KEY,revision bigint) ON COMMIT DROP;
 CREATE TEMP TABLE store_home_versions(revision bigint PRIMARY KEY, mode text, sections jsonb, starts_at bigint, ends_at bigint) ON COMMIT DROP;
 CREATE TEMP TABLE store_slug_history(kind text,slug text,target bigint) ON COMMIT DROP;
 CREATE TEMP TABLE catalog_products(id bigint,slug text) ON COMMIT DROP;
 CREATE TEMP TABLE catalog_categories(id bigint,slug text) ON COMMIT DROP;
 CREATE TEMP TABLE catalog_brands(id bigint,slug text) ON COMMIT DROP;
 INSERT INTO store_home_editor VALUES(1,3);
 INSERT INTO catalog_products VALUES(32,'nuovo');
 INSERT INTO catalog_categories VALUES(33,'idee');
 INSERT INTO catalog_brands VALUES(34,'rete');
 INSERT INTO store_slug_history VALUES('products','vecchio',32);
 INSERT INTO store_home_versions(revision,mode,sections) VALUES(1,'published','[{"kind":"products","products":["vecchio","mancante","nuovo"],"categories":null,"brands":[]},{"kind":"columns","tiles":[{"copy":{"en":{"title":"English"}}}]},{"kind":"products","categories":["idee"],"brands":["rete"]}]'),
 (2,'template','[{"kind":"categories","categories":["idee"]}]'),(3,'standard','[]');`)
		if err != nil {
			return err
		}
		for _, migration := range migrations.All {
			if migration.Name == "2026_12_30_000179_home_revisions" {
				if err := migration.Run(ctx); err != nil {
					return err
				}
			}
		}
		row, err := db.SelectOne[struct{ Actual string }](ctx, `SELECT concat(public_revision, '/',v.sections->0->'products','/',v.sections->1->>'fallback','/',v.sections->2->'categories'->>0,'/',v.sections->2->'brands'->>0,'/',t.sections->0->'categories'->>0) AS actual
 FROM store_home_editor JOIN store_home_versions v ON v.revision=1 JOIN store_home_versions t ON t.revision=2`)
		if err == nil && row.Actual != `3/["@32", "!mancante"]/en/@33/@34/idee` {
			return fmt.Errorf("unexpected migration result: %s", row.Actual)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
