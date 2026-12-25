package koala

import (
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html/charset"
)

type Source struct{ Name, Prefix, File string }

var Sources = map[string]Source{
	"siggi":       {"Siggi", "", ""},
	"toptex":      {"TopTex", "TTX-", "stock.json"},
	"malfini":     {"Malfini", "MAL-", "xml_feed.xml"},
	"isacco":      {"Isacco", "ISA-", ""},
	"gpitalia":    {"GP Italia", "GP-", ""},
	"basic":       {"Basic", "BAS-", "stocks.json"},
	"imaco":       {"Imaco", "IMA-", "stocks.csv"},
	"james_ross":  {"James Ross", "SDS-", "stocks.json"},
	"logica":      {"Logica", "LOG-", "GIACENZE.csv"},
	"makito":      {"Makito", "MKT-", "stocks.xml"},
	"portwest":    {"Portwest", "PRT-", "stocks.csv"},
	"promit":      {"Promit", "PRM-", "dispo.json"},
	"rossini":     {"Rossini", "RTR-", "stocks.csv"},
	"silan":       {"Silan", "SIL-", "stocks.csv"},
	"silicon":     {"Silicon", "PRB-", "export-prodotti.xml"},
	"sipec":       {"Sipec", "SPE-", "stocks.json"},
	"socim":       {"Socim", "SOC-", "stocks.xml"},
	"sols":        {"SOL'S", "SOL-", "stocks.csv"},
	"stricker":    {"Stricker", "STR-", "stock.json"},
	"torregrossa": {"Torregrossa", "TRG-", "stocks.json"},
}

var invalid = errors.New("file giacenze non valido o incompleto")
var number = regexp.MustCompile(`^-?[0-9]+([.,][0-9]+)?$`)
var separators = regexp.MustCompile(`[^A-Z0-9]+`)
var thousands = regexp.MustCompile(`^-?([0-9]+|[0-9]{1,3}(\.[0-9]{3})+)$`)

func Stock(id string, r io.Reader) (map[string]int64, error) {
	src, ok := Sources[id]
	if !ok {
		return nil, invalid
	}
	if src.File == "" {
		return nil, invalid
	}
	if id == "toptex" {
		var feed struct{ Stock []topItem }
		d := json.NewDecoder(r)
		if d.Decode(&feed) != nil || d.Decode(new(any)) != io.EOF {
			return nil, invalid
		}
		return topStock(feed.Stock)
	}
	if id == "malfini" {
		c, e := List(id, r, "")
		if e != nil || len(c.Stock) == 0 {
			return nil, invalid
		}
		return c.Stock, nil
	}
	if id == "logica" {
		c, e := Logica(r)
		if e != nil {
			return nil, e
		}
		return c.Stock, nil
	}
	values := map[string]int64{}
	var problem error
	add := func(code, raw string) {
		if problem != nil {
			return
		}
		code = strings.TrimSpace(code)
		raw = strings.TrimSpace(raw)
		if code == "" || !utf8.ValidString(code) || strings.ContainsAny(code, "\r\n\x00") || len(code) > 128 {
			problem = fmt.Errorf("%w: codice %q", invalid, code)
			return
		}
		if id == "socim" || id == "makito" {
			if !thousands.MatchString(raw) {
				problem = fmt.Errorf("%w: codice %q", invalid, code)
				return
			}
			raw = strings.ReplaceAll(raw, ".", "")
		}
		if raw == "" && (id == "basic" || id == "rossini") {
			raw = "0"
		}
		if id == "imaco" || id == "rossini" || id == "sipec" {
			if !number.MatchString(raw) {
				problem = invalid
				return
			}
			raw = strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == '.' })[0]
		}
		q, err := strconv.ParseInt(raw, 10, 32)
		if err != nil {
			problem = fmt.Errorf("%w: quantità %s", invalid, src.Prefix+code)
			return
		}
		q = max(0, q)
		key := src.Prefix + strings.ToUpper(code)
		if prev, exists := values[key]; exists {
			switch id {
			case "basic":
				q += prev
			case "imaco":
				q = max(q, prev)
			default:
				if q != prev || id == "torregrossa" {
					problem = fmt.Errorf("%w: SKU ripetuto %s", invalid, key)
					return
				}
			}
		}
		if q > 2147483647 {
			problem = invalid
			return
		}
		values[key] = q
	}
	var e error
	switch {
	case strings.HasSuffix(src.File, ".json"):
		e = jsonStock(id, r, add)
	case strings.HasSuffix(src.File, ".xml"):
		e = xmlStock(id, r, add)
	default:
		e = csvStock(id, r, add)
	}
	if e != nil {
		return nil, e
	}
	if problem != nil {
		return nil, problem
	}
	if len(values) == 0 {
		return nil, invalid
	}
	return values, nil
}

