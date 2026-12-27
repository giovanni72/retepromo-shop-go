package catalog

import (
	"slices"
	"strings"
)

// Each preview builds its vocabulary from just one catalogue. A concept can
// be expressed by a leaf or split over several levels in any order.
type CategoryMatcher struct {
	paths    map[string][]int64
	labels   []categoryLabel
	examples map[string]categoryExample
	eligible map[int64]string
}

const CheckGarmentAudience = "Verifica il destinatario del capo"

// Require the two cuts of the same garment, with no other unresolved choice.
func (m CategoryMatcher) MenswearFallback(name, details string) int64 {
	title, body := categoryWords(name), categoryWords(details)
	text := title + " " + body
	if len(audiences(text)) != 0 || containsTerm(text,
		"unisex", "baby", "bebe", "bebè", "neonati", "neonato", "neonata", "neonate", "bimba", "bimbe", "infanzia",
		"infant", "infants", "child", "toddler", "toddlers", "newborn", "newborns", "teen", "teens",
		"femmina", "femminili", "female", "sciancrata", "sagomata") {
		return 0
	}
	keys, reason := productCategoryKeys(title, body)
	if reason != "" || len(keys) != 1 || !containsTerm(keys[0], garmentFamilies...) {
		return 0
	}
	if len(m.paths[concept(keys[0])]) != 0 || len(m.paths[concept(keys[0]+" unisex")]) != 0 {
		return 0
	}
	men, women := m.paths[concept(keys[0]+" uomo")], m.paths[concept(keys[0]+" donna")]
	if len(men) != 1 || len(women) != 1 || men[0] == women[0] {
		return 0
	}
	male, female := m.eligible[men[0]], m.eligible[women[0]]
	if len(audiences(male)) != 1 || len(audiences(female)) != 1 || concept(male+" donna") != concept(female+" uomo") {
		return 0
	}
	return men[0]
}

type categoryLabel struct {
	id     int64
	name   string
	terms  []string
	branch []string
}

type categoryExample struct {
	id    int64
	count int
}

func concept(text string) string {
	var words []string
	for word := range strings.FieldsSeq(text) {
		switch word {
		case "a", "al", "da", "di", "e", "in", "per", "con", "del", "della", "il", "la", "le", "lo", "gli", "i":
			continue
		}
		words = append(words, word)
	}
	slices.Sort(words)
	return strings.Join(slices.Compact(words), " ")
}

func NewCategoryMatcher(leaves []CategoryLeaf) CategoryMatcher {
	m := CategoryMatcher{
		paths:    make(map[string][]int64),
		examples: make(map[string]categoryExample),
		eligible: make(map[int64]string),
	}
	for _, leaf := range leaves {
		path := categoryWords(leaf.Path)
		m.eligible[leaf.ID] = path
		name := categoryWords(leaf.Name)
		parents := strings.Split(leaf.Path, " / ")
		audience := audiences(path)
		if len(audience) == 1 && len(audiences(name)) == 0 && name != "prima infanzia" {
			name += " " + audience[0]
		}
		m.labels = append(m.labels, categoryLabel{
			id: leaf.ID, name: name, terms: strings.Fields(concept(name)), branch: strings.Fields(concept(path)),
		})
		key := name
		for i := len(parents) - 1; i >= 0; i-- {
			k := concept(key)
			if k != "" && !slices.Contains(m.paths[k], leaf.ID) {
				m.paths[k] = append(m.paths[k], leaf.ID)
			}
			if i > 0 {
				key = categoryWords(parents[i-1]) + " " + key
			}
		}
	}
	return m
}

// A unique full label may appear anywhere in the title. Parent terms
// disambiguate identical names without assuming a fixed level or order.
func (m CategoryMatcher) localLabel(title string) (int64, string) {
	terms := strings.Fields(concept(title))
	var id int64
	var best int
	var name string
	for _, label := range m.labels {
		if len(label.terms) == 0 || len(label.terms) > len(terms) {
			continue
		}
		distinct := false
		for _, word := range label.terms {
			if !slices.Contains(terms, word) {
				distinct = false
				break
			}
			switch word {
			case "uomo", "donna", "bambino", "manica", "corta", "lunga", "zip", "cappuccio", "cotone", "tnt", "plastica", "metallo", "poliestere", "carta":
			default:
				distinct = distinct || len(word) >= 3
			}
		}
		if !distinct {
			continue
		}
		score := len(label.terms)
		for _, word := range label.branch {
			if slices.Contains(terms, word) {
				score++
			}
		}
		if score > best {
			best, id, name = score, label.id, label.name
		} else if score == best {
			id = 0
		}
	}
	return id, name
}

func variantColour(word string) bool {
	switch word {
	case "blu", "nero", "nera", "bianco", "bianca", "rosso", "rossa", "verde", "giallo", "gialla", "grigio", "grigia", "azzurro", "azzurra", "black", "white", "red", "blue", "green":
		return true
	}
	return false
}

