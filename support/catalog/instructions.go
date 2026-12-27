package catalog

import (
	"slices"
	"strings"
)

// InstructionTerms shares the catalogue's vocabulary for products and notes.
// Destinations are matched separately by their exact shop label.
func InstructionTerms(text string) string {
	words := " " + categoryWords(text) + " "
	for _, p := range [][2]string{{"cotton", "cotone"}, {"polyester", "poliestere"}, {"tecniche", "tecnica"}, {"tecnici", "tecnica"}, {"tecnico", "tecnica"}, {"impermeabili", "impermeabile"}, {"cappellino", "cappellini"}, {"taccuino", "taccuini"}, {"sciancrate", "sciancrata"}} {
		words = strings.ReplaceAll(words, " "+p[0]+" ", " "+p[1]+" ")
	}
	return strings.TrimSpace(words)
}

type InstructionCriteria struct {
	All  []string `json:"all"`
	Any  []string `json:"any"`
	None []string `json:"none"`
}

func (c InstructionCriteria) Matches(words string) bool {
	for _, term := range c.All {
		if !containsTerm(words, term) {
			return false
		}
	}
	return (len(c.Any) == 0 || containsTerm(words, c.Any...)) && !containsTerm(words, c.None...)
}

// Reject ungrounded conditions instead of silently broadening an assignment.
func GroundCriteria(line string, all, any, none []string) (InstructionCriteria, bool) {
	words := InstructionTerms(line)
	var c InstructionCriteria
	fields := []*[]string{&c.All, &c.Any, &c.None}
	for i, terms := range [][]string{all, any, none} {
		normalized := make([]string, 0, len(terms))
		for _, term := range terms {
			word := InstructionTerms(term)
			if word == "" || !containsTerm(words, word) {
				return c, false
			}
			normalized = append(normalized, word)
		}
		slices.Sort(normalized)
		*fields[i] = slices.Compact(normalized)
	}
	if len(c.Any) == 1 {
		c.All = append(c.All, c.Any[0])
		slices.Sort(c.All)
		c.All = slices.Compact(c.All)
		c.Any = nil
	}
	for _, term := range c.None {
		if slices.Contains(c.All, term) || slices.Contains(c.Any, term) {
			return c, false
		}
	}
	return c, len(c.All)+len(c.Any) > 0
}
