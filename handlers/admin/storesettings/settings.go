package storesettings

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/handlers/admin/artworksettings"
	"app/handlers/admin/checkoutmethods"
	"app/handlers/admin/regionalsettings"
	"app/handlers/admin/storeidentity"
	"app/handlers/admin/storelanguages"
	"app/handlers/admin/storepresentation"
	"app/handlers/admin/taxes"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/checkout"
	"app/support/customerfields"
	"app/support/customerregistration"
	"app/support/customization"
	"app/support/fiscal"
	"app/support/media"
	"app/support/moduleinstall"
	"app/support/operationlog"
	"app/support/regional"
	"app/support/storecontent"
	"app/support/storefront"
)

type checkoutAccess struct {
	Revision     *int64 `json:"revision"`
	GuestEnabled bool   `json:"guest_enabled"`
}

type settingsForm struct {
	Returns             *checkout.ReturnPolicy          `json:"returns,omitempty"`
	OrderRules          *checkout.OrderRules            `json:"order_rules,omitempty"`
	Checkout            *checkoutAccess                 `json:"checkout,omitempty"`
	ConfiguratorVersion string                          `json:"configurator_version,omitempty"`
	QuantityLayout      string                          `json:"quantity_layout,omitempty"`
	MockupEnabled       *bool                           `json:"mockup_enabled,omitempty"`
	ArtworkRequired     *bool                           `json:"artwork_required,omitempty"`
	Identity            *storecontent.Identity          `json:"identity,omitempty"`
	Presentation        *storecontent.Presentation      `json:"presentation,omitempty"`
	Languages           *storelanguages.Input           `json:"languages,omitempty"`
	Regional            *regionalsettings.Input         `json:"regional,omitempty"`
	Taxes               *taxes.PreferencesInput         `json:"taxes,omitempty"`
	Destinations        *checkoutmethods.CountriesInput `json:"destinations,omitempty"`
	ModuleInstall       *moduleinstall.Input            `json:"module_install,omitempty"`
	Section             string                          `json:"section,omitempty"`
	SearchImage         bool                            `json:"search_image,omitempty"`
	ImageQuery          string                          `json:"image_query,omitempty"`
}

func Edit(r *web.Request) *web.Response {
	return render(r, settingsForm{Section: r.URL.Query().Get("section")}, nil)
}

func (input settingsForm) changesConfigurator() bool {
	return input.MockupEnabled != nil || input.ArtworkRequired != nil || input.QuantityLayout != ""
}

func Update(r *web.Request) *web.Response {
	var input settingsForm
	err := r.BindInto(&input)
	if err == nil && input.changesConfigurator() {
		if !adminaccess.Current(r).Has(adminaccess.SettingsWrite) {
			return web.Fail(auth.Allow(false))
		}
		svc := services.From(r)
		views := svc.ConfiguratorViews()
		if views == nil || input.ConfiguratorVersion != views.Digest || svc.ConfiguratorState(r) != customization.Ready {
			err = catalog.Invalid("configurator.revision", lang.Get(r, "The configurator has changed or is not available. Reload settings."))
		}
	}
	if err == nil && input.SearchImage {
		role := adminaccess.Current(r)
		if !role.Has(adminaccess.SettingsWrite) || !role.Has(adminaccess.MediaRead) ||
			(input.Taxes != nil && !role.Has(adminaccess.TaxesWrite)) || (input.ModuleInstall != nil && !role.Owner()) {
			return web.Fail(auth.Allow(false))
		}
		var invalid validation.Errors
		input.ImageQuery = strings.TrimSpace(input.ImageQuery)
		catalog.CheckText(r, &invalid, "identity.image_query", input.ImageQuery, 180, false, false)
		if len(invalid) != 0 {
			input.ImageQuery = ""
		}
		input.Section = "general"
		return render(r, input, invalid)
	}
	if err == nil {
		err = input.save(r)
	}
	if invalid, ok := errors.AsType[*web.InputError](err); ok {
		return render(r, input, invalid.Fields)
	}
	if err != nil {
		return web.Fail(err)
	}
	path := "/admin/settings"
	if input.Section != "" {
		path += "?" + url.Values{"section": {input.Section}}.Encode()
	}
	return web.Redirect(path).With("settings_notice", lang.Get(r, "Store settings saved."))
}

