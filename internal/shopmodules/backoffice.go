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

var categoryWhy = regexp.MustCompile(`(?i)(?:perch[éeè]|come mai|per quale motivo|spieg[a-z]*|motivi?|ragion[ei]|why).*(?:categor|abbin|assegn|esclus|scartat|rimast|senz[ae] classific|non (?:li |le )?hai associat|fuori)`)
var categoryReference = regexp.MustCompile(`(?i)\b(quest[ie]|quell[ie]|altr[ie]|esclus[ie]|rimanent[ie]|restant[ie]|scartat[ie]|li hai|le hai|l[’']ultimo lotto)\b`)
var shortFollowUp = regexp.MustCompile(`(?i)^(?:e (?:gli altri|le altre|quelli rimasti)|perch[éeè]|come mai|e questi|e queste)[?!. ]*$`)

func CategoryFollowUp(question string) bool {
	return shortFollowUp.MatchString(question) || (categoryWhy.MatchString(question) && categoryReference.MatchString(question))
}

// For a single-brand question the model occasionally adds unrelated
// status, price or category filters. Preserve the operator's spelling.
var brandQuestion = regexp.MustCompile(`(?i)^(?:perch[éeè]|come mai|per quale motivo) (?:alcuni |i |gli |alcuni dei )?(?:prodotti|articoli) (?:del (?:marchio|brand) |della marca )?([\p{L}\d.'’-]+) (?:sono (?:rimasti |ancora |rimasti ancora )?senza categor(?:ia|ie)|non (?:hanno (?:una |la )?categoria|sono stati (?:assegnati|abbinati)))[?.! ]*$`)

func (p ProductPlan) Grounded(question string) ProductPlan {
	if p.Tool != "search_products" && p.Tool != "help" && p.Tool != "explain_categories" {
		return p
	}
	question = strings.Join(strings.Fields(question), " ")
	if shortFollowUp.MatchString(question) || categoryWhy.MatchString(question) || p.Tool == "explain_categories" {
		p.Tool = "explain_categories"
		if match := brandQuestion.FindStringSubmatch(question); match != nil && p.Brand != "" {
			return ProductPlan{Tool: p.Tool, Brand: match[1]}
		}
		if CategoryFollowUp(question) && p.Brand == "" && p.Model == "" && p.Price == "" && p.Stock == "" && p.Type == "" && !p.MissingImage && !p.MissingPrint && !draftWords.MatchString(question) && !publishedWords.MatchString(question) {
			return ProductPlan{Tool: p.Tool}
		}
		if p.MissingCategory || !strings.Contains(strings.ToLower(question), strings.ToLower(p.Category)) {
			p.Category = ""
		}
		p.MissingCategory = false
		if p.Brand != "" && strings.EqualFold(p.Query, p.Brand) {
			p.Query = ""
		}
	}
	if p.Tool == "help" {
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
