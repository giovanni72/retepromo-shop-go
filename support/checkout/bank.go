package checkout

import (
	"regexp"
	"strings"
	"unicode"
)

type BankDetails struct {
	Beneficiary string `json:"beneficiary"`
	IBAN        string `json:"iban"`
	BIC         string `json:"bic"`
}

func (bank BankDetails) valid() bool {
	return strings.TrimSpace(bank.Beneficiary) != "" && ValidIBAN(bank.IBAN) && (bank.BIC == "" || ValidBIC(bank.BIC))
}

func NormalizeBankCode(value string) string {
	return strings.Map(func(char rune) rune {
		if unicode.IsSpace(char) {
			return -1
		}
		if char >= 'a' && char <= 'z' {
			return char - ('a' - 'A')
		}
		return char
	}, value)
}

var bicFormat = regexp.MustCompile(`^[A-Z0-9]{4}[A-Z]{2}[A-Z0-9]{2}([A-Z0-9]{3})?$`)

func ValidBIC(value string) bool { return bicFormat.MatchString(value) }

func ValidIBAN(value string) bool {
	if len(value) < 4 || len(value) > 34 {
		return false
	}
	format, known := ibanFormats[value[:2]]
	if !known || len(value) != len(format)+2 {
		return false
	}
	for i := range len(format) {
		char := value[i+2]
		digit := char >= '0' && char <= '9'
		letter := char >= 'A' && char <= 'Z'
		switch format[i] {
		case 'n':
			if !digit {
				return false
			}
		case 'a':
			if !letter {
				return false
			}
		case 'c':
			if !digit && !letter {
				return false
			}
		}
	}
	// A remainder of one is also possible with out-of-range check digits.
	if check := int(value[2]-'0')*10 + int(value[3]-'0'); check < 2 || check > 98 {
		return false
	}
	remainder := 0
	for i := range len(value) {
		char := value[(i+4)%len(value)]
		if char >= '0' && char <= '9' {
			remainder = (remainder*10 + int(char-'0')) % 97
		} else {
			remainder = (remainder*100 + int(char-'A') + 10) % 97
		}
	}
	return remainder == 1
}
