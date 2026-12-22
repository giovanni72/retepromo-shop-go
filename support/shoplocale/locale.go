package shoplocale

import (
	"app/resources/translations/locales"
	"context"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/web"
)

type localeKey struct{}

// Codes returns the built-in short prefixes.
func Codes() []string        { return locales.Codes() }
func Known(code string) bool { return locales.Known(code) || Dynamic(code) }
func Base(code string) string {
	if code == "en" {
		return "en"
	}
	return "it"
}

type Languages struct {
	Registry       string `json:"-" db:"language_registry"`
	Order          string `json:"order" db:"language_order"`
	Published      string `json:"-" db:"published_languages"`
	Primary        string `json:"primary" db:"primary_locale"`
	Italian        bool   `json:"italian" db:"italian_enabled"`
	English        bool   `json:"english" db:"english_enabled"`
	ItalianPrefix  bool   `json:"-" db:"italian_prefix_published"`
	EnglishPrefix  bool   `json:"-" db:"english_prefix_published"`
	LocaleRevision int64  `json:"revision"`
}

func (l Languages) Enabled(code string) bool {
	switch code {
	case "it":
		return l.Italian
	case "en":
		return l.English
	}
	return Known(code) && slices.Contains(strings.Split(l.Order, ","), code)
}

func (l Languages) PublishedPrefix(code string) bool {
	return (Known(code) && slices.Contains(strings.Split(l.Published, ","), code)) || (code == "it" && l.ItalianPrefix) || (code == "en" && l.EnglishPrefix)
}

func (l Languages) Locale(code string) string {
	if l.Enabled(code) {
		return code
	}
	return l.Primary
}

func (l Languages) Ordered() []string {
	var out []string
	for _, code := range append(strings.Split(l.Order, ","), "it", "en") {
		if l.Enabled(code) && !slices.Contains(out, code) {
			out = append(out, code)
		}
	}
	return out
}

func Split(path string) (prefix, local string) {
	if strings.HasPrefix(path, "/l/") {
		code, rest, _ := strings.Cut(path[3:], "/")
		if Dynamic(code) || code == "{language}" {
			return code, "/" + rest
		}
	}
	for _, code := range Codes() {
		segment := "/" + code
		if path == segment {
			return code, "/"
		}
		if strings.HasPrefix(path, segment+"/") {
			return code, path[len(segment):]
		}
	}
	return "", path
}

type requestLanguage struct {
	languages Languages
	code      string
}

func With(ctx context.Context, languages Languages, path string) context.Context {
	prefix, _ := Split(path)
	return Recorded(ctx, languages, languages.Locale(prefix))
}

// Recorded preserves a historical language even after it was removed from navigation.
func Recorded(ctx context.Context, languages Languages, code string) context.Context {
	if !Known(code) {
		code = "it"
	}
	fallback := code
	if Dynamic(code) {
		fallback = Base(languages.Definitions()[code].Fallback)
	}
	return context.WithValue(lang.WithLocale(ctx, fallback), localeKey{}, requestLanguage{languages: languages, code: code})
}

func For(ctx context.Context) Languages {
	if state, ok := ctx.Value(localeKey{}).(requestLanguage); ok {
		return state.languages
	}
	return Languages{Primary: "it", Italian: true, English: true, EnglishPrefix: true}
}

func Load(ctx context.Context) (Languages, error) {
	if state, ok := ctx.Value(localeKey{}).(requestLanguage); ok {
		return state.languages, nil
	}
	return db.Table("store_identity").WhereEq("id", 1).
		Select("language_registry", "language_order", "published_languages", "primary_locale", "italian_enabled", "english_enabled", "italian_prefix_published", "english_prefix_published", "locale_revision").
		First[Languages](ctx)
}

func Current(ctx context.Context) string {
	if state, ok := ctx.Value(localeKey{}).(requestLanguage); ok {
		return state.code
	}
	return "it"
}

func (l Languages) Path(locale, path string) string {
	base, tail, found := strings.Cut(path, "?")
	_, base = Split(base)
	code := l.Locale(locale)
	if code != l.Primary {
		if base == "/" {
			base = ""
		}
		base = "/" + code + base
		if Dynamic(code) {
			base = "/l" + base
		}
	}
	if found {
		base += "?" + tail
	}
	return base
}

func Text(ctx context.Context, italian, english string) string {
	if code := Current(ctx); code == "en" || Dynamic(code) && For(ctx).Definitions()[code].Fallback == "en" {
		return english
	}
	return italian
}

func Redirect(r *web.Request, name string, params ...any) *web.Response {
	return web.RedirectRoute(RouteName(r, name), RouteParams(r, params...)...)
}

func RouteParams(ctx context.Context, params ...any) []any {
	if code := Current(ctx); Dynamic(code) && code != For(ctx).Primary {
		return append(params, "language", code)
	}
	return params
}
func RouteName(ctx context.Context, name string) string {
	locale := Current(ctx)
	if locale != For(ctx).Primary {
		if Dynamic(locale) {
			return "regional." + name
		}
		return locale + "." + name
	}
	return name
}

// Column builds a projection from internal SQL identifiers and a validated language code.
func Column(alias, field, fallback, code string) string {
	if !Known(code) || code == "it" || code == "en" {
		return fallback
	}
	return "COALESCE(NULLIF(" + alias + ".localized_text->'" + code + "'->>'" + field + "','')," + fallback + ")"
}