// Compare variants of the same item, retaining model numbers, materials
// and distinguishing attributes. Shared words alone are insufficient.
func exampleTitle(title string) string {
	var words []string
	for word := range strings.FieldsSeq(title) {
		if !variantColour(word) {
			words = append(words, word)
		}
	}
	return strings.Join(words, " ")
}

// ExampleGroup narrows the database sample before reading descriptions.
func ExampleGroup(name string) string {
	title := categoryWords(name)
	for _, word := range exampleFamilies {
		if containsTerm(title, word) {
			return word
		}
	}
	return exampleTitle(title)
}

var exampleFamilies = append(slices.Clone(garmentFamilies), "penne", "shopper", "zaini", "borse", "sacche")

func exampleKey(title string, keys []string) string {
	base := exampleTitle(title)
	if len(base) < 3 {
		return ""
	}
	return base + "|" + strings.Join(keys, "|")
}

// Conflicting local examples invalidate the suggestion, independently of
// the order of the categories and the order in which examples are read.
func (m CategoryMatcher) Learn(name, details string, category int64) {
	if _, ok := m.eligible[category]; !ok {
		return
	}
	title := categoryWords(name)
	keys, reason := productCategoryKeys(title, categoryWords(details))
	key := exampleKey(title, keys)
	if reason != "" || key == "" {
		return
	}
	m.remember(key, category)
	if len(keys) == 1 && strings.Contains(keys[0], " ") {
		m.remember(keys[0], category)
	}
}

func (m CategoryMatcher) remember(key string, category int64) {
	ex := m.examples[key]
	if ex.count == 0 {
		ex.id = category
	} else if ex.id != category {
		ex.id = 0
	}
	ex.count++
	m.examples[key] = ex
}

// Match returns only an unambiguous set of local leaves. Empty results require manual review.
func (m CategoryMatcher) Match(name, details string) ([]int64, string) {
	title, body := categoryWords(name), categoryWords(details)
	keys, reason := productCategoryKeys(title, body)
	if reason != "" {
		return nil, reason
	}
	ex := m.examples[exampleKey(title, keys)]
	if ex.count == 0 && len(keys) == 1 && m.examples[keys[0]].count >= 2 {
		ex = m.examples[keys[0]]
	}
	if ex.count > 0 {
		if ex.id == 0 {
			return nil, "Esempi discordanti nel catalogo"
		}
		path := m.eligible[ex.id]
		if audience := audiences(path); len(audience) == 1 && len(audiences(title+" "+body)) > 0 && !containsTerm(title+" "+body, audience[0]) {
			return nil, "Verifica il destinatario nel nuovo percorso"
		}
		for word := range strings.FieldsSeq(path) {
			if variantColour(word) && !containsTerm(title+" "+body, word) {
				return nil, "Verifica il colore della categoria"
			}
		}
		return []int64{ex.id}, "Articolo simile già abbinato in questo catalogo"
	}
	if !slices.ContainsFunc(keys, func(key string) bool { return len(m.paths[concept(key)]) != 0 }) {
		if id, label := m.localLabel(title); id != 0 {
			return []int64{id}, "Riscontro nel catalogo · " + label
		}
		if len(keys) == 0 {
			return nil, "Nessuna categoria univoca nel catalogo"
		}
	}
	// A conventional adult cut can use the men's branch only after
	// checking this shop's examples and unisex or generic paths.
	if len(keys) == 1 && len(m.paths[concept(keys[0])]) == 0 && (keys[0] == "tshirt" || strings.HasPrefix(keys[0], "tshirt manica ")) {
		text := title + " " + body
		if containsTerm(text, "adults", "adult", "adulto", "adulti", "classic", "classica", "classico", "regular fit", "taglio dritto") &&
			!containsTerm(text, "unisex", "sciancrato", "sciancrata", "sagomata", "slim", "fitted", "bebe", "neonati", "baby", "infant", "junior", "teen", "youth", "kids", "bambino", "donna", "femminile", "women", "girl", "girls", "ragazze") {
			target := strings.Replace(keys[0], "tshirt", "tshirt uomo", 1)
			if matches := m.paths[concept(target)]; len(matches) == 1 {
				return slices.Clone(matches), "T-shirt adulta di taglio standard · proposta linea uomo"
			}
		}
	}
	var ids []int64
	for _, key := range keys {
		found := m.paths[concept(key)]
		if len(found) != 1 {
			if containsTerm(key, garmentFamilies...) && len(audiences(key)) == 0 {
				return nil, CheckGarmentAudience
			}
			if containsTerm(key, "polo", "tshirt", "camicie") && !containsTerm(key, "manica") {
				return nil, "Verifica la lunghezza della manica"
			}
			return nil, "Categoria assente o ambigua · " + key
		}
		ids = append(ids, found[0])
	}
	return CategorySet(ids, nil), "Riscontro · " + strings.Join(keys, ", ")
}