func (input settingsForm) save(r *web.Request) error {
	general := input.Returns != nil || input.OrderRules != nil || input.Checkout != nil || input.changesConfigurator() || input.Identity != nil || input.Presentation != nil || input.Regional != nil ||
		input.Languages != nil || input.Destinations != nil || input.ModuleInstall != nil
	if !general && input.Taxes == nil {
		return catalog.Invalid("settings", lang.Get(r, "Choose the settings to save."))
	}
	permission := adminaccess.TaxesWrite
	if general {
		permission = adminaccess.SettingsWrite
	}
	return operationlog.Transaction(r, func(ctx context.Context) error {
		role, err := adminaccess.LockActor(ctx, models.CurrentUser(r), permission)
		if err != nil {
			return err
		}
		if (input.Taxes != nil && !role.Has(adminaccess.TaxesWrite)) || (input.ModuleInstall != nil && !role.Owner()) {
			return auth.Allow(false)
		}
		return input.apply(ctx, models.CurrentUser(r), role)
	})
}

func (input settingsForm) apply(ctx context.Context, actor *models.User, role adminaccess.Role) error {
	var current fiscal.Settings
	if input.Checkout != nil {
		if err := adminaccess.Require(ctx, adminaccess.RegistrationWrite); err != nil {
			return err
		}
	}
	if input.Checkout != nil || input.Taxes != nil || input.Destinations != nil || input.Regional != nil {
		var err error
		current, err = fiscal.Lock(ctx)
		if err != nil {
			return err
		}
	}
	if input.Taxes != nil {
		if err := current.CheckRevision(ctx, input.Taxes.FiscalRevision); err != nil {
			return inSection("taxes", err)
		}
	}
	if input.Destinations != nil {
		if err := current.CheckRevision(ctx, input.Destinations.FiscalRevision); err != nil {
			return inSection("destinations", err)
		}
	}
	if input.Returns != nil {
		if !role.Has(adminaccess.ReturnsSettings) {
			return auth.Allow(false)
		}
		if err := input.Returns.Save(ctx); err != nil {
			return err
		}
	}
	if input.OrderRules != nil {
		currentRules, err := checkout.SettingsTable.LockForUpdate().Find[checkout.Settings](ctx, 1)
		if err != nil {
			return err
		}
		rules := *input.OrderRules
		if rules.Revision != currentRules.OrderRules.V.Revision {
			return catalog.Invalid("order_rules.revision", lang.Get(ctx, "The rules have changed. Reload the settings."))
		}
		if rules != currentRules.OrderRules.V {
			rules.Revision++
			if _, err := checkout.SettingsTable.WhereEq("id", 1).Update(ctx, db.Values{"order_rules": db.NewJSON(rules)}); err != nil {
				return err
			}
		}
	}
	if input.Identity != nil {
		if err := storeidentity.Save(ctx, *input.Identity); err != nil {
			return inSection("identity", err)
		}
	}
	if input.Presentation != nil {
		if err := storepresentation.Save(ctx, *input.Presentation, role); err != nil {
			return inSection("presentation", err)
		}
	}
	if input.Languages != nil {
		if err := storelanguages.Save(ctx, *input.Languages); err != nil {
			return inSection("languages", err)
		}
	}
	if input.Regional != nil {
		if err := regionalsettings.Save(ctx, *input.Regional); err != nil {
			return inSection("regional", err)
		}
	}
	if input.Taxes != nil {
		if err := taxes.ApplyPreferences(ctx, current, *input.Taxes); err != nil {
			return inSection("taxes", err)
		}
	}
	if input.Destinations != nil {
		if err := checkoutmethods.StoreCountries(ctx, input.Destinations.Countries); err != nil {
			return inSection("destinations", err)
		}
	}
	if input.Checkout != nil {
		if err := input.Checkout.save(ctx); err != nil {
			return inSection("checkout", err)
		}
	}
	if input.changesConfigurator() {
		preferences := artworksettings.Input{Required: input.ArtworkRequired, MockupEnabled: input.MockupEnabled}
		if input.QuantityLayout != "" {
			preferences.Layout = &input.QuantityLayout
		}
		if err := artworksettings.Save(ctx, preferences); err != nil {
			return err
		}
	}
	if input.ModuleInstall != nil {
		if err := moduleinstall.Save(ctx, actor, *input.ModuleInstall); err != nil {
			return inSection("module_install", err)
		}
	}
	return nil
}

