package setup

import (
	"errors"
	"net/http"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/handlers/authforms"
	"app/services"
	"app/support/adminaccess"
	"app/support/adminsetup"
	"app/support/catalog"
	"app/support/media"
	"app/support/shoplocale"
	"app/support/storecontent"
)

type form struct {
	adminsetup.Owner
	StoreName            string `json:"store_name"`
	Token                string `json:"token"`
	PasswordConfirmation string `json:"password_confirmation"`
	Primary              string `json:"primary"`
	Italian              bool   `json:"italian"`
	English              bool   `json:"english"`
	Demo                 bool   `json:"demo"`
}

func (f *form) Rules(r *web.Request) (validation.Rules, error) {
	label := func(it, en string) string { return adminaccess.Text(r, it, en) }
	email := rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255))
	if services.From(r).Managed {
		email = rule.Field(&f.Email, rule.Email, rule.Max(255))
	}
	return validation.For(f,
		rule.Field(&f.StoreName, rule.Required, rule.Max(80)).Label(label("Nome del negozio", "Store name")),
		rule.Field(&f.Token, rule.Required, rule.Min(adminsetup.CodeLength), rule.Max(adminsetup.CodeLength)).Label(label("Codice di configurazione", "Setup code")),
		rule.Field(&f.Name, rule.Required, rule.Max(255)).Label(label("Nome del proprietario", "Owner name")),
		email.Label("Email"),
		rule.Field(&f.Password, rule.Required, rule.Min(12), hash.Password).Label("Password"),
		rule.Field(&f.PasswordConfirmation, rule.Required, rule.Same(&f.Password)).Label(label("Conferma password", "Confirm password")),
		rule.Field(&f.Primary, rule.Required, rule.In("it", "en")).Label(label("Lingua principale", "Primary language")),
	), nil
}

func Create(r *web.Request) *web.Response {
	available, err := adminsetup.Available(r)
	if err != nil {
		return web.Fail(err)
	}
	if !available {
		return web.RedirectRoute("login")
	}
	store, err := storecontent.IdentityTable.Find[storecontent.Identity](db.Writer(r), 1)
	if err != nil {
		return web.Fail(err)
	}
	demo, err := adminsetup.DemoAvailable(r)
	if err != nil {
		return web.Fail(err)
	}
	props := inertia.Props{"storeName": store.Name, "languages": store.Languages, "canInstallDemo": demo,
		"ownerName": authforms.OldText(r, "name"), "ownerEmail": authforms.OldText(r, "email")}
	if svc := services.From(r); svc.Managed {
		props["storeName"] = svc.StoreName
		props["ownerEmail"] = ""
		props["fixedOwner"] = true
	}
	if _, submitted := r.Session().OldInput("store_name"); submitted {
		props["storeName"] = authforms.OldText(r, "store_name")
		props["languages"] = shoplocale.Languages{Primary: authforms.OldText(r, "primary"), Italian: oldChecked(r, "italian"), English: oldChecked(r, "english")}
		props["installDemo"] = demo && oldChecked(r, "demo")
	}
	return authforms.Page(r, "Admin/Setup", props)
}

func oldChecked(r *web.Request, name string) bool {
	value, _ := r.Session().OldInput(name)
	return value == true || value == "true" || value == "on"
}

func Store(r *web.Request) *web.Response {
	available, err := adminsetup.Available(r)
	if err != nil {
		return web.Fail(err)
	}
	if !available {
		return web.Abort(http.StatusConflict)
	}
	input, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}
	languages := shoplocale.Languages{Primary: input.Primary, Italian: input.Italian, English: input.English}
	if !languages.Enabled(languages.Primary) {
		return web.Invalid("primary", adminaccess.Text(r, "Scegli una lingua principale tra quelle abilitate.", "Choose one of the enabled languages as the primary language."))
	}

	if svc := services.From(r); svc.Managed {
		if svc.OwnerEmail == "" || (input.Email != "" && !strings.EqualFold(input.Email, svc.OwnerEmail)) {
			return web.Invalid("token", adminaccess.Text(r, "Il codice di configurazione non è valido.", "The setup code is invalid."))
		}
		input.Owner.Email = svc.OwnerEmail
	}
	input.Owner.Locale = adminaccess.Locale(r)
	err = adminsetup.Complete(r, input.Token, adminsetup.Installation{
		Managed: services.From(r).Managed, Owner: input.Owner, StoreName: input.StoreName, Languages: languages, Demo: input.Demo,
	})
	switch {
	case errors.Is(err, adminsetup.ErrClosed):
		return web.Abort(http.StatusConflict)
	case errors.Is(err, adminsetup.ErrCode):
		return web.Invalid("token", adminaccess.Text(r, "Il codice di configurazione non è valido.", "The setup code is invalid."))
	case errors.Is(err, adminsetup.ErrEmail):
		return web.Invalid("email", adminaccess.Text(r, "Esiste già un account con questo indirizzo email.", "An account already uses this email address."))
	case catalog.Constraint(err) == "shop_limit_products":
		return web.Invalid("demo", adminaccess.Text(r, "Il catalogo dimostrativo supera il limite prodotti. Prosegui senza dati dimostrativi.", "The sample catalog exceeds your product limit. Continue without sample data."))
	case errors.Is(err, adminsetup.ErrDemoCatalog):
		return web.Invalid("demo", adminaccess.Text(r, "Il catalogo dimostrativo richiede un catalogo vuoto.", "The demo catalogue requires an empty catalogue."))
	case err != nil:
		return web.Fail(media.WriteError(r, "demo", err))
	}
	response := web.RedirectRoute("login")
	if svc := services.From(r); svc.Managed {
		svc.SetupComplete.Store(true)
		response = response.WithHeader(adminsetup.CompletedHeader, "1")
	}
	inertia.ClearHistory(r)
	inertia.Flash(r, "toast", adminaccess.Text(r, "Configurazione completata. Accedi con il nuovo account.", "Setup complete. Sign in with your new account."))
	return response
}
