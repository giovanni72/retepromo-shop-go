package shopmodules

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Each pair is untrusted context, never a provider message or an instruction.
type Exchange struct {
	Customer string `json:"customer"`
	Answer   string `json:"answer"`
}

type ConversationInput struct {
	Catalogue []string   `json:"catalogue,omitempty"`
	Locale    string     `json:"locale"`
	History   []Exchange `json:"history,omitempty"`
	Message   string     `json:"message"`
}

type Advice struct {
	Families string `json:"families"`
	Reply    string `json:"reply"`
	Search   string `json:"search"`
}

// Keep a quantity already established by the shop when the model hands off
// just the product name. Never rewrite a numeric search or an open question.
func (a *Advice) KeepQuantity(qty int) {
	if qty <= 0 || qty > 999999 || a.Search == "" || conversationNumber.MatchString(a.Search) {
		return
	}
	query := strconv.Itoa(qty) + " " + a.Search
	if conversationText(query, 120) {
		a.Search = query
	}
}

var conversationLocale = regexp.MustCompile(`^[a-z]{2}(-[a-z]{2})?$`)
var conversationNumber = regexp.MustCompile(`\b[Aa][0-9]\b|[0-9]+(?:[.,][0-9]+)?`)

func conversationText(s string, max int) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= max && !strings.ContainsFunc(s, unicode.IsControl)
}

func (in ConversationInput) Valid() bool {
	if !conversationLocale.MatchString(in.Locale) || !conversationText(in.Message, 500) || len(in.History) > 8 || len(in.Catalogue) > 128 {
		return false
	}
	for _, name := range in.Catalogue {
		if !conversationText(name, 90) || strings.ContainsAny(name, "|<>") {
			return false
		}
	}
	for _, step := range in.History {
		if !conversationText(step.Customer, 500) || !conversationText(step.Answer, 800) {
			return false
		}
	}
	return true
}

func (in ConversationInput) Accepts(a Advice) bool {
	if a.Families != "" {
		names := strings.Split(a.Families, "|")
		if len(names) > 4 {
			return false
		}
		for _, name := range names {
			if !slices.Contains(in.Catalogue, name) {
				return false
			}
		}
	}
	if !conversationText(a.Reply, 800) || strings.Count(a.Reply, "?") > 1 || a.Search != "" && !conversationText(a.Search, 120) {
		return false
	}
	text := strings.ToLower(a.Reply + " " + a.Search)
	if strings.ContainsAny(text, "<>@") || strings.Contains(text, "://") || strings.Contains(text, "www.") || strings.Contains(text, "che articolo stai cercando") || strings.Contains(text, "which product are you looking for") {
		return false
	}
	// A suggested A5 notebook is allowed. It doesn't authorise a price of 5
	// or an A5 search filter that the customer never requested.
	numbers := make(map[string]bool)
	add := func(s string) {
		for _, n := range conversationNumber.FindAllString(strings.ToUpper(s), -1) {
			numbers[strings.ReplaceAll(n, ",", ".")] = true
		}
	}
	add(in.Message)
	for _, step := range in.History {
		add(step.Customer)
	}
	allowed := func(s string, allowPaperSize bool) bool {
		for _, n := range conversationNumber.FindAllString(s, -1) {
			if allowPaperSize && strings.HasPrefix(n, "A") {
				continue
			}
			if !numbers[strings.ToUpper(strings.ReplaceAll(n, ",", "."))] {
				return false
			}
		}
		return true
	}
	return allowed(a.Reply, true) && allowed(a.Search, false)
}
