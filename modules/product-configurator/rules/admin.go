package rules

import (
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	p "app/internal/configprotocol"
	"app/support/catalog"
)

func money(input string) (int64, bool) {
	if input == "" {
		return 0, true
	}
	cents, ok := catalog.PriceCents(input)
	return cents, ok && cents <= 99999999
}

func validate(in p.Request, out *p.Result) {
	invalid := func(field, msg string) { out.Issue = &p.Issue{Field: field, Message: msg} }
	switch d := in.Operation; d {
	case "matrix":
		if in.Matrix == nil {
			invalid("rates", "Listino mancante.")
			return
		}
		f := in.Matrix
		guaranteed, ok := money(f.Guaranteed)
		if !ok || f.GuaranteedQuantity < 0 || f.GuaranteedQuantity > catalog.MaxQuantity || (guaranteed == 0) != (f.GuaranteedQuantity == 0) {
			invalid("guaranteed", "Per il minimo garantito indica sia quantità sia importo, oppure lascia entrambi a zero.")
			return
		}
		if f.Rates == nil {
			invalid("rates", "Invia i prezzi per scaglione.")
			return
		}
		prices := make([]p.Price, 0, len(*f.Rates))
		seen := map[int64]bool{}
		for _, row := range *f.Rates {
			cents, ok := money(row.Unit)
			setup, setupOK := money(row.Setup)
			if row.TierID <= 0 || seen[row.TierID] || !ok || !setupOK || (cents == 0 && (setup != 0 || row.Unit != "")) {
				invalid("rates", "Usa scaglioni distinti e prezzi positivi con massimo due decimali. Lascia vuoti i prezzi da completare.")
				return
			}
			seen[row.TierID] = true
			if cents > 0 {
				prices = append(prices, p.Price{TierID: row.TierID, UnitCents: cents, SetupCents: setup})
			}
		}

		out.Guaranteed, out.Prices = guaranteed, prices
	case "assignment":
		if in.Assignment == nil {
			invalid("code_id", "Codice mancante.")
			return
		}
		f := in.Assignment
		if f.CodeID == nil || *f.CodeID < 0 || (*f.CodeID == 0 && len(f.Excluded) > 0) {
			invalid("code_id", "Seleziona un codice stampa valido.")
			return
		}
		if *f.CodeID != 0 && (f.Minimum < 1 || f.Minimum > catalog.MaxQuantity) {
			invalid("minimum", "Inserisci una quantità minima valida.")
			return
		}

		seen := map[int64]bool{}
		for _, id := range f.Excluded {
			if id <= 0 || seen[id] {
				invalid("code_id", "Verifica le combinazioni escluse per il prodotto.")
				return
			}
			seen[id] = true
		}
	case "tiers", "types", "codes", "positions":
		if in.Entry == nil {
			invalid("entry", "Voce mancante.")
			return
		}
		f := *in.Entry

		if d != "tiers" {
			f.Name = strings.TrimSpace(f.Name)
			if f.Name == "" || utf8.RuneCountInString(f.Name) > 120 || strings.ContainsFunc(f.Name, unicode.IsControl) {
				invalid("name", "Inserisci un nome valido di massimo 120 caratteri.")
				return
			}
		}
		if d == "codes" || d == "positions" {
			f.Code = strings.ToUpper(strings.TrimSpace(f.Code))
			if !catalog.ValidCode(f.Code) {
				invalid("code", "Inserisci un codice alfanumerico valido.")
				return
			}
		}
		if d == "types" || d == "positions" {
			if f.SortOrder < 0 || f.SortOrder > catalog.MaxQuantity {
				invalid("sort_order", "Ordine non valido.")
				return
			}
		}
		switch d {
		case "positions":
			if f.Image != nil {
				image := strings.TrimSpace(*f.Image)
				if image != "" && !slices.Contains([]string{"001", "002", "003", "004", "005", "006", "007", "008", "010", "011"}, image) {
					u, err := url.Parse(image)
					if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || len(image) > 2048 {
						invalid("image", "Scegli una figura o inserisci un URL HTTPS valido.")
						return
					}
				}
				f.Image = &image
			}
			if f.A3PercentBP != nil && (*f.A3PercentBP < 0 || *f.A3PercentBP > 10000) {
				invalid("a3_percent_bp", "La maggiorazione deve essere compresa tra 0 e 100%.")
				return
			}

		case "tiers":
			if f.Minimum < 1 || f.Minimum > catalog.MaxQuantity {
				invalid("minimum", "Soglia di quantità non valida.")
				return
			}
			if f.Minimum == 1 && !f.Active {
				invalid("minimum", "Lo scaglione da un pezzo deve restare attivo.")
				return
			}
		}

		out.Entry = &f
	default:
		invalid("operation", "Operazione non supportata.")
	}
}
