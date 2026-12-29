package products

import (
	"regexp"
	"strconv"
	"strings"

	"app/internal/shopmodules"
)

// Only the customer's words can set the financial limits of a recommendation.
type shoppingBrief struct {
	Quantity               int
	Unit, Total            int64
	HasUnit, HasTotal      bool
	Printed, Net, Shipping bool
	Color, Size            string
	Technique, Position    string
	Gifts                  bool
	Maximize, WantsMaximum bool
	Recipient              string
	BottleMaterial         string
	Occasion               string
	Excluded               []string
}

var (
	bottleChoice     = regexp.MustCompile(`\b(?:borracc(?:ia|e) (?:termic(?:a|he) )?(?:(?:in |d['’]))?|^(?:e |invece )?in )(acciaio|alluminio|vetro|plastica)\b`)
	steelGrade       = regexp.MustCompile(`\bacciaio (?:inox )?(?:304|316)\b`)
	countQuestion    = regexp.MustCompile(`\b(?:quant[ie](?: [\pL-]+){0,7} (?:posso|ci stanno|riesco|ottengo|prendo|compro|acquisto|faccio|vengono|entrano|rientrano)|(?:numero|quantità) massim[ao]|how many|maximum quantity|quantité maximale|maximale menge|cantidad máxima)\b|(?:massimizza la quantità|massima quantità|più pezzi possibili|maximi[sz]e quantity)`)
	totalContext     = regexp.MustCompile(`\b(?:dispongo di|spendere|spesa|a disposizione|budget)\b|(?:^|\s)(?:con|ho|with)\s*$`)
	clients          = regexp.MustCompile(`\b(?:clienti|partner|customers|clients|kunden|clientes)\b`)
	moneySpaces      = strings.NewReplacer("\u00a0", " ", "\u202f", " ")
	shippingExcluded = regexp.MustCompile(`(?:spedizione esclusa|senza spedizione|shipping excluded|livraison non comprise|versand nicht enthalten|envío no incluido)`)
	giftRequest      = regexp.MustCompile(`\b(?:gadget|omagg[io]|regal[oi]|regalare)\b`)
	eventRequest     = regexp.MustCompile(`\b(?:fier[ae]|congress[oi]|convegn[io]|stand|event[oi]|trade fair|trade show|events?|salon professionnel|messe|feria)\b`)
	officeRequest    = regexp.MustCompile(`\b(?:ufficio|office|bureau|büro|oficina)\b`)
	teamRequest      = regexp.MustCompile(`\b(?:collaborator[ie]|dipendenti|team|staff|employees|l[’\x27]équipe|equipo)\b`)
	removeBudget     = regexp.MustCompile(`\b(?:senza (?:limiti di )?budget|rimuovi (?:il )?budget|remove (?:the )?budget|no budget limit|supprimer le budget|budget entfernen|quitar el presupuesto)\b`)
	printTechnique   = regexp.MustCompile(`\b(?:ricamo|serigrafia(?: [1-9] color[ei])?|stampa digitale|dtf|sublimazione|laser|monocolore|quadricromia|stampa uv)\b`)
	printPosition    = regexp.MustCompile(`\b(?:lato cuore|lato destro|fronte|retro|manica (?:sinistra|destra)|sottocollo)\b`)
	printColor       = regexp.MustCompile(`\b(?:logo|marchio|stampa|ricamo) +(?:(?:in|di colore) +)?[\pL]+\b`)
	sizeRequest      = regexp.MustCompile(`\b(?:taglia|tg\.?|size)\s*(x{0,3}[ls]|m|[2-6]xl|\d{2})\b`)
	moneyPattern     = regexp.MustCompile(`(?:[0-9]{1,8}(?:[.,][0-9]{1,2})? *(?:€|eur(?:o|os)?\b)|€ *[0-9]{1,8}(?:[.,][0-9]{1,2})?)`)
	moneyValue       = regexp.MustCompile(`[0-9]+(?:[.,][0-9]+)?`)
	overall          = regexp.MustCompile(`\b(?:in tutto|in totale|total[ei]?|complessiv[oa]|budget totale|altogether|overall|insgesamt|gesamtbudget)\b`)
	perItem          = regexp.MustCompile(`\b(?:al? pezz[oi]|a testa|cad(?:aun[oa])?|ciascun[oa]|ognun[oa]|unitari[oa]|l['’ ]un[oa]|per (?:pezzo|persona|omaggio|articolo|unit|item)|each|pro stück|por unidad|par pièce)\b`)
	amount           = regexp.MustCompile(`\b([0-9]{1,6}) *(?:pz|pezz[oi]|articol[oi]|gadget|unità|regali|omaggi|ospiti|persone|partecipanti|clienti|visitatori|soci|invitati|iscritti|dipendenti|volontari|pcs|pieces|pièces|guests|piezas|stück)\b`)
	simpleAmount     = regexp.MustCompile(`\b([0-9]{1,6})\b`)
	notCount         = regexp.MustCompile(`\b[0-9]+ *(?:color[ei]|giorni|ml|cl|litri|mm|cm|gr|kg|g|mesi|anni|ore|days|gennaio|febbraio|marzo|aprile|maggio|giugno|luglio|agosto|settembre|ottobre|novembre|dicembre)\b`)
	plainGoods       = regexp.MustCompile(`\b(?:neutr[aeoi]|(?:senza|niente|togli|rinuncio al) (?:(?:il|la) )?(?:stampa|personalizzazione|logo)|non personalizzat[aeoi]|plain|unprinted|without printing|sans impression|ohne druck|sin impresión)\b`)
	printedGoods     = regexp.MustCompile(`\b(?:logo|logotipo|marchio|personalizz\w*|stamp[ae]|stampat[aeoi]|ricam\w*|serigraf\w*|printed|printing|personalised|impression|druck|impresión)\b`)
	excludedProduct  = regexp.MustCompile(`\b(?:senza|niente|no|escludiamo|escludi|non voglio|evita|tranne|except|without) +(?:(?:le|la|i|gli|il|lo|delle|dei) +)?([\pL-]{4,})`)
)