func (access checkoutAccess) save(ctx context.Context) error {
	registration, err := customerregistration.SettingsTable.LockForUpdate().Find[customerregistration.Settings](ctx, 1)
	if err != nil {
		return err
	}
	if access.Revision == nil || *access.Revision != registration.Revision {
		return catalog.Invalid("revision", lang.Get(ctx, "The access settings have changed. Reload and try again."))
	}
	settings, err := checkout.LoadSettings(ctx)
	if err != nil || settings.GuestEnabled == access.GuestEnabled {
		return err
	}
	if _, err := checkout.SettingsTable.WhereEq("id", 1).Update(ctx, db.Values{"guest_enabled": access.GuestEnabled}); err != nil {
		return err
	}
	_, err = customerregistration.SettingsTable.WhereEq("id", 1).Update(ctx, db.Values{"revision": registration.Revision + 1})
	return err
}

func inSection(section string, err error) error {
	invalid, ok := errors.AsType[*web.InputError](err)
	if !ok {
		return err
	}
	fields := make(validation.Errors, 0, len(invalid.Fields))
	for _, field := range invalid.Fields {
		field.Field = section + "." + field.Field
		fields = append(fields, field)
	}
	return &web.InputError{Fields: fields}
}

func render(r *web.Request, pending settingsForm, issues validation.Errors) *web.Response {
	role := adminaccess.Current(r)
	props, err := db.TransactionValue(db.Writer(r), func(ctx context.Context) (inertia.Props, error) {
		return snapshot(ctx, role, pending)
	})
	if err != nil {
		return web.Fail(err)
	}
	// Draft values can only be returned for sections the caller could edit.
	if !role.Has(adminaccess.SettingsWrite) {
		pending.OrderRules = nil
		pending.Checkout = nil
		pending.MockupEnabled = nil
		pending.QuantityLayout, pending.ArtworkRequired, pending.ConfiguratorVersion = "", nil, ""
		pending.Identity, pending.Presentation, pending.Languages, pending.Regional, pending.Destinations = nil, nil, nil, nil, nil
	}
	if !role.Has(adminaccess.TaxesWrite) {
		pending.Taxes = nil
	}
	if !role.Owner() {
		pending.ModuleInstall = nil
	} else if pending.ModuleInstall != nil {
		pending.ModuleInstall.Password = ""
	}
	props["allowGeneral"], props["allowTaxes"] = role.Has(adminaccess.SettingsWrite), role.Has(adminaccess.TaxesWrite)
	props["canChooseAssistant"] = storepresentation.CanChooseAssistant(r, role)
	props["canUseMedia"] = role.Has(adminaccess.MediaRead)
	props["publicOrigin"], props["csrfToken"] = storefront.Origin(r), r.Session().Token()
	props["notice"], props["pending"] = r.Session().Get("settings_notice"), pending
	if len(issues) != 0 {
		props["issues"] = issues
		return inertia.Render("Admin/Settings/Index", props).WithStatus(http.StatusUnprocessableEntity)
	}
	return inertia.Render("Admin/Settings/Index", props)
}

