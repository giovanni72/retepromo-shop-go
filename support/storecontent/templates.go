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
	reviewData PageData
	Kind       string `json:"kind"`
	Version    int64  `json:"version"`
	Body       string `json:"body"`
	BodyEN     string `json:"body_en"`
}

var Definitions = []Definition{
	{"terms", "condizioni-di-vendita", "Condizioni di vendita", "Terms of sale"},
	{"privacy", "privacy", "Informativa privacy", "Privacy policy"},
	{"cookies", "cookie", "Informativa sui cookie", "Cookie policy"},
	{"shipping", "spedizioni", "Spedizioni e consegne", "Shipping and delivery"},
	{"returns", "resi", "Resi, rimborsi e recesso", "Returns, refunds and withdrawal"},
}

// Built-in drafts are available even when a node cannot reach the central service.
func BaseTemplates() []Template {
	return []Template{
		{Kind: "terms", Version: 1,
			Body: `Il venditore è {{ragione_sociale}}, con sede in {{indirizzo}}, P. IVA {{partita_iva}}. Puoi contattarci a {{email}}.

Su {{dominio}} puoi verificare articoli, quantità, prezzo totale e spese prima di inviare l’ordine. Metodi di pagamento configurati per il negozio: {{metodi_pagamento}}. Le opzioni disponibili per il tuo ordine sono mostrate al checkout.

[[Specifica destinatari B2B o B2C, conclusione del contratto, prove di stampa per i prodotti personalizzati, tempi, garanzie e gestione dei reclami.]]`,
			BodyEN: `The seller is {{ragione_sociale}}, registered at {{indirizzo}}, VAT number {{partita_iva}}. Contact us at {{email}}.

On {{dominio}} you can check items, quantities, total price and charges before ordering. Store payment methods: {{metodi_pagamento}}. The options available for your order appear at checkout.

[[Specify B2B or B2C customers, contract formation, print proofs for personalised products, timing, guarantees and complaints.]]`},
		{Kind: "privacy", Version: 1,
			Body: `Il titolare del trattamento è {{ragione_sociale}}, {{indirizzo}}. Per domande sui tuoi dati o per esercitare i tuoi diritti scrivi a {{email}}.

{{nome_negozio}} raccoglie i dati che inserisci durante la registrazione e l’acquisto per gestire l’account e gli ordini.

[[Descrivi per ogni trattamento finalità, base giuridica, dati necessari, destinatari, trasferimenti, conservazione, diritti e modalità di reclamo.]]`,
			BodyEN: `The data controller is {{ragione_sociale}}, {{indirizzo}}. For questions about your data or to exercise your rights, write to {{email}}.

{{nome_negozio}} collects the information you provide during registration and checkout to manage accounts and orders.

[[Describe each purpose, legal basis, required data, recipients, transfers, retention, rights and complaints procedure.]]`},
		{Kind: "cookies", Version: 2,
			Body: `{{dominio}} usa cookie tecnici per mantenere la sessione e gestire l’accesso. Un cookie permette di ritrovare il carrello ospite per un massimo di 30 giorni.

Se modifichi la vista del catalogo o il numero di prodotti per pagina, il negozio ricorda ciascuna preferenza tramite un cookie per 180 giorni.

Quando visualizzi un popup come ospite, il negozio registra la data nella memoria locale del browser (localStorage) per evitare di riproporti lo stesso avviso per 7 giorni. La data può restare memorizzata oltre questo intervallo. Se usi l’assistente del negozio, le ricerche e le opzioni di prodotto possono essere conservate nella scheda del browser (sessionStorage) fino alla sua chiusura.

Puoi cancellare cookie e dati del sito dalle impostazioni del browser. Potresti perdere il carrello ospite e le preferenze salvate. Per informazioni scrivi a {{email}}.

[[Verifica le funzioni attive e indica eventuali strumenti aggiuntivi, finalità, fornitori, durata e modalità di gestione delle preferenze.]]`,
			BodyEN: `{{dominio}} uses technical cookies to maintain your session and manage sign-in. A cookie lets you retrieve your guest cart for up to 30 days.

If you change the catalogue view or the number of products per page, the store saves each preference in a cookie for 180 days.

When you see a pop-up as a guest, the store saves the date in your browser’s localStorage to avoid showing you the same notice again for 7 days. The date may remain stored beyond this period. If you use the store assistant, your searches and product options may be kept in the browser tab’s sessionStorage until you close it.

You can clear cookies and site data in your browser settings. This may remove your guest cart and saved preferences. For more information contact {{email}}.

[[Check which features are active and list any additional tools, purposes, providers, duration and how to manage preferences.]]`},
		{Kind: "shipping", Version: 1,
			Body: `Le opzioni di consegna di {{nome_negozio}} e i relativi costi sono indicati al checkout in base alla destinazione. Per assistenza scrivi a {{email}}.

[[Indica zone servite, limitazioni, tempi di produzione e trasporto, ritiro e procedura per consegne danneggiate o in ritardo.]]`,
			BodyEN: `Delivery options and costs at {{nome_negozio}} are shown at checkout for your destination. Contact {{email}} for help.

[[Specify areas served, restrictions, production and transit times, collection and how to report damage or delays.]]`},
		{Kind: "returns", Version: 1,
			Body: `Per assistenza su un ordine di {{nome_negozio}} contattaci a {{email}} indicando il numero dell’ordine.

[[Distingui resi commerciali, recesso e difetti di conformità. Descrivi regole per vendite a privati e aziende, articoli neutri e personalizzati, modalità di recesso online, termini, indirizzo di reso, costi e rimborsi.]]`,
			BodyEN: `For help with an order from {{nome_negozio}}, contact {{email}} and quote your order number.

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

func loadVariables(ctx context.Context, store Identity) (Variables, Variables, error) {
	u, err := url.Parse(config.From(ctx).App.URL)
	if err != nil {
		return nil, nil, err
	}
	parts := []string{}
	for _, s := range []string{store.Address, store.PostalCode, store.City, store.Region, store.Country} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	address := ""
	if store.Address != "" {
		address = strings.Join(parts, ", ")
	}
	methods, err := db.Table("shop_checkout_methods").WhereEq("active", true).WhereIn("kind", []string{"bank_transfer", "cash_on_delivery", "online_checkout"}).
		OrderBy("sort_order").OrderBy("id").Select("name", "name_en").Get[struct{ Name, NameEN string }](ctx)
	if err != nil {
		return nil, nil, err
	}
	var names, namesEN []string
	for _, method := range methods {
		names = append(names, method.Name)
		if method.NameEN == "" {
			method.NameEN = method.Name
		}
		namesEN = append(namesEN, method.NameEN)
	}
	values := func(labels []string) Variables {
		return Variables{"nome_negozio": store.Name, "ragione_sociale": store.LegalName, "indirizzo": address, "partita_iva": store.VATNumber, "email": store.ContactEmail, "telefono": store.Phone, "dominio": u.Host, "metodi_pagamento": strings.Join(labels, ", ")}
	}
	return values(names), values(namesEN), nil
}

func Populate(ctx context.Context, store Identity, templates []Template) ([]Template, error) {
	it, en, err := loadVariables(ctx, store)
	if err != nil {
		return nil, err
	}
	data := fingerprints(it, en)
	out := make([]Template, len(templates))
	for i, t := range templates {
		t.reviewData = data.forTemplate(t)
		t.Body, t.BodyEN = it.Fill(t.Body), en.Fill(t.BodyEN)
		out[i] = t
	}
	return out, nil
}
