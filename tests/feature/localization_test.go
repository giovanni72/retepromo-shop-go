package feature_test

import (
	"slices"
	"strings"
	"sync"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/laraveltest"

	"app/bootstrap"
	"app/database/factories"
	"app/support/adminlocale"
	"app/support/catalogimport"
	"app/support/shoplocale"
	"app/tests"
)

func TestLanguageIsolationAcrossAdminAndStorefront(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	for revision, policy := range []struct {
		primary          string
		italian, english bool
	}{
		{"it", true, true}, {"en", true, true}, {"en", false, true}, {"it", true, false},
	} {
		owner.PutJSON(presentationPath+"/languages", map[string]any{
			"primary": policy.primary, "italian": policy.italian, "english": policy.english, "revision": revision,
		}).AssertRedirect(presentationPath)
		for _, locale := range []string{"it", "en"} {
			guest := admin.NewBrowser()
			guest.PostJSON("/admin/language", map[string]string{"locale": locale, "target": "login"}).AssertRedirect("/admin/login")
			guest.Get("/admin/login").AssertProp("adminLocale", locale)
			shop.Get("/login").AssertProp("storeLocale", policy.primary).AssertHeader("Content-Language", policy.primary)
			guest.PostJSON("/admin/login", map[string]string{}).AssertUnprocessable().AssertJSONPath("errors.email.0", loginRequired(locale))
			shop.PostJSON("/login", map[string]string{}).AssertUnprocessable().AssertJSONPath("errors.email.0", loginRequired(policy.primary))
		}
	}
}

func loginRequired(locale string) string {
	if locale == "en" {
		return "Enter your email address."
	}
	return "Inserisci l’indirizzo email."
}

func TestWorkerLanguageContextsAreIndependent(t *testing.T) {
	shop := tests.New(t)
	options := bootstrap.QueueWorkerOptions()
	options.DB = db.From(shop.Context())
	worker := laraveltest.New(t, options, laraveltest.Env(map[string]string{"APP_ENV": "testing", "APP_LOCALE": "it", "APP_FALLBACK_LOCALE": "en"}))
	ctx := worker.Context()
	policy := shoplocale.Languages{Primary: "en", Italian: true, English: true}
	var wg sync.WaitGroup
	for _, path := range []string{"/it/login", "/login"} {
		wg.Go(func() {
			request := shoplocale.With(ctx, policy, path)
			admin := adminlocale.With(request, "unknown")
			expected := "Save changes"
			if path == "/it/login" {
				expected = "Salva modifiche"
			}
			if lang.Get(request, "Save changes") != expected || lang.Get(admin, "Save changes") != "Salva modifiche" || lang.Locale(ctx) != "it" {
				t.Errorf("unexpected locale for %s", path)
			}
		})
	}
	wg.Wait()
}

func TestActivationResendValidationLanguage(t *testing.T) {
	shop := tests.New(t)
	for _, item := range []struct{ path, missing, invalid string }{
		{"/register/confirmation", "Inserisci l’indirizzo email.", "Inserisci un indirizzo email valido."},
		{"/en/register/confirmation", "Enter your email address.", "Enter a valid email address."},
	} {
		shop.PostJSON(item.path, map[string]string{}).AssertUnprocessable().AssertJSONPath("errors.email.0", item.missing)
		shop.PostJSON(item.path, map[string]string{"email": "invalid"}).AssertUnprocessable().AssertJSONPath("errors.email.0", item.invalid)
	}
}

func TestSharedTranslationCatalog(t *testing.T) {
	ctx := tests.New(t).Context()
	for _, tc := range []struct{ locale, greeting, singular, plural, login string }{
		{"it", "Ciao, Ada!", "1 prodotto", "2 prodotti", "Accedi"},
		{"en", "Welcome, Ada!", "1 product", "2 products", "Sign in"},
		{"fr", "Bienvenue, Ada !", "1 produit", "2 produits", "Se connecter"},
		{"de", "Willkommen, Ada!", "1 Produkt", "2 Produkte", "Anmelden"},
		{"es", "¡Hola, Ada!", "1 producto", "2 productos", "Iniciar sesión"},
	} {
		localized := lang.WithLocale(ctx, tc.locale)
		if lang.Get(localized, "Welcome, :name!", "name", "Ada") != tc.greeting || lang.Get(localized, "Sign in") != tc.login {
			t.Errorf("wrong shared messages for %s", tc.locale)
		}
		for count, want := range map[int]string{1: tc.singular, 2: tc.plural} {
			if got := lang.Choice(localized, count, ":count product", ":count products"); got != want {
				t.Errorf("%s: got %q, want %q", tc.locale, got, want)
			}
		}
	}
}