func csvStock(id string, r io.Reader, add func(string, string)) error {
	rd := csv.NewReader(r)
	rd.Comma = ';'
	rd.FieldsPerRecord = -1
	if id == "portwest" {
		rd.Comma = ','
	}
	rd.LazyQuotes = id == "imaco" || id == "sols"
	for n := 1; ; n++ {
		row, e := rd.Read()
		if e == io.EOF {
			return nil
		}
		if e != nil {
			return fmt.Errorf("%w: riga %d", invalid, n)
		}
		row[0] = strings.TrimPrefix(row[0], "\ufeff")
		switch id {
		case "portwest":
			if len(row) != 2 {
				return invalid
			}
			if n == 1 {
				if row[0] != "Item" || row[1] != "SoH" {
					return invalid
				}
				continue
			}
			add(row[0], row[1])
		case "silan":
			if n == 1 && len(row) >= 2 && strings.EqualFold(row[0], "sku") && strings.EqualFold(row[1], "qty") {
				continue
			}
			if len(row) < 2 {
				return invalid
			}
			if strings.TrimSpace(row[0]) == "" && row[1] == "0" {
				continue
			}
			add(strings.ToUpper(row[0]), row[1])
		case "sols":
			if len(row) < 5 {
				return invalid
			}
			add(row[0], row[4])
		case "rossini":
			if len(row) < 6 {
				return invalid
			}
			if n == 1 {
				if row[0] != "Codice" || row[5] != "Disponibilita" {
					return invalid
				}
				continue
			}
			code, _, _ := rossiniCode(row)
			add(code, row[5])
		case "imaco":
			if len(row) < 7 {
				return invalid
			}
			if row[1] == "SKU" && strings.HasPrefix(row[6], "Disponibilit") {
				continue
			}
			if n == 1 {
				return invalid
			}
			if row[1] == "" {
				continue
			}
			add(strings.Trim(separators.ReplaceAllString(strings.ToUpper(row[1]), "-"), "-"), row[6])
		}
	}
}

