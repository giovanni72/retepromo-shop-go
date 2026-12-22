package shops

import (
	"bytes"
	"encoding/json"
	xhtml "golang.org/x/net/html"
	"html"
	"net/url"
	"strings"
	"sync"
)

var landingTranslations = sync.OnceValue(func() map[string]map[string]string {
	data, err := landingFiles.ReadFile("landing/languages.json")
	if err != nil {
		panic(err)
	}
	var result map[string]map[string]string
	if err = json.Unmarshal(data, &result); err != nil {
		panic(err)
	}
	return result
})

func landingVersions(source []byte) map[string][]byte {
	if len(source) == 0 {
		return nil
	}
	versions := map[string][]byte{}
	for code, lines := range landingTranslations() {
		versions[code] = localizedLanding(source, code, lines)
	}
	return versions
}
func localizedLanding(source []byte, code string, lines map[string]string) []byte {
	var out bytes.Buffer
	tr := func(s string) string {
		key := strings.Join(strings.Fields(s), " ")
		if v := lines[key]; v != "" {
			return strings.Replace(s, strings.TrimSpace(s), v, 1)
		}
		for _, prefix := range []string{"Prova gratis per ", "Pagamenti con "} {
			if strings.HasPrefix(s, prefix) {
				s = lines[strings.TrimSpace(prefix)] + " " + strings.TrimPrefix(s, prefix)
			}
		}
		for _, suffix := range []string{" giorni", " giorno", " indicativi", " mese", " anno", " mensile via email", " annuale via email"} {
			if strings.HasSuffix(s, suffix) && lines[suffix[1:]] != "" {
				return strings.TrimSuffix(s, suffix) + " " + lines[suffix[1:]]
			}
		}
		return s
	}
	z := xhtml.NewTokenizer(bytes.NewReader(source))
	for {
		kind := z.Next()
		if kind == xhtml.ErrorToken {
			break
		}
		raw := string(z.Raw())
		switch kind {
		case xhtml.TextToken:
			text := string(z.Text())
			if v := tr(text); v != text {
				raw = html.EscapeString(v)
			}
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			token := z.Token()
			changed := false
			for i, a := range token.Attr {
				v := a.Val
				switch a.Key {
				case "lang":
					v = code
				case "content", "alt", "title", "aria-label":
					v = tr(v)
				case "href":
					if strings.HasPrefix(v, "mailto:") {
						u, e := url.Parse(v)
						if e == nil {
							q := u.Query()
							subject := strings.Split(q.Get("subject"), " · ")
							subject[0] = strings.ReplaceAll(tr(subject[0]), "Informazioni RetePromo", tr("Informazioni")+" RetePromo")
							if len(subject) > 1 {
								subject[len(subject)-1] = tr(subject[len(subject)-1])
							}
							q.Set("subject", strings.Join(subject, " · "))
							u.RawQuery = q.Encode()
							v = u.String()
						}
					}
				}
				if v != a.Val {
					token.Attr[i].Val = v
					changed = true
				}
			}
			if token.Data == "form" {
				for key, label := range map[string]string{"items": "Articoli", "piece": "pezzo", "pieces": "pezzi", "unit": "Prezzo al pezzo", "empty": "Inserisci le quantità per vedere il totale.", "missing": "Seleziona la tecnica per almeno una posizione.", "vat": "IVA esclusa."} {
					token.Attr = append(token.Attr, xhtml.Attribute{Key: "data-" + key, Val: tr(label)})
				}
				changed = true
			}
			if token.Data == "link" && strings.Contains(raw, `rel="canonical"`) || token.Data == "meta" && strings.Contains(raw, `property="og:url"`) {
				for i, a := range token.Attr {
					if a.Key == "href" || a.Key == "content" {
						token.Attr[i].Val += "?lang=" + code
						changed = true
					}
				}
			}
			if changed {
				raw = token.String()
			}
		}
		out.WriteString(raw)
	}
	return out.Bytes()
}
