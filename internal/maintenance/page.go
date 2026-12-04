package maintenance

import (
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"fmt"
	"strings"
)

const (
	StatusPath = "/maintenance/status"
	RetryAfter = "300"
)

//go:embed page.html
var Page string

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