// A model may choose a family without producing a search query. Keep explicit
// variant constraints in that case too, without using the colour of the artwork.
func itemColor(text string) string {
	var color string
	for _, word := range strings.Fields(normalizedPhrase(printColor.ReplaceAllString(text, " "))) {
		switch word {
		case "bianca", "bianche", "bianchi", "bianco", "white":
			color = "white"
		case "nero", "neri", "nere", "nera", "black":
			color = "black"
		case "grigio", "grigia", "grigie", "grigi", "grey", "gray":
			color = "grey"
		case "beige":
			color = "beige"
		case "marrone", "marroni", "brown":
			color = "brown"
		case "rosso", "rossa", "rosse", "rossi", "red":
			color = "red"
		case "rosa", "pink":
			color = "pink"
		case "arancione", "arancioni", "orange":
			color = "orange"
		case "giallo", "gialli", "gialle", "gialla", "yellow":
			color = "yellow"
		case "verde", "verdi", "green":
			color = "green"
		case "azzurro", "azzurri", "azzurra", "azzurre", "celeste", "celesti":
			color = "light-blue"
		case "blu", "blue":
			color = "blue"
		case "viola", "purple":
			color = "purple"
		case "multicolore", "multicolori":
			color = "multi"
		}
	}
	return color
}

