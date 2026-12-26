package catalog

import (
	"slices"
	"strings"
)

// Codes and their descriptions belong to a single catalogue. The code itself
// is an identifier, never a hint about the product or the printing method.
type PrintMatcher struct {
	labels    []printLabel
	learnable map[int64]bool
	examples  map[string]categoryExample
}

type printLabel struct {
	id                          int64
	families, qualifiers, words []string
}

type PrintItem struct {
	Name, Details, Categories string
}

var printFamilies = append(slices.Clone(garmentFamilies),
	"camici", "casacche", "cappellini", "berretti", "bandane", "scaldacollo", "grembiuli", "sinalini", "tute", "salopette", "teli",
	"calendari", "agende", "penne", "matite", "shopper", "borse", "borsoni", "zaini", "tracolle", "astucci", "borracce", "tazze", "ombrelli")

var printSynonyms = map[string]string{
	"sweatshirts": "felpe", "hoodies": "felpe", "shirts": "camicie", "polos": "polo", "tanktop": "canotte",
	"smanicati": "gilet", "smanicate": "gilet", "sweatpant": "pantaloni", "sweatpants": "pantaloni", "pants": "pantaloni", "pantalone": "pantaloni", "pantaloncino": "pantaloncini",
	"windbreaker": "giubbotti", "impermeabili": "giubbotti", "kway": "giubbotti", "giacche": "giubbotti",
	"camice": "camici", "casacca": "casacche", "berretto": "berretti", "cappellino": "cappellini", "cap": "cappellini",
	"bandana": "bandane", "grembiule": "grembiuli", "sinalino": "sinalini", "tuta": "tute", "telo": "teli",
	"pen": "penne", "pens": "penne", "biro": "penne", "pencil": "matite", "abs": "plastica", "plastic": "plastica", "aluminium": "alluminio", "aluminum": "alluminio",
	"shoppers": "shopper", "cotton": "cotone", "polyester": "poliestere", "borsone": "borsoni", "backpack": "zaini", "tracolla": "tracolle", "astuccio": "astucci",
	"borrace": "borracce", "bottle": "borracce", "bottles": "borracce", "mugs": "tazze", "umbrella": "ombrelli",
}

func printWords(text string) string {
	text = " " + categoryWords(text) + " "
	for _, pair := range [][2]string{{"set in", "setin"}, {"tessuto non tessuto", "tnt"}, {"t n t", "tnt"}, {"k way", "giubbotti"}, {"tank top", "canotte"}} {
		text = strings.ReplaceAll(text, " "+pair[0]+" ", " "+pair[1]+" ")
	}
	words := strings.Fields(text)
	for i, w := range words {
		if replacement := printSynonyms[w]; replacement != "" {
			words[i] = replacement
		}
	}
	return strings.Join(words, " ")
}

func familiesIn(text string) []string {
	var found []string
	for word := range strings.FieldsSeq(text) {
		if slices.Contains(printFamilies, word) && !slices.Contains(found, word) {
			found = append(found, word)
		}
	}
	return found
}

func NewPrintMatcher(codes map[int64]string) PrintMatcher {
	m := PrintMatcher{learnable: make(map[int64]bool), examples: make(map[string]categoryExample)}
	for id, name := range codes {
		text := printWords(name)
		if containsTerm(text, "es", "esempio", "solo", "escluso", "esclusi", "tranne", "eccetto", "senza", "non", "generica", "generico") {
			continue
		}
		label := printLabel{id: id, families: familiesIn(text), words: strings.Fields(concept(text))}
		if len(label.families) == 0 && !containsTerm(text, "uomo", "donna", "bambino", "cotone", "tnt", "plastica", "poliestere", "metallo", "alluminio", "ricamo", "serigrafia", "digitale", "sublimazione") {
			m.learnable[id] = true
		}
		for _, word := range label.words {
			if !slices.Contains(label.families, word) {
				label.qualifiers = append(label.qualifiers, word)
			}
		}
		m.labels = append(m.labels, label)
	}
	return m
}

