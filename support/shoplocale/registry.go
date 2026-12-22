package shoplocale

import (
	"app/resources/translations/locales"
	"encoding/json"
	"regexp"
	"strings"
)

type Definition struct {
	Admin    bool   `json:"admin"`
	Name     string `json:"name"`
	State    string `json:"state"`
	Fallback string `json:"fallback"`
	RTL      bool   `json:"rtl"`
	Shop     bool   `json:"shop"`
}
type Registry map[string]Definition

var region = regexp.MustCompile("^[a-z]{2}(-[a-z]{2})?$")

func Dynamic(code string) bool { return region.MatchString(code) && !locales.Known(code) }
func (l Languages) Definitions() Registry {
	d := Registry{}
	if l.Registry != "" {
		_ = json.Unmarshal([]byte(l.Registry), &d)
	}
	return d
}
func (l Languages) Available(code string) bool {
	if locales.Known(code) {
		return true
	}
	_, ok := l.Definitions()[code]
	return ok && Dynamic(code)
}
func (l Languages) Selectable(code string) bool {
	if locales.Known(code) {
		return true
	}
	d := l.Definitions()[code]
	return Dynamic(code) && d.Shop && d.State == "active"
}
func (l Languages) Names(editor, public bool) map[string]string {
	names := map[string]string{}
	for code, d := range l.Definitions() {
		if editor || l.Enabled(code) || (!public && l.Selectable(code)) {
			names[code] = d.Name
		}
	}
	return names
}
func (l Languages) AdminNames() map[string]string {
	result := map[string]string{}
	for k, d := range l.Definitions() {
		if Dynamic(k) && d.Admin && d.State == "active" {
			result[k] = d.Name
		}
	}
	return result
}
func (d Definition) Valid() bool {
	return strings.TrimSpace(d.Name) != "" && len(d.Name) <= 100 && (d.Fallback == "it" || d.Fallback == "en") && (d.State == "draft" || d.State == "available" || d.State == "active" || d.State == "suspended")
}
