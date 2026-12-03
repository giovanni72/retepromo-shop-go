package customerfields

import (
	"fmt"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/validation"

	"app/models"
)

var requiredCountries = map[string][]string{
	"shipping_postal": {"IT", "DE", "FR", "ES", "AT", "CH", "AU", "US", "CA", "GB"},
	"billing_postal":  {"IT", "DE", "FR", "ES", "AT", "CH", "AU", "US", "CA", "GB"},
	"shipping_region": {"IT", "US", "CA", "AU"},
	"billing_region":  {"IT", "US", "CA", "AU"},
	"tax_id":          {"IT"},
	"recipient_code":  {"IT"},
	"pec":             {"IT"},
}

func FormProps(p Policy, scope Scope, kind models.CustomerType) map[string]any {
	return map[string]any{
		"fields": Fields(scope), "modes": p.Choices(scope)[kind],
		"countries": Countries(), "requiredCountries": requiredCountries,
	}
}

// Values excludes hidden fields from the write so a policy change preserves stored data.
func (p Policy) Values(scope Scope, kind models.CustomerType, input map[string]string) (db.Values, validation.Errors) {
	country := strings.ToUpper(strings.TrimSpace(input[string(scope)+"_country"]))
	values := db.Values{}
	var errors validation.Errors
	for _, field := range Fields(scope) {
		mode := p.mode(field, kind)
		if mode == Hidden {
			continue
		}
		raw, submitted := input[field.Name]
		value := strings.TrimSpace(raw)
		if only, limited := requiredCountries[field.Name]; limited {
			if mode == Required && !slices.Contains(only, country) {
				mode = Optional
			}
		}
		if value == "" {
			if mode == Required {
				errors.Add(field.Name, "Compila questo campo.")
			}
			if !submitted {
				continue
			}
		} else if utf8.RuneCountInString(value) > field.MaxLength {
			errors.Add(field.Name, fmt.Sprintf("Usa al massimo %d caratteri.", field.MaxLength))
		} else {
			normalized, message := normalize(field.Name, country, value)
			if message != "" {
				errors.Add(field.Name, message)
			}
			value = normalized
		}
		values[field.Name] = value
	}
	return values, errors
}

var (
	phoneFormat   = regexp.MustCompile(`^[+()0-9 .-]+$`)
	italianRegion = regexp.MustCompile(`^[A-Z]{2}$`)
	fiscalID      = regexp.MustCompile(`^[A-Z]{6}[0-9LMNPQRSTUV]{2}[ABCDEHLMPRST][0-9LMNPQRSTUV]{2}[A-Z][0-9LMNPQRSTUV]{3}[A-Z]$`)
	digits        = regexp.MustCompile(`^[0-9]+$`)
	foreignVAT    = regexp.MustCompile(`^[A-Z0-9 ./-]+$`)
	invoiceCode   = regexp.MustCompile(`^[A-Z0-9]{7}$`)
	postalUS      = regexp.MustCompile(`^[0-9]{5}(-[0-9]{4})?$`)
	postalCA      = regexp.MustCompile(`^[A-Z][0-9][A-Z] ?[0-9][A-Z][0-9]$`)
	postalGB      = regexp.MustCompile(`^[A-Z0-9 ]+$`)
)

func normalize(name, country, value string) (string, string) {
	if strings.ContainsFunc(value, func(r rune) bool {
		return unicode.IsControl(r) && !(name == "delivery_notes" && (r == '\n' || r == '\r'))
	}) {
		return value, "Rimuovi i caratteri non validi."
	}
	switch name {
	case "phone", "account_phone":
		count := 0
		for _, char := range value {
			if char >= '0' && char <= '9' {
				count++
			}
		}
		if !phoneFormat.MatchString(value) || count < 7 || count > 15 {
			return value, "Inserisci un numero di telefono valido."
		}
	case "shipping_country", "billing_country":
		value = strings.ToUpper(value)
		if !slices.Contains(countries, value) {
			return value, "Seleziona un paese valido."
		}
	case "shipping_postal", "billing_postal":
		value = strings.ToUpper(value)
		if !validPostal(country, value) {
			return value, "Inserisci un codice postale valido per il paese scelto."
		}
	case "shipping_region", "billing_region":
		value = strings.ToUpper(value)
		if country == "IT" && !italianRegion.MatchString(value) {
			return value, "Inserisci la sigla di due lettere della provincia."
		}
	case "vat_id":
		value = strings.ToUpper(value)
		if country == "IT" {
			value = strings.TrimPrefix(value, "IT")
		}
		if !foreignVAT.MatchString(value) || (country == "IT" && !validVAT(value)) {
			return value, "Inserisci una partita IVA valida."
		}
	case "tax_id":
		value = strings.ToUpper(value)
		if country == "IT" && !validTaxID(value) {
			return value, "Inserisci un codice fiscale valido."
		}
	case "recipient_code":
		value = strings.ToUpper(value)
		if !invoiceCode.MatchString(value) {
			return value, "Inserisci un codice destinatario di sette caratteri."
		}
	case "pec":
		address, err := mail.ParseAddress(value)
		if err != nil || address.Address != value {
			return value, "Inserisci un indirizzo PEC valido."
		}
	}
	return value, ""
}

func validPostal(country, postal string) bool {
	switch country {
	case "IT", "DE", "FR", "ES":
		return len(postal) == 5 && digits.MatchString(postal)
	case "AT", "CH", "AU":
		return len(postal) == 4 && digits.MatchString(postal)
	case "US":
		return postalUS.MatchString(postal)
	case "CA":
		return postalCA.MatchString(postal)
	case "GB":
		return postalGB.MatchString(postal)
	}
	return true
}

func validVAT(value string) bool {
	if len(value) != 11 || !digits.MatchString(value) || value == "00000000000" {
		return false
	}
	sum := 0
	for i, char := range []byte(value) {
		digit := int(char - '0')
		if i%2 == 1 {
			digit *= 2
			if digit > 9 {
				digit -= 9
			}
		}
		sum += digit
	}
	return sum%10 == 0
}

func validTaxID(value string) bool {
	if len(value) == 11 {
		return validVAT(value)
	}
	if !fiscalID.MatchString(value) {
		return false
	}
	odd := [...]int{1, 0, 5, 7, 9, 13, 15, 17, 19, 21, 2, 4, 18, 20, 11, 3, 6, 8, 12, 14, 16, 10, 22, 25, 24, 23}
	sum := 0
	for i, char := range []byte(value[:15]) {
		n := int(char - 'A')
		if char <= '9' {
			n = int(char - '0')
		}
		if i%2 == 0 {
			n = odd[n]
		}
		sum += n
	}
	return sum%26 == int(value[15]-'A')
}