func (item PrintItem) signals() (string, string, string) {
	title, body, categories := printWords(item.Name), printWords(item.Details), printWords(item.Categories)
	title = strings.ReplaceAll(" "+title+" ", " polo camicie ", " polo ")
	text := title + " " + body + " " + categories
	if containsTerm(title, "campionatura", "campionario", "accessori", "portacellulare", "portachiavi", "confezione regalo") || strings.HasPrefix(body, "portacellulare ") || strings.HasPrefix(body, "porta cellulare ") || containsTerm(body, "a forma di", "non stampabile", "non personalizzabile") ||
		containsTerm(title, "custodia per", "ricambio", "refill", "tappo", "coperchio", "supporto per", "porta borracce", "portaborraccia", "portaborracce", "scatola", "confezione per", "bib", "bavaglino", "set", "kit", "astuccio per", "accessori per") {
		return "", text, "Accessorio o set da verificare"
	}
	// A supplier's "vest" can be an athletic tank top. The actual garment
	// described in the sheet takes precedence over that ambiguous English word.
	if containsTerm(title, "gilet") && containsTerm(body, "canotte") {
		return "canotte", text, ""
	}
	for _, source := range []string{title, body, categories} {
		families := familiesIn(source)
		if len(families) == 0 {
			continue
		}
		if len(families) == 1 {
			return families[0], text, ""
		}
		if slices.Contains(families, "gilet") && len(families) == 2 && containsTerm(source, "softshell", "pile", "giubbotti") {
			return "gilet", text, ""
		}
		if len(families) == 2 && containsTerm(source, "giubbotti") && containsTerm(source, "softshell", "pile", "felpe") {
			if families[0] == "giubbotti" {
				return families[1], text, ""
			}
			return families[0], text, ""
		}
		return "", text, "Tipologie diverse nella scheda"
	}
	return "", text, ""
}

func printExampleKey(item PrintItem, family, text string) string {
	if family == "" {
		return "name:" + exampleTitle(printWords(item.Name))
	}
	if family == "shopper" || family == "penne" || family == "matite" || family == "calendari" {
		for _, w := range []string{"plastica", "alluminio", "metallo", "legno", "tnt", "cotone", "poliestere", "carta", "tavolo", "parete"} {
			if containsTerm(text, w) {
				family += " " + w
			}
		}
	}
	return family
}

func (m PrintMatcher) Learn(item PrintItem, code int64) {
	family, text, reason := item.signals()
	if reason != "" {
		return
	}
	key := printExampleKey(item, family, text)
	if key == "name:" {
		return
	}
	ex := m.examples[key]
	if ex.count == 0 {
		ex.id = code
	} else if ex.id != code {
		ex.id = 0
	}
	ex.count++
	m.examples[key] = ex
}

func (label printLabel) score(family, text string) int {
	if len(label.families) == 0 {
		if len(label.words) == 0 {
			return 0
		}
		for _, w := range label.words {
			if len(w) < 3 || !containsTerm(text, w) || containsTerm("uomo donna bambino cotone plastica poliestere metallo alluminio stampa ricamo logo personalizzazione abbigliamento tessile", w) {
				return 0
			}
		}
		return len(label.words)
	}
	if !slices.Contains(label.families, family) {
		return 0
	}
	// Materials separated by a slash are alternatives. Other qualifiers
	// (e.g. calendar format, sleeve length) must each be supported.
	materials, materialMatch := 0, false
	for _, w := range label.qualifiers {
		switch w {
		case "cotone", "poliestere", "tnt", "carta", "legno", "plastica", "metallo", "alluminio", "acciaio":
			materials++
			materialMatch = materialMatch || containsTerm(text, w)
		default:
			if !containsTerm(text, w) {
				return 0
			}
		}
	}
	if materials > 0 && !materialMatch {
		return 0
	}
	return 2 + len(label.qualifiers) - max(materials-1, 0)
}

func (m PrintMatcher) Match(item PrintItem) (int64, string) {
	family, text, reason := item.signals()
	if reason != "" {
		return 0, reason
	}
	var id int64
	best := 0
	for _, label := range m.labels {
		score := label.score(family, text)
		if score > best {
			best, id = score, label.id
		} else if score == best {
			id = 0
		}
	}
	ex := m.examples[printExampleKey(item, family, text)]
	if best <= 2 && ex.count >= 2 && (ex.id == 0 || id != 0 && ex.id != id) {
		return 0, "Esempi e descrizioni discordanti nel catalogo"
	}
	if best > 0 && id == 0 {
		return 0, "Più codici compatibili nel catalogo"
	}
	if id != 0 {
		if family != "" {
			detail := family
			if family == "tshirt" {
				detail = "T-shirt"
			}
			return id, "Tipologia riconosciuta · " + detail
		}
		return id, "Corrispondenza con la descrizione del codice stampa"
	}
	// Do not extend an explicitly restricted code (e.g. Polo donna)
	// to a different cut or material based on family-level examples.
	if ex.count >= 2 && m.learnable[ex.id] {
		return ex.id, "Articoli simili già abbinati in questo catalogo"
	}
	return 0, "Nessun codice stampa univoco nella scheda"
}