func TestAdminLanguageValidationFollowsProfile(t *testing.T) {
	admin := tests.NewAdmin(t)
	user := admin.Create(factories.User.State(factories.Admin))
	owner := admin.NewBrowser()
	owner.Post("/admin/login", credentials(user.Email, "password")).AssertRedirect("/admin")
	invalid := map[string]any{"primary": "it", "revision": 0, "italian": false, "english": false}
	owner.PutJSON(presentationPath+"/languages", invalid).AssertUnprocessable().AssertJSONPath("errors.primary.0", "Abilita almeno una lingua.")
	owner.PutJSON(adminAccount+"/language", map[string]string{"locale": "en"}).AssertRedirect(adminAccount)
	owner.PutJSON(presentationPath+"/languages", invalid).AssertUnprocessable().AssertJSONPath("errors.primary.0", "Enable at least one language.")
}

func TestAdminPermissionAndImportMessagesFollowProfile(t *testing.T) {
	admin := tests.NewAdmin(t)
	user := admin.Create(factories.User.State(factories.Admin))
	owner := admin.NewBrowser()
	owner.Post("/admin/login", credentials(user.Email, "password")).AssertRedirect("/admin")
	for _, tc := range []struct{ locale, permissions, payload string }{
		{"it", "Scegli permessi disponibili.", "Prodotto 1: inserisci un source_id valido e univoco nella sorgente."},
		{"en", "Select available permissions.", "Product 1: enter a valid source_id that is unique within the source."},
		{"fr", "Sélectionnez des autorisations disponibles.", "Produit 1 : saisissez un source_id valide et unique dans la source."},
		{"de", "Wählen Sie verfügbare Berechtigungen aus.", "Produkt 1: Geben Sie eine gültige, innerhalb der Quelle eindeutige source_id ein."},
		{"es", "Selecciona permisos disponibles.", "Producto 1: introduce un source_id válido y único en la fuente."},
	} {
		t.Run(tc.locale, func(t *testing.T) {
			owner.PutJSON(adminAccount+"/language", map[string]string{"locale": tc.locale}).AssertRedirect(adminAccount)
			owner.PostJSON("/admin/settings/roles", map[string]any{"name": "Test", "permissions": []string{"unknown.write"}}).AssertUnprocessable().AssertJSONPath("errors.permissions.0", tc.permissions)
			owner.PostJSON(productsPath+"/import/preview", map[string]string{"source": "koala-demo", "payload": "[{}]"}).AssertUnprocessable().AssertJSONPath("errors.payload.0", tc.payload)
		})
	}
}

func TestAdminServerLabelsFollowProfile(t *testing.T) {
	admin := tests.NewAdmin(t)
	user := admin.Create(factories.User.State(factories.Admin))
	owner := admin.NewBrowser()
	owner.Post("/admin/login", credentials(user.Email, "password")).AssertRedirect("/admin")
	for _, tc := range []struct{ locale, area, template, check string }{
		{"it", "Gruppi clienti e ricarichi", "Riepilogo ordine", "Connessione riuscita."},
		{"en", "Customer groups and markups", "Order summary email", "Connection successful."},
		{"fr", "Groupes de clients et majorations", "Récapitulatif de commande", "Connexion réussie."},
		{"de", "Kundengruppen und Aufschläge", "Bestellübersicht", "Verbindung erfolgreich."},
		{"es", "Grupos de clientes y recargos", "Resumen del pedido", "Conexión correcta."},
	} {
		t.Run(tc.locale, func(t *testing.T) {
			owner.PutJSON(adminAccount+"/language", map[string]string{"locale": tc.locale}).AssertRedirect(adminAccount)
			owner.Get("/admin/settings/roles").AssertProp("areas.0.label", tc.area)
			owner.Get("/admin/settings/email").AssertProp("templates.0.label", tc.template)
			owner.Get("/admin/diagnostics").AssertProp("report.infrastructure.0.message", tc.check)
		})
	}
}