func shoppingNeeds(in shopmodules.ConversationInput) shoppingBrief {
	var b shoppingBrief
	read := func(raw string) {
		text := strings.ToLower(shopmodules.GroupedAmounts(moneySpaces.Replace(raw), in.Locale))
		if strings.Contains(text, "nuovo progetto") || strings.Contains(text, "ricominciamo") {
			b = shoppingBrief{}
		}
		b.Gifts = b.Gifts || giftRequest.MatchString(text)
		maximize := countQuestion.MatchString(text)
		if choice := bottleChoice.FindStringSubmatch(text); choice != nil {
			b.BottleMaterial = choice[1]
		} else if strings.Contains(text, "qualsiasi materiale") || strings.Contains(text, "materiale indifferente") {
			b.BottleMaterial = ""
		}
		switch {
		case clients.MatchString(text):
			b.Recipient = "clients"
		case teamRequest.MatchString(text):
			b.Recipient = "team"
		}
		switch {
		case eventRequest.MatchString(text):
			b.Occasion = "event"
		case officeRequest.MatchString(text):
			b.Occasion = "office"
		case teamRequest.MatchString(text):
			b.Occasion = "team"
		}
		if removeBudget.MatchString(text) {
			b.Unit, b.Total, b.HasUnit, b.HasTotal, b.Net = 0, 0, false, false, false
		}
		if color := itemColor(text); color != "" {
			b.Color = color
		}
		if strings.Contains(text, "qualsiasi colore") || strings.Contains(text, "colore indifferente") {
			b.Color = ""
		}
		if size := sizeRequest.FindStringSubmatch(text); size != nil {
			b.Size = size[1]
		}
		if choice := printTechnique.FindString(text); choice != "" {
			b.Printed, b.Technique = true, choice
		}
		if choice := printPosition.FindString(text); choice != "" {
			b.Printed, b.Position = true, choice
		}
		if plainGoods.MatchString(text) {
			b.Printed = false
			b.Technique, b.Position = "", ""
		} else if printedGoods.MatchString(text) {
			b.Printed = true
		}
		if strings.Contains(text, "iva esclusa") || strings.Contains(text, "+ iva") {
			b.Net = true
		} else if strings.Contains(text, "iva inclusa") {
			b.Net = false
		}
		if strings.Contains(text, "spedizione inclusa") || strings.Contains(text, "inclusa la spedizione") || strings.Contains(text, "incluso il trasporto") {
			b.Shipping = true
		}
		if shippingExcluded.MatchString(text) {
			b.Shipping = false
		}
		for _, match := range excludedProduct.FindAllStringSubmatch(text, -1) {
			if !printedGoods.MatchString(match[1]) && match[1] != "spedizione" && match[1] != "budget" && match[1] != "limiti" {
				b.Excluded = append(b.Excluded, strings.TrimRight(match[1], "aeio"))
			}
		}
		last := 0
		prices := moneyPattern.FindAllStringIndex(text, -1)
		for i, span := range prices {
			price := text[span[0]:span[1]]
			end := len(text)
			if i+1 < len(prices) {
				end = prices[i+1][0]
			}
			before, after := text[last:span[0]], text[span[1]:end]
			last = span[1]
			value := strings.ReplaceAll(moneyValue.FindString(price), ",", ".")
			whole, fraction, _ := strings.Cut(value, ".")
			cents, _ := strconv.ParseInt(whole+(fraction + "00")[:2], 10, 64)
			total := overall.MatchString(before) || overall.MatchString(after)
			if !perItem.MatchString(after) && (total || !perItem.MatchString(before) && (maximize || totalContext.MatchString(before))) {
				b.Total, b.HasTotal = cents, true
			} else {
				b.Unit, b.HasUnit = cents, true
			}
		}
		rest := notCount.ReplaceAllString(moneyPattern.ReplaceAllString(sizeRequest.ReplaceAllString(text, " "), " "), " ")
		rest = steelGrade.ReplaceAllString(rest, " ")
		if maximize {
			b.Quantity = 0
			b.WantsMaximum = true
		} else if match := amount.FindStringSubmatch(rest); match != nil {
			b.Quantity, _ = strconv.Atoi(match[1])
		} else if hits := simpleAmount.FindAllString(rest, -1); len(hits) == 1 && !strings.ContainsAny(rest, "/%") {
			b.Quantity, _ = strconv.Atoi(hits[0])
		}
		if b.Quantity > 0 || removeBudget.MatchString(text) {
			b.WantsMaximum = false
		}
		b.Maximize = b.HasTotal && b.Quantity == 0
	}
	for _, turn := range in.History {
		read(turn.Customer)
	}
	read(in.Message)
	return b
}

func (b shoppingBrief) budget() bool { return b.HasUnit || b.HasTotal }

func (b shoppingBrief) accepts(net, gross int64, qty int) bool {
	value := gross
	if b.Net {
		value = net
	}
	return !b.Shipping && (!b.HasUnit || value <= b.Unit*int64(qty)) && (!b.HasTotal || value <= b.Total)
}
