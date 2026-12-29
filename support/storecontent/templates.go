package storecontent

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"go.laravel.com/config"
	"go.laravel.com/db"
)

type Definition struct {
	Kind   string `json:"kind"`
	Slug   string `json:"slug"`
	Name   string `json:"name"`
	NameEN string `json:"name_en"`
}

type Template struct {
	Kind    string `json:"kind"`
	Version int64  `json:"version"`
	Body    string `json:"body"`
	BodyEN  string `json:"body_en"`
}

var Definitions = []Definition{
	{"terms", "condizioni-di-vendita", "Condizioni di vendita", "Terms of sale"},
	{"privacy", "privacy", "Informativa privacy", "Privacy policy"},
	{"cookies", "cookie", "Informativa sui cookie", "Cookie policy"},
	{"shipping", "spedizioni", "Spedizioni e consegne", "Shipping and delivery"},
	{"returns", "resi", "Resi, rimborsi e recesso", "Returns, refunds and withdrawal"},
}

// Version one is available even when a new node has no link to the central service.
func BaseTemplates() []Template {
	return []Template{
		{"terms", 1,
			`Il venditore è {{ragione_sociale}}, con sede in {{indirizzo}}, P. IVA {{partita_iva}}. Puoi contattarci a {{email}}.

Su {{dominio}} puoi verificare articoli, quantità, prezzo totale e spese prima di inviare l’ordine. Metodi di pagamento configurati per il negozio: {{metodi_pagamento}}. Le opzioni disponibili per il tuo ordine sono mostrate al checkout.

[[Specifica destinatari B2B o B2C, conclusione del contratto, prove di stampa per i prodotti personalizzati, tempi, garanzie e gestione dei reclami.]]`,
			`The seller is {{ragione_sociale}}, registered at {{indirizzo}}, VAT number {{partita_iva}}. Contact us at {{email}}.

On {{dominio}} you can check items, quantities, total price and charges before ordering. Store payment methods: {{metodi_pagamento}}. The options available for your order appear at checkout.

[[Specify B2B or B2C customers, contract formation, print proofs for personalised products, timing, guarantees and complaints.]]`},
		{"privacy", 1,
			`Il titolare del trattamento è {{ragione_sociale}}, {{indirizzo}}. Per domande sui tuoi dati o per esercitare i tuoi diritti scrivi a {{email}}.

{{nome_negozio}} raccoglie i dati che inserisci durante la registrazione e l’acquisto per gestire l’account e gli ordini.

[[Descrivi per ogni trattamento finalità, base giuridica, dati necessari, destinatari, trasferimenti, conservazione, diritti e modalità di reclamo.]]`,
			`The data controller is {{ragione_sociale}}, {{indirizzo}}. For questions about your data or to exercise your rights, write to {{email}}.

{{nome_negozio}} collects the information you provide during registration and checkout to manage accounts and orders.

[[Describe each purpose, legal basis, required data, recipients, transfers, retention, rights and complaints procedure.]]`},
		{"cookies", 1,
			`{{dominio}} utilizza cookie di sessione per il funzionamento del negozio, ad esempio per il carrello e l’accesso. Per informazioni scrivi a {{email}}.

[[Elenca gli strumenti effettivamente utilizzati, le finalità, i fornitori, la durata e come modificare le preferenze, se applicabile.]]`,
			`{{dominio}} uses session cookies for store features such as the cart and sign-in. For more information contact {{email}}.

[[List the tools actually used, their purposes, providers, duration and how to change preferences where applicable.]]`},
		{"shipping", 1,
			`Le opzioni di consegna di {{nome_negozio}} e i relativi costi sono indicati al checkout in base alla destinazione. Per assistenza scrivi a {{email}}.

[[Indica zone servite, limitazioni, tempi di produzione e trasporto, ritiro e procedura per consegne danneggiate o in ritardo.]]`,
			`Delivery options and costs at {{nome_negozio}} are shown at checkout for your destination. Contact {{email}} for help.

[[Specify areas served, restrictions, production and transit times, collection and how to report damage or delays.]]`},
		{"returns", 1,
			`Per assistenza su un ordine di {{nome_negozio}} contattaci a {{email}} indicando il numero dell’ordine.

[[Distingui resi commerciali, recesso e difetti di conformità. Descrivi regole per vendite a privati e aziende, articoli neutri e personalizzati, modalità di recesso online, termini, indirizzo di reso, costi e rimborsi.]]`,
			`For help with an order from {{nome_negozio}}, contact {{email}} and quote your order number.

[[Distinguish commercial returns, withdrawal and defects. Explain consumer and business sales, plain and personalised items, online withdrawal, deadlines, return address, costs and refunds.]]`},
	}
}

