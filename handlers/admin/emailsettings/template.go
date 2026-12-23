package emailsettings

import (
	"bytes"
	"context"
	"encoding/base64"
	"image/png"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/mails"
	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/media"
	"app/support/operationlog"
)

type Template struct{}
type Preview struct{}

type templateInput struct {
	Revision    *int64       `json:"revision"`
	LogoMediaID *int64       `json:"logo_media_id"`
	Design      mails.Design `json:"design"`
	Kind        string       `json:"kind"`
	Locale      string       `json:"locale"`
}

var hexColor = regexp.MustCompile(`^#[a-fA-F0-9]{6}$`)

func (i *templateInput) validate(ctx context.Context) error {
	var errors validation.Errors
	if i.Design.ArtStyle == "" {
		i.Design.ArtStyle = mails.DefaultDesign().ArtStyle
	}
	if i.Design.OuterBackground == "" {
		i.Design.OuterBackground = mails.DefaultDesign().OuterBackground
	}
	d := i.Design
	if !mails.ValidArtStyle(d.ArtStyle) {
		errors.Add("design", lang.Get(ctx, "Choose an available illustration style."))
	}
	if i.Revision == nil || *i.Revision < 0 {
		errors.Add("revision", lang.Get(ctx, "Reload the template."))
	}
	if !hexColor.MatchString(d.OuterBackground) || !hexColor.MatchString(d.Accent) || d.Width < 90 || d.Width > 240 || (d.Align != "left" && d.Align != "center" && d.Align != "right") {
		errors.Add("design", lang.Get(ctx, "Check the colors and the logo size and alignment."))
	}
	if utf8.RuneCountInString(d.Name) > 100 || utf8.RuneCountInString(d.Legal) > 500 || utf8.RuneCountInString(d.Phone) > 50 || (d.Contact != "" && !mailboxAddress(d.Contact)) {
		errors.Add("design", lang.Get(ctx, "Check the store details and email address."))
	}
	for _, link := range []string{d.Instagram, d.Facebook, d.LinkedIn, d.Privacy} {
		if link == "" {
			continue
		}
		u, err := url.Parse(link)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || len(link) > 500 {
			errors.Add("design", lang.Get(ctx, "Enter full HTTPS links for social media and privacy."))
			break
		}
	}
	if len(errors) > 0 {
		return &web.InputError{Fields: errors}
	}
	return nil
}

func (i templateInput) settings() mails.TemplateSettings {
	return mails.TemplateSettings{Revision: *i.Revision, LogoMediaID: i.LogoMediaID, Design: db.NewJSON(i.Design)}
}

func changedLogo(a, b *int64) bool {
	if a == nil || b == nil {
		return a != b
	}
	return *a != *b
}

func (Template) Update(r *web.Request) *web.Response {
	var i templateInput
	if err := r.BindInto(&i); err != nil {
		return web.Fail(err)
	}
	if err := i.validate(r); err != nil {
		return web.Fail(err)
	}
	err := operationlog.Transaction(r, func(ctx context.Context) error {
		role, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.EmailWrite)
		if err != nil {
			return err
		}
		current, err := mails.Templates.LockForUpdate().Find[mails.TemplateSettings](ctx, 1)
		if err != nil {
			return err
		}
		if current.Revision != *i.Revision {
			return catalog.Invalid("revision", lang.Get(r, "The template has changed. Reload the page before saving."))
		}
		if changedLogo(current.LogoMediaID, i.LogoMediaID) {
			if err := auth.Allow(role.Has(adminaccess.MediaRead)); err != nil {
				return err
			}
			if err := media.CheckReferences(ctx, map[string]media.Reference{"logo_media_id": {MediaID: i.LogoMediaID}}); err != nil {
				return err
			}
		}
		_, err = mails.Templates.WhereEq("id", 1).Update(ctx, db.Values{"revision": current.Revision + 1, "logo_media_id": i.LogoMediaID, "design": db.NewJSON(i.Design)})
		return err
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Updated email template."))
	return web.RedirectRoute("settings.email", "view", "template")
}

func (Preview) Store(r *web.Request) *web.Response {
	var i templateInput
	if err := r.BindInto(&i); err != nil {
		return web.Fail(err)
	}
	if err := i.validate(r); err != nil {
		return web.Fail(err)
	}
	if !validTemplate(i.Kind) || (!validLanguage(r, i.Locale)) {
		return web.Invalid("kind", lang.Get(r, "Choose a message and language available."))
	}
	if i.LogoMediaID != nil && !adminaccess.Current(r).Has(adminaccess.MediaRead) {
		saved, err := mails.LoadSettings(r)
		if err != nil {
			return web.Fail(err)
		}
		if changedLogo(saved.LogoMediaID, i.LogoMediaID) {
			return web.Abort(403)
		}
	}
	preview, err := renderPreview(r, i.settings(), i.Kind, i.Locale)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(preview).WithHeader("Cache-Control", "no-store")
}

func renderPreview(ctx context.Context, s mails.TemplateSettings, kind, locale string) (map[string]string, error) {
	layout, err := s.Layout(ctx)
	if err != nil {
		return nil, err
	}
	msg := sample(ctx, kind, locale, layout)
	for id, file := range msg.Inline {
		data, err := file.Read(ctx)
		if err != nil {
			return nil, err
		}
		msg.HTML = strings.ReplaceAll(msg.HTML, `src="cid:`+id+`"`, `src="data:image/png;base64,`+base64.StdEncoding.EncodeToString(data)+`"`)
	}
	logo, _ := png.DecodeConfig(bytes.NewReader(layout.Logo))
	return map[string]string{"logo_width": strconv.Itoa(logo.Width), "kind": kind, "locale": locale, "subject": msg.Subject, "html": msg.HTML, "text": msg.Text}, nil
}