func TestSavedImportProblemsFollowReader(t *testing.T) {
	ctx := tests.New(t).Context()
	saved := "Immagini assenti o non valide nella sorgente Koala (2) · a.png · b.png La galleria è limitata alle prime 12 immagini."
	for locale, want := range map[string]string{
		"it": saved,
		"en": "Images missing or invalid in the Koala source (2) · a.png · b.png The gallery is limited to the first 12 images.",
		"fr": "Images absentes ou non valides dans la source Koala (2) · a.png · b.png La galerie est limitée aux 12 premières images.",
		"de": "Fehlende oder ungültige Bilder in der Koala-Quelle (2) · a.png · b.png Die Galerie ist auf die ersten 12 Bilder begrenzt.",
		"es": "Imágenes ausentes o no válidas en el origen Koala (2) · a.png · b.png La galería se limita a las 12 primeras imágenes.",
	} {
		if got := catalogimport.Problem(lang.WithLocale(ctx, locale), saved); got != want {
			t.Errorf("%s: %q", locale, got)
		}
	}
	if got := catalogimport.Problem(lang.WithLocale(ctx, "de"), "L’indirizzo della categoria Koala 11 è già usato nel catalogo."); !strings.Contains(got, "11") || strings.Contains(got, "indirizzo") {
		t.Errorf("indirizzo: %q", got)
	}
	if got := catalogimport.Problem(lang.WithLocale(ctx, "en"), "La categoria Koala 7 dipende dalla categoria mancante 9."); got != "Koala category 7 depends on missing category 9." {
		t.Errorf("categoria: %q", got)
	}
}

func TestAdminCatalogMessagesFollowProfile(t *testing.T) {
	admin := tests.NewAdmin(t)
	user := admin.Create(factories.User.State(factories.Admin))
	owner := admin.NewBrowser()
	owner.Post("/admin/login", credentials(user.Email, "password")).AssertRedirect("/admin")
	for _, tc := range []struct{ locale, slug string }{
		{"it", "Usa lettere minuscole, numeri e trattini."},
		{"en", "Use lowercase letters, numbers and hyphens."},
		{"fr", "Utilisez des lettres minuscules, des chiffres et des tirets."},
		{"de", "Verwenden Sie Kleinbuchstaben, Zahlen und Bindestriche."},
		{"es", "Usa letras minúsculas, números y guiones."},
	} {
		t.Run(tc.locale, func(t *testing.T) {
			owner.PutJSON(adminAccount+"/language", map[string]string{"locale": tc.locale}).AssertRedirect(adminAccount)
			product := catalogProductData("lingua-1", "LINGUA-1")
			product["slug"] = "Slug Non Valido"
			owner.PostJSON(productsPath, product).AssertUnprocessable().AssertJSONPath("errors.slug.0", tc.slug)
		})
	}
}

func TestMultilingualStoreAndAdminMatrix(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	user := admin.Create(factories.User.State(factories.Admin))
	owner := admin.NewBrowser()
	owner.Post("/admin/login", credentials(user.Email, "password")).AssertRedirect("/admin")
	for revision, policy := range []struct{ order, panel string }{
		{"it", "it"}, {"en", "it"}, {"it,en", "fr"}, {"fr,en", "en"}, {"de,it", "it"}, {"it,en,fr,de,es", "es"},
	} {
		codes := strings.Split(policy.order, ",")
		owner.PutJSON(presentationPath+"/languages", map[string]any{
			"order": policy.order, "primary": codes[0], "italian": slices.Contains(codes, "it"), "english": slices.Contains(codes, "en"), "revision": revision,
		}).AssertRedirect(presentationPath)
		owner.PutJSON(adminAccount+"/language", map[string]string{"locale": policy.panel}).AssertRedirect(adminAccount)
		for index, code := range codes {
			prefix := ""
			if index > 0 {
				prefix = "/" + code
			}
			for _, page := range []string{"/login", "/products", "/cart"} {
				shop.Get(prefix+page).AssertProp("storeLocale", code).AssertHeader("Content-Language", code)
			}
			owner.Get(adminAccount).AssertProp("adminLocale", policy.panel)
		}
	}
}