func DefinitionFor(kind string) (Definition, bool) {
	for _, d := range Definitions {
		if d.Kind == kind {
			return d, true
		}
	}
	return Definition{}, false
}

var Templates = db.Table("information_templates")

func LatestTemplates(ctx context.Context) ([]Template, error) {
	rows, err := Templates.SelectRaw("DISTINCT ON (kind) kind, version, body, body_en").OrderBy("kind").OrderByDesc("version").Get[Template](ctx)
	if err != nil {
		return nil, err
	}
	out := BaseTemplates()
	for _, row := range rows {
		for i, t := range out {
			if t.Kind == row.Kind {
				out[i] = row
			}
		}
	}
	return out, nil
}

var variable = regexp.MustCompile(`\{\{([a-z_]+)\}\}`)
var VariableNames = []string{"nome_negozio", "ragione_sociale", "partita_iva", "indirizzo", "email", "telefono", "dominio", "metodi_pagamento"}

func ValidTemplate(body string) bool {
	if strings.TrimSpace(body) == "" || utf8.RuneCountInString(body) > 40000 || strings.ContainsRune(body, 0) {
		return false
	}
	for _, key := range VariableNames {
		body = strings.ReplaceAll(body, "{{"+key+"}}", "")
	}
	return !strings.Contains(body, "{{") && !strings.Contains(body, "}}")
}

type Variables map[string]string

func (v Variables) Fill(body string) string {
	remaining := 60000 - utf8.RuneCountInString(body)
	return variable.ReplaceAllStringFunc(body, func(key string) string {
		if value := strings.TrimSpace(v[key[2:len(key)-2]]); value != "" {
			// Leave the placeholder for the editor if substitution would exceed the page limit.
			extra := utf8.RuneCountInString(value) - len(key)
			if extra > remaining {
				return key
			}
			remaining -= extra
			return value
		}
		return key
	})
}

func LoadVariables(ctx context.Context, store Identity, english bool) (Variables, error) {
	u, err := url.Parse(config.From(ctx).App.URL)
	if err != nil {
		return nil, err
	}
	parts := []string{}
	for _, s := range []string{store.Address, store.PostalCode, store.City, store.Region, store.Country} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	name := "name"
	if english {
		name = "coalesce(nullif(name_en,''),name)"
	}
	methods, err := db.Table("shop_checkout_methods").WhereEq("active", true).WhereIn("kind", []string{"bank_transfer", "cash_on_delivery", "online_checkout"}).OrderBy("sort_order").OrderBy("id").SelectRaw(name + " AS label").Get[string](ctx)
	if err != nil {
		return nil, err
	}
	address := ""
	if store.Address != "" {
		address = strings.Join(parts, ", ")
	}
	return Variables{"nome_negozio": store.Name, "ragione_sociale": store.LegalName, "indirizzo": address, "partita_iva": store.VATNumber, "email": store.ContactEmail, "telefono": store.Phone, "dominio": u.Host, "metodi_pagamento": strings.Join(methods, ", ")}, nil
}

func Populate(ctx context.Context, store Identity, templates []Template) ([]Template, error) {
	it, err := LoadVariables(ctx, store, false)
	if err != nil {
		return nil, err
	}
	en, err := LoadVariables(ctx, store, true)
	if err != nil {
		return nil, err
	}
	out := make([]Template, len(templates))
	for i, t := range templates {
		t.Body, t.BodyEN = it.Fill(t.Body), en.Fill(t.BodyEN)
		out[i] = t
	}
	return out, nil
}
