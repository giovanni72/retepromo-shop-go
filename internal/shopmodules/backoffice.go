package shopmodules

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

type AdminPrompt struct {
	Question string `json:"question"`
	Model    string `json:"model"`
}

func (p AdminPrompt) Valid() bool {
	return strings.TrimSpace(p.Question) != "" && utf8.RuneCountInString(p.Question) <= 300 && !strings.ContainsFunc(p.Question, unicode.IsControl) && (p.Model == "" || (AIInput{Model: p.Model}).Valid())
}

// A plan never contains executable queries, paths or product identifiers selected by the model.
type ProductPlan struct {
	Tool            string `json:"tool"`
	Query           string `json:"q"`
	Model           string `json:"model"`
	Brand           string `json:"brand"`
	Category        string `json:"category"`
	Status          string `json:"status"`
	Type            string `json:"type"`
	MissingCategory bool   `json:"missing_category"`
	MissingImage    bool   `json:"missing_image"`
	MissingPrint    bool   `json:"missing_print"`
	Price           string `json:"price"`
	PriceOp         string `json:"price_op"`
	Stock           string `json:"stock"`
	StockOp         string `json:"stock_op"`
}

// Some models assume "published" for any catalogue search. Administrative
// searches include drafts unless the operator explicitly asks for a status.
var draftWords = regexp.MustCompile(`(?i)\b(bozz[ae]|drafts?|disattiv[ioae]|inattiv[ioae]|non pubblicat[ioae]|unpublished|inactive)\b`)
var publishedWords = regexp.MustCompile(`(?i)\b(pubblicat[ioae]|attiv[ioae]|published|active)\b`)
var missingOnly = regexp.MustCompile(`(?i)^(?:(?:mostrami|cerca|trova|elenca|quanti sono|quanti|visualizza) )?(?:tutti )?(?:i |gli )?(?:prodotti|articoli) senza (categoria|categorie|immagine|immagini|foto|codice stampa)[?.!]*$`)

func (p ProductPlan) Grounded(question string) ProductPlan {
	if p.Tool != "search_products" {
		return p
	}
	if match := missingOnly.FindStringSubmatch(strings.ToLower(strings.Join(strings.Fields(question), " "))); match != nil {
		exact := ProductPlan{Tool: p.Tool}
		switch match[1] {
		case "categoria", "categorie":
			exact.MissingCategory = true
		case "codice stampa":
			exact.MissingPrint = true
		default:
			exact.MissingImage = true
		}
		return exact
	}
	switch {
	case draftWords.MatchString(question):
		p.Status = "draft"
	case publishedWords.MatchString(question):
		p.Status = "published"
	default:
		p.Status = ""
	}
	return p
}
