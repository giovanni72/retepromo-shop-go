package shopmodules

import "regexp"

// Scope is provided by the coordinator, never by the storefront or the LLM.
type InferencePolicy struct {
	Backend  string `json:"backend"`
	Parallel int    `json:"parallel"`
	Queue    int    `json:"queue"`
	Wait     int    `json:"wait"`
	Timeout  int    `json:"timeout"`
}

var validBackend = regexp.MustCompile("^[a-z][a-z0-9_-]{0,31}$")
var validScope = regexp.MustCompile("^shop_[0-9a-f]{24}$")

func ValidScope(scope string) bool { return scope == "@catalog" || validScope.MatchString(scope) }

func (p InferencePolicy) Defaults() InferencePolicy {
	if p == (InferencePolicy{}) {
		return InferencePolicy{Backend: "local", Parallel: 2, Queue: 10, Wait: 5, Timeout: 30}
	}
	return p
}

func (p InferencePolicy) Valid() bool {
	p = p.Defaults()
	return validBackend.MatchString(p.Backend) && p.Parallel >= 1 && p.Parallel <= 4 && p.Queue >= 1 && p.Queue <= 32 && p.Wait >= 1 && p.Wait <= 8 && p.Timeout >= 5 && p.Timeout <= 40
}