func snapshot(ctx context.Context, role adminaccess.Role, pending settingsForm) (inertia.Props, error) {
	settings, err := fiscal.SettingsTable.SharedLock().Find[fiscal.Settings](ctx, 1)
	if err != nil {
		return nil, err
	}
	current := settingsForm{}
	props := inertia.Props{"current": &current, "countries": customerfields.Countries()}
	revision := fiscal.RevisionInput{FiscalRevision: &settings.Revision}
	if role.Has(adminaccess.SettingsRead) {
		identity, err := storecontent.IdentityTable.SharedLock().Find[storecontent.Identity](ctx, 1)
		if err != nil {
			return nil, err
		}
		cs, err := checkout.LoadSettings(ctx)
		if err != nil {
			return nil, err
		}
		current.OrderRules = &cs.OrderRules.V
		if role.Has(adminaccess.ReturnsSettings) {
			policy, err := checkout.LoadReturnPolicy(ctx)
			if err != nil {
				return nil, err
			}
			current.Returns = &policy
		}
		registration, err := customerregistration.LoadSettings(ctx)
		if err != nil {
			return nil, err
		}
		if role.Has(adminaccess.RegistrationWrite) || !role.Has(adminaccess.SettingsWrite) && role.Has(adminaccess.RegistrationRead) {
			current.Checkout = &checkoutAccess{Revision: &registration.Revision, GuestEnabled: cs.GuestEnabled}
		}
		if services.From(ctx).ConfiguratorState(ctx) == customization.Ready {
			current.MockupEnabled = &cs.MockupEnabled
			current.ArtworkRequired = &cs.ArtworkRequired
			current.QuantityLayout = cs.QuantityLayout
		}
		current.Identity, current.Presentation = &identity, &identity.Presentation
		if role.Has(adminaccess.MediaRead) && role.Has(adminaccess.SettingsWrite) {
			search := ""
			if pending.SearchImage {
				search = pending.ImageQuery
			}
			images, err := brandingImages(ctx, &identity, pending.Identity, search)
			if err != nil {
				return nil, err
			}
			props["images"] = images
		}
		current.Languages = &storelanguages.Input{Languages: identity.Languages, Revision: &identity.LocaleRevision}
		region, err := regional.Load(ctx)
		if err != nil {
			return nil, err
		}
		current.Regional = &regionalsettings.Input{TimeZone: region.TimeZone, DateFormat: region.DateFormat, Revision: &region.Revision}
		props["timeZones"], err = regional.TimeZones(ctx)
		if err != nil {
			return nil, err
		}
		countries, err := checkout.AllowedCountries.OrderBy("country").Pluck[string](ctx, "country")
		if err != nil {
			return nil, err
		}
		current.Destinations = &checkoutmethods.CountriesInput{RevisionInput: revision, Countries: countries}
	}
	if role.Has(adminaccess.TaxesRead) {
		current.Taxes = &taxes.PreferencesInput{RevisionInput: revision, Country: settings.Country, Currency: settings.Currency,
			PriceMode: settings.PriceMode, PriceDisplay: settings.PriceDisplay, DefaultClassID: settings.DefaultClassID, ExpectedCurrency: settings.Currency}
		classes, err := fiscal.Classes.WhereEq("active", true).OrderBy("name").OrderBy("id").Select("id", "name").Get[struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		}](ctx)
		if err != nil {
			return nil, err
		}
		props["taxClasses"], props["currencies"] = classes, fiscal.Currencies()
		props["currencyLocked"], err = fiscal.CurrencyLocked(ctx)
		if err != nil {
			return nil, err
		}
		props["priceModeLocked"], err = fiscal.PriceModeLocked(ctx)
		if err != nil {
			return nil, err
		}
	}
	if role.Owner() {
		installation, err := moduleinstall.Load(ctx)
		if err != nil {
			return nil, err
		}
		current.ModuleInstall = &moduleinstall.Input{Mode: installation.Mode, Revision: &installation.Revision}
	}
	return props, nil
}

type imageChoice struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func brandingImages(ctx context.Context, identity, pending *storecontent.Identity, search string) ([]imageChoice, error) {
	query := media.Images.WhereNull("trashed_at").WhereEq("purging", false).Select("id", "name")
	options := query
	if search != "" {
		options = options.WhereRaw("strpos(lower(name), lower(?)) > 0", search)
	}
	choices, err := options.OrderByDesc("id").Limit(40).Get[imageChoice](ctx)
	if err != nil {
		return nil, err
	}
	extra := []int64{}
	if pending == nil {
		pending = identity
	}
	for _, id := range []*int64{identity.LogoMediaID, identity.FaviconMediaID, pending.LogoMediaID, pending.FaviconMediaID} {
		if id != nil {
			extra = append(extra, *id)
		}
	}
	if len(extra) == 0 {
		return choices, nil
	}
	selected, err := query.WhereIn("id", extra).Get[imageChoice](ctx)
	return append(choices, selected...), err
}