func xmlStock(id string, r io.Reader, add func(string, string)) error {
	d := xml.NewDecoder(r)
	d.CharsetReader = charset.NewReaderLabel
	var feed struct {
		Items []struct {
			Code   string `xml:"matnr"`
			Levels []struct {
				Available string `xml:"available"`
				Qty       string `xml:"stock"`
			} `xml:"infostocks>infostock"`
		} `xml:"product"`
		Products []struct {
			SKU   string  `xml:"codicecompletoArticolo"`
			Stock *string `xml:"disponibilitaAttuale"`
		} `xml:"articolo"`
		Rows []struct {
			Data string `xml:"Fld,attr"`
		} `xml:"Righe>Riga"`
	}
	if err := d.Decode(&feed); err != nil {
		return fmt.Errorf("%w: %v", invalid, err)
	}
	for {
		tok, e := d.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return invalid
		}
		if t, ok := tok.(xml.CharData); !ok || strings.TrimSpace(string(t)) != "" {
			return invalid
		}
	}
	switch id {
	case "makito":
		for _, v := range feed.Items {
			if strings.TrimSpace(v.Code) != "" && len(v.Levels) > 0 && v.Levels[0].Available == "immediately" {
				add(v.Code, v.Levels[0].Qty)
			}
		}
	case "silicon":
		for _, v := range feed.Products {
			if v.Stock == nil {
				return invalid
			}
			q := *v.Stock
			if q == "" {
				q = "0"
			}
			add(strings.ReplaceAll(v.SKU, "/", ""), q)
		}
	case "socim":
		for _, v := range feed.Rows {
			f := strings.Split(v.Data, "|")
			if len(f) < 3 || f[0] == "" {
				return invalid
			}
			code := f[0]
			if f[1] != "" {
				code += "_" + f[1]
			}
			q := "0"
			if len(f) > 3 && strings.TrimSpace(f[3]) == "P.C." {
				q = f[2]
			}
			add(code, q)
		}
	}
	return nil
}

func jsonStock(id string, r io.Reader, add func(string, string)) error {
	d := json.NewDecoder(r)
	switch id {
	case "basic":
		var feed struct {
			Barcodes []struct {
				Barcode string
				Qta     json.Number
			}
		}
		if d.Decode(&feed) != nil {
			return invalid
		}
		for _, v := range feed.Barcodes {
			if v.Barcode != "" {
				add(string(v.Barcode), string(v.Qta))
			}
		}
	case "torregrossa":
		var feed struct {
			Generated time.Time `json:"generated_at"`
			Count     int
			Data      []struct {
				SKU      string
				Quantity *int32
			}
		}
		if d.Decode(&feed) != nil || feed.Count != len(feed.Data) || feed.Generated.IsZero() {
			return invalid
		}
		for _, v := range feed.Data {
			if v.Quantity == nil {
				return invalid
			}
			add(v.SKU, fmt.Sprint(*v.Quantity))
		}
	case "james_ross":
		var rows []struct {
			Article string `json:"article_code"`
			Stocks  []struct {
				Size     string
				Quantity json.Number
			}
		}
		if d.Decode(&rows) != nil {
			return invalid
		}
		for _, v := range rows {
			for _, s := range v.Stocks {
				if v.Article == "" || s.Size == "" {
					return invalid
				}
				add(strings.ToUpper(v.Article+"_"+s.Size), string(s.Quantity))
			}
		}
	case "promit":
		var rows []struct {
			Codice string
			Arrivi struct {
				Arrivo []struct {
					Data string
					Qta  json.Number
				}
			}
		}
		if d.Decode(&rows) != nil {
			return invalid
		}
		loc, e := time.LoadLocation("Europe/Rome")
		if e != nil {
			return e
		}
		today := time.Now().In(loc).Format(time.DateOnly)
		for _, v := range rows {
			var total int64
			for _, a := range v.Arrivi.Arrivo {
				date, err := time.Parse(time.DateOnly, a.Data)
				q, e := a.Qta.Int64()
				if err != nil || e != nil || q < 0 || q > 2147483647 {
					return invalid
				}
				if date.Format(time.DateOnly) <= today {
					total += q
				}
			}
			add(v.Codice, fmt.Sprint(total))
		}
	case "sipec", "stricker":
		var rows []struct {
			SKU           string
			Quantity      json.Number
			Code          string `json:"articolo__codice"`
			Disponibilita json.Number
		}
		if d.Decode(&rows) != nil {
			return invalid
		}
		for _, v := range rows {
			if id == "sipec" {
				add(v.Code, string(v.Disponibilita))
			} else {
				add(v.SKU, string(v.Quantity))
			}
		}
	default:
		return invalid
	}
	if d.Decode(new(any)) != io.EOF {
		return invalid
	}
	return nil
}

func Supported(id string) bool { _, ok := Sources[id]; return ok }
