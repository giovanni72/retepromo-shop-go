package maintenance

import (
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"fmt"
	"html"
	"net/url"
	"strings"
)

const (
	StatusPath = "/maintenance/status"
	RetryAfter = "300"
)

//go:embed page.html
var Page string

type Store struct {
	Name  string
	Email string
	Logo  []byte // PNG, embedded because the closed storefront also blocks its images.
}

// StorePage adds the store's identity to Page, which stays anonymous for the release proxy.
func StorePage(store Store) string {
	brand := ""
	if len(store.Logo) > 0 {
		brand = `<img src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(store.Logo) + `" alt="" />`
	}
	if store.Name != "" {
		brand += "<span>" + html.EscapeString(store.Name) + "</span>"
	}
	if brand != "" {
		brand = `<div class="brand">` + brand + "</div>"
	}
	contact := ""
	if store.Email != "" {
		contact = `<p class="contact">Hai bisogno di aiuto? / <span lang="en">Need help?</span><br /><a href="mailto:` +
			html.EscapeString(url.PathEscape(store.Email)) + `">` + html.EscapeString(store.Email) + "</a></p>"
	}
	return strings.NewReplacer("<!-- brand -->", brand, "<!-- contact -->", contact).Replace(Page)
}

var policy, policyErr = pagePolicy(Page)

func ContentSecurityPolicy() (string, error) {
	return policy, policyErr
}

func pagePolicy(page string) (string, error) {
	style, err := sourceHash(page, "style")
	if err != nil {
		return "", err
	}
	script, err := sourceHash(page, "script")
	if err != nil {
		return "", err
	}
	return "default-src 'none'; style-src " + style + "; script-src " + script +
		"; connect-src 'self'; img-src data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'", nil
}

func sourceHash(page, element string) (string, error) {
	_, after, found := strings.Cut(page, "<"+element+">")
	source, _, closed := strings.Cut(after, "</"+element+">")
	if !found || !closed || source == "" {
		return "", fmt.Errorf("elemento %s della pagina di manutenzione mancante", element)
	}
	digest := sha256.Sum256([]byte(source))
	return "'sha256-" + base64.StdEncoding.EncodeToString(digest[:]) + "'", nil
}
