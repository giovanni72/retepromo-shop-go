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
	Locale string
	Name   string
	Email  string
	Logo   []byte // PNG, embedded because the closed storefront also blocks its images.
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
	page := Page
	if t, ok := maintenanceLines[store.Locale]; ok {
		page = strings.NewReplacer(`<html lang="it">`, `<html lang="`+store.Locale+`">`, "Negozio in manutenzione", t[0], "Stiamo sistemando qualche dettaglio. Riprova tra poco.", t[1], "Ricarica /", t[2]+" /", "La pagina si aggiorna da sola alla riapertura", t[3]).Replace(page)
		contact = strings.Replace(contact, "Hai bisogno di aiuto?", t[4], 1)
	}
	return strings.NewReplacer("<!-- brand -->", brand, "<!-- contact -->", contact).Replace(page)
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

var maintenanceLines = map[string][5]string{
	"fr": {"Boutique en maintenance", "Nous effectuons quelques ajustements. Réessayez dans un instant.", "Actualiser", "La page sera actualisée à la réouverture", "Besoin d’aide ?"},
	"de": {"Wartungsarbeiten", "Wir führen Wartungsarbeiten durch. Bitte versuchen Sie es gleich noch einmal.", "Neu laden", "Diese Seite wird bei Wiedereröffnung automatisch aktualisiert", "Brauchen Sie Hilfe?"},
	"es": {"Tienda en mantenimiento", "Estamos haciendo unos ajustes. Vuelve a intentarlo en unos minutos.", "Recargar", "La página se actualizará al reabrir la tienda", "¿Necesitas ayuda?"},
}
