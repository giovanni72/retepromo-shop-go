package shoplocale

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/web"
)

type localeKey struct{}

type Languages struct {
	Primary        string `json:"primary" db:"primary_locale"`
	Italian        bool   `json:"italian" db:"italian_enabled"`
	English        bool   `json:"english" db:"english_enabled"`
	ItalianPrefix  bool   `json:"-" db:"italian_prefix_published"`
	EnglishPrefix  bool   `json:"-" db:"english_prefix_published"`
	LocaleRevision int64  `json:"revision"`
}

func (l Languages) Enabled(code string) bool {
	return (code == "it" && l.Italian) || (code == "en" && l.English)
}

func (l Languages) PublishedPrefix(code string) bool {
	return (code == "it" && l.ItalianPrefix) || (code == "en" && l.EnglishPrefix)
}

func (l Languages) Locale(code string) string {
	if l.Enabled(code) {
		return code
	}
	return l.Primary
}

func Split(path string) (prefix, local string) {
	for _, code := range []string{"it", "en"} {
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
	code := languages.Locale(prefix)
	return context.WithValue(lang.WithLocale(ctx, code), localeKey{}, requestLanguage{languages: languages, code: code})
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
		Select("primary_locale", "italian_enabled", "english_enabled", "italian_prefix_published", "english_prefix_published", "locale_revision").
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
	}
	if found {
		base += "?" + tail
	}
	return base
}

func Text(ctx context.Context, italian, english string) string {
	if Current(ctx) == "en" {
		return english
	}
	return italian
}

func Redirect(r *web.Request, name string, params ...any) *web.Response {
	return web.RedirectRoute(RouteName(r, name), params...)
}

func RouteName(ctx context.Context, name string) string {
	locale := Current(ctx)
	if locale != For(ctx).Primary {
		return locale + "." + name
	}
	return name
}
