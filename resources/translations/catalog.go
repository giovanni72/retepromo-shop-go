package translations

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"

	"app/resources/translations/locales"
	"go.laravel.com/db"
	"go.laravel.com/lang"
)

//go:embed ui-references.txt ui/*.json login.json emails.json storefront.json
var files embed.FS

type Phrase struct {
	Sources []string `json:"sources,omitempty"`
	ID      string   `json:"id,omitempty"`
	Legacy  string   `json:"legacy,omitempty"`
	Italian string   `json:"it"`
	English string   `json:"en"`
}
type Catalog map[string]map[string]Phrase

var Standard = sync.OnceValue(func() Catalog {
	out := Catalog{}
	raw, err := files.ReadFile("ui-references.txt")
	if err != nil {
		panic(err)
	}
	var sources map[string][]string
	if err = json.Unmarshal(raw, &sources); err != nil {
		panic(err)
	}
	for area, paths := range map[string][]string{
		"shop":         {"ui/shop.json", "login.json"},
		"configurator": {"ui/configurator.json", "ui/quote.json"},
		"admin":        {"login.json", "ui/adminPanel.json", "ui/adminCatalog.json", "ui/adminOrders.json", "ui/adminCustomers.json", "ui/adminContent.json", "ui/adminSettings.json"},
		"emails":       {"emails.json"},
		"storefront":   {"storefront.json"},
	} {
		lines := map[string]Phrase{}
		for _, path := range paths {
			raw, err := files.ReadFile(path)
			if err != nil {
				panic(err)
			}
			var entries map[string]json.RawMessage
			if err = json.Unmarshal(raw, &entries); err != nil {
				panic(err)
			}
			for k, v := range entries {
				switch k {
				case "it", "en", "en-US", "it-IT", "__proto__", "constructor", "prototype":
					continue
				}
				var p Phrase
				if json.Unmarshal(v, &p.Italian) == nil {
					p.English = k
				} else if json.Unmarshal(v, &p) != nil {
					continue
				}
				if p.Italian != "" && p.English != "" {
					if p.ID != "" {
						p.Legacy = k
						k = p.ID
					}
					p.Sources = sources[k]
					lines[k] = p
				}
			}
		}
		out[area] = lines
	}
	return out
})

func Additions(code string) (map[string]string, error) {
	if !locales.Known(code) {
		return nil, fmt.Errorf("lingua sconosciuta")
	}
	if code == "it" || code == "en" {
		return map[string]string{}, nil
	}
	b, err := locales.Files.ReadFile(code + ".json")
	if err != nil {
		return nil, err
	}
	var d map[string]string
	err = json.Unmarshal(b, &d)
	return d, err
}

type Lines map[string]string

var defaults = sync.OnceValue(func() map[string]Lines {
	result := map[string]Lines{}
	for _, code := range []string{"fr", "de", "es"} {
		d, err := Additions(code)
		if err != nil {
			panic(err)
		}
		result[code] = d
	}
	return result
})

// Localized isolates request overrides from the shared dictionaries.
func Localized(ctx context.Context, area, code string) Lines {
	custom := From(ctx)[area]
	if code == "it" || code == "en" {
		return custom
	}
	dict := defaults()[code]
	if dict == nil {
		return custom
	}
	out := Lines{}
	for key := range Standard()[area] {
		if v := dict[key]; v != "" {
			out[key] = v
		}
	}
	for k, v := range custom {
		if v != "" {
			out[k] = v
		}
	}
	return out
}

type Edition struct {
	Locale   string         `json:"locale"`
	Area     string         `json:"area"`
	Revision int64          `json:"revision"`
	Phrases  db.JSON[Lines] `json:"-"`
}

// Expand historical overrides only when no contextual replacement was saved.
func Expand(area string, values Lines) Lines {
	if area != "admin" || len(values) == 0 {
		return values
	}
	out := Lines{}
	for k, p := range Standard()[area] {
		v := values[k]
		if v == "" && p.Legacy != "" {
			v = values[p.Legacy]
		}
		if v != "" {
			out[k] = v
		}
	}
	return out
}

func Current(ctx context.Context, locale string) ([]Edition, error) {
	rows, err := db.Select[Edition](ctx, `SELECT DISTINCT ON(area) area,locale,revision,phrases FROM translation_revisions WHERE locale=? ORDER BY area,revision DESC`, locale)
	for i := range rows {
		rows[i].Phrases.V = Expand(rows[i].Area, rows[i].Phrases.V)
	}
	return rows, err
}

type contextKey struct{}
type Overrides map[string]Lines

func With(ctx context.Context, values Overrides) context.Context {
	return context.WithValue(ctx, contextKey{}, values)
}
func From(ctx context.Context) Overrides {
	values, _ := ctx.Value(contextKey{}).(Overrides)
	return values
}
func Load(ctx context.Context, locale string, areas ...string) (Overrides, error) {
	out := Overrides{}
	rows, err := db.Select[Edition](ctx, `SELECT latest.* FROM unnest(?::text[]) AS requested(name)
 CROSS JOIN LATERAL (
 SELECT area,locale,revision,phrases FROM translation_revisions
 WHERE locale=? AND area=requested.name ORDER BY revision DESC LIMIT 1
 ) AS latest`, areas, locale)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.Area] = Expand(r.Area, r.Phrases.V)
	}
	return out, nil
}

var parameters = regexp.MustCompile(`:[a-zA-Z_][a-zA-Z_0-9]*|%([.][0-9]+)?[sdvfg%]|%`)

func Valid(key, value string) bool {
	if strings.TrimSpace(value) == "" || len(value) > 8192 || strings.ContainsAny(value, "\x00\r") || strings.Count(value, "\n") != strings.Count(key, "\n") {
		return false
	}
	// Named parameters can move. Positional format specifiers must retain their order.
	split := func(s string) ([]string, []string) {
		var named, ordered []string
		for _, p := range parameters.FindAllString(s, -1) {
			if p[0] == ':' {
				named = append(named, p)
			} else {
				ordered = append(ordered, p)
			}
		}
		slices.Sort(named)
		return named, ordered
	}
	a, b := split(key)
	c, d := split(value)
	return slices.Equal(a, c) && slices.Equal(b, d)
}

func Get(ctx context.Context, key string) string {
	if v := From(ctx)["storefront"][key]; v != "" {
		return v
	}
	return lang.Get(ctx, key)
}
