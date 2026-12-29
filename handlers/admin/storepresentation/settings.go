package storepresentation

import (
	"context"
	"slices"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/operationlog"
	"app/support/storecontent"
)

func CanChooseAssistant(ctx context.Context, role adminaccess.Role) bool {
	return role.Owner() && services.From(ctx).AISearch
}

func Edit(r *web.Request) *web.Response {
	identity, err := storecontent.LoadIdentity(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Settings/Storefront", inertia.Props{"canChooseAssistant": CanChooseAssistant(r, adminaccess.Current(r)), "settings": identity.Presentation, "languages": identity.Languages})
}

func Update(r *web.Request) *web.Response {
	input, err := r.Bind[storecontent.Presentation]()
	if err != nil {
		return web.Fail(err)
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		role, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.SettingsWrite)
		if err != nil {
			return err
		}
		return Save(ctx, input, role)
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Vetrina saved."))
	return web.RedirectRoute("settings.storefront")
}

func Save(ctx context.Context, input storecontent.Presentation, role adminaccess.Role) error {
	if input.AssistantMode != "" && (!CanChooseAssistant(ctx, role) || input.AssistantMode != "search") {
		return catalog.Invalid("assistant_mode", lang.Get(ctx, "Choose one of the available options."))
	}
	if (input.AssistantAvatar != "" || input.AssistantName != "") && (!CanChooseAssistant(ctx, role) || !slices.Contains([]string{"remo", "mia", "zeta", "lumo"}, input.AssistantAvatar)) {
		return catalog.Invalid("assistant_avatar", lang.Get(ctx, "Choose one of the available options."))
	}
	if err := validate(ctx, &input); err != nil {
		return err
	}
	count, err := storecontent.IdentityTable.WhereEq("id", 1).WhereEq("presentation_revision", *input.PresentationRevision).
		Update(ctx, input.Values())
	if err == nil && count == 0 {
		return catalog.Invalid("presentation_revision", lang.Get(ctx, "The window has changed. Reload the page."))
	}
	return err
}

func validate(ctx context.Context, p *storecontent.Presentation) error {
	var invalid validation.Errors
	for _, choice := range []struct {
		field, value string
		available    []string
	}{
		{"theme_id", p.ThemeID, []string{"default", "essential"}},
		{"palette", p.Palette, []string{"retepromo", "forest", "ocean", "clay"}},
		{"typography", p.Typography, []string{"modern", "editorial"}},
		{"density", p.Density, []string{"comfortable", "compact"}},
	} {
		if !slices.Contains(choice.available, choice.value) {
			invalid.Add(choice.field, lang.Get(ctx, "Choose one of the available options."))
		}
	}
	for _, field := range []struct {
		name string
		text *string
		max  int
	}{
		{"assistant_name", &p.AssistantName, 24},
		{"heading", &p.Heading, 120}, {"introduction", &p.Introduction, 500},
		{"seo_title", &p.SEOTitle, 120}, {"seo_description", &p.SEODescription, 320},
		{"heading_en", &p.HeadingEN, 120}, {"introduction_en", &p.IntroductionEN, 500},
		{"seo_title_en", &p.SEOTitleEN, 120}, {"seo_description_en", &p.SEODescriptionEN, 320},
	} {
		*field.text = strings.TrimSpace(*field.text)
		catalog.CheckText(ctx, &invalid, field.name, *field.text, field.max, false, false)
	}
	if p.PresentationRevision == nil || *p.PresentationRevision < 0 {
		invalid.Add("presentation_revision", lang.Get(ctx, "Reload the storefront settings."))
	}
	if len(invalid) != 0 {
		return &web.InputError{Fields: invalid}
	}
	return nil
}
