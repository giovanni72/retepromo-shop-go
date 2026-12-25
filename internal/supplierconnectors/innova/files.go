package innova

import (
	"bufio"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"app/internal/supplierconnectors/camac"
)

const Prefix = "INV-"

var sizes = map[string]string{"1XS": "XS", "2S": "S", "3M": "M", "4L": "L", "5XL": "XL", "6XXL": "XXL", "7XXXL": "XXXL", "8XXXXL": "XXXXL"}
var article = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._+-]{0,64}$`)

func clean(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	if s == "N/D" {
		return ""
	}
	return s
}
func variant(code, color, size string) camac.Variant {
	color = clean(color)
	size = strings.Join(strings.Fields(clean(size)), "")
	if v, ok := sizes[size]; ok {
		size = v
	}
	v := camac.Variant{SKU: Prefix + code, Color: color, Size: size, Image: code}
	if color != "" {
		v.SKU += "-" + color
		v.Image += ":" + color
	}
	if size != "" {
		v.SKU += "-" + size
	}
	return v
}

// The export contains unescaped quotation marks in descriptions. Only the
// literal delimiter between quoted fields is reliable. Never shift quantity.
func Stock(src io.Reader, invalid *[]string) (map[string]int64, error) {
	s := bufio.NewScanner(src)
	s.Buffer(nil, 1<<20)
	out := map[string]int64{}
	bad := map[string]bool{}
	for n := 1; s.Scan(); n++ {
		l := strings.Trim(strings.TrimPrefix(s.Text(), "\ufeff"), " \t\r\x1a")
		if l == "" {
			continue
		}
		r := strings.Split(strings.TrimSuffix(strings.TrimPrefix(l, `"`), `"`), `","`)
		if !utf8.ValidString(l) || len(r) != 30 || !article.MatchString(r[0]) || !strings.HasPrefix(l, `"`) || !strings.HasSuffix(l, `"`) {
			return nil, fmt.Errorf("InnovaCSV.csv: riga %d non valida", n)
		}
		sku := variant(clean(r[0]), r[1], r[28]).SKU
		q, e := strconv.ParseInt(strings.TrimSpace(r[27]), 10, 32)
		q = max(q, 0)
		if bad[sku] {
			continue
		}
		if old, ok := out[sku]; e != nil || ok && old != q {
			bad[sku] = true
			*invalid = append(*invalid, sku)
			delete(out, sku)
			continue
		}
		out[sku] = q
	}
	if e := s.Err(); e != nil {
		return nil, e
	}
	if len(out) == 0 {
		return nil, errors.New("InnovaCSV.csv vuoto")
	}
	return out, nil
}

type Catalog struct {
	Products map[string]*camac.Product
	Brands   map[string]string
	Prices   map[string]int64
	groups   map[string]string
	tiers    map[string]map[int]int64
}

func List(src io.Reader) (Catalog, error) {
	c := Catalog{Products: map[string]*camac.Product{}, Brands: map[string]string{}, Prices: map[string]int64{}, groups: map[string]string{}, tiers: map[string]map[int]int64{}}
	rd := csv.NewReader(src)
	rd.FieldsPerRecord = 7
	head, e := rd.Read()
	if e != nil || strings.TrimPrefix(head[0], "\ufeff") != "Marca" || head[1] != "Codice articolo" || head[2] != "Codice variante" || head[5] != "Scaglione" || head[6] != "Prezzo" {
		return c, errors.New("Intestazione listino Innova non valida")
	}
	for n := 2; ; n++ {
		row, e := rd.Read()
		if e == io.EOF {
			break
		}
		if e != nil {
			return c, fmt.Errorf("Listino Innova: riga %d non valida", n)
		}
		tier, err := strconv.Atoi(strings.TrimSpace(row[5]))
		if err != nil || tier < 1 {
			return c, fmt.Errorf("Scaglione Innova non valido alla riga %d", n)
		}
		brand, code, name := strings.TrimSpace(row[0]), clean(row[1]), strings.TrimSpace(row[3])
		color, size, _ := strings.Cut(row[2], ";")
		v := variant(code, color, size)
		net, e := camac.Net(row[6])
		if e != nil || !article.MatchString(code) || brand == "" || name == "" || !utf8.ValidString(strings.Join(row, "")) || strings.Contains(size, ";") || c.tiers[v.SKU][tier] != 0 || c.Brands[code] != "" && c.Brands[code] != brand {
			return c, fmt.Errorf("Listino Innova: dati non validi o duplicati alla riga %d", n)
		}
		if c.tiers[v.SKU] == nil {
			c.tiers[v.SKU] = map[int]int64{}
		}
		c.tiers[v.SKU][tier] = net
		if tier != 1 {
			continue
		}
		c.groups[v.SKU] = strings.TrimSpace(row[4])
		v.Net = net
		c.Prices[v.SKU] = net
		if c.Products[code] == nil {
			c.Products[code] = &camac.Product{Model: Prefix + code, Name: name, Packs: 1, Images: []string{code}}
			c.Brands[code] = brand
		}
		p := c.Products[code]
		p.Variants = append(p.Variants, v)
	}
	if len(c.Products) == 0 {
		return c, errors.New("Listino Innova vuoto")
	}
	for _, p := range c.Products {
		for i, v := range p.Variants {
			if tiers := c.tiers[v.SKU]; len(tiers) > 1 {
				p.Variants[i].NetTiers = tiers
			}
		}
	}
	return c, nil
}

func (c Catalog) Enrich(descriptions, colors io.Reader) error {
	rd := csv.NewReader(colors)
	rd.Comma = ';'
	rd.FieldsPerRecord = 4
	names := map[string]string{}
	for {
		r, e := rd.Read()
		if e == io.EOF {
			break
		}
		if e != nil {
			return errors.New("CodiciMarcheColori.csv non valido")
		}
		names[clean(r[0])+"|"+clean(r[2])] = strings.TrimSpace(r[3])
	}
	if len(names) < 1 {
		return errors.New("CodiciMarcheColori.csv vuoto")
	}
	count := 0
	scanner := bufio.NewScanner(descriptions)
	for scanner.Scan() {
		r := strings.SplitN(scanner.Text(), ",", 4)
		if len(r) < 4 || r[1] != "" {
			continue
		}
		p := c.Products[clean(r[0])]
		if p == nil {
			continue
		}
		pair := strings.Trim(strings.TrimSpace(r[2])+": "+strings.TrimSpace(r[3]), " :")
		if pair != "" {
			if p.Description != "" {
				p.Description += " - "
			}
			p.Description += pair
			count++
		}
	}
	if scanner.Err() != nil || count == 0 {
		return errors.New("CaratteristicheArticoliVarianti.csv non valido")
	}
	for code, p := range c.Products {
		for i, v := range p.Variants {
			for _, prefix := range prefixes[c.Brands[code]] {
				if label := names[prefix+"|"+v.Color]; label != "" {
					p.Variants[i].Color = label
					break
				}
			}
			if c.Brands[code] == "Gildan" {
				// Keep the FTP identifiers in SKU and Image for subsequent imports.
				if label := gildanColors[v.Color]; label != "" {
					p.Variants[i].Color = label
				}
				if v.Size == "YXL5" {
					p.Variants[i].Size = "5XL"
				}
			}
		}
		first := p.Variants[0]
		if first.Color != "" {
			if i := strings.LastIndex(strings.ToLower(p.Name), " "+strings.ToLower(first.Color)+"-"); i > 0 && i < len(p.Name) && utf8.ValidString(p.Name[:i]) {
				p.Name = strings.TrimSpace(p.Name[:i])
			}
		}
		p.Name += " " + code
	}
	return nil
}

// Verified against the Gildan colour labels on the Innova portal.
// The FTP dictionary omits some codes and calls 765 Sport Royal.
var gildanColors = map[string]string{
	"04F": "Fan Dark Purple", "07F": "Fan Marine Green", "10F": "Fan Dark Green",
	"11F": "Fan Deep Royal", "23F": "Fan Charcoal Heather", "27F": "Fan Candy Pink",
	"32F": "Fan Texas Orange", "6GI": "Heather Black", "765": "Deep Royal",
	"PFD": "Prepared for Dye", "51": "Royal",
}

var prefixes = map[string][]string{
	"B&C":                     {"COB&C"},
	"Bella":                   {"COBE", "COBB"},
	"Build your Brand":        {"COBYB"},
	"Crossfire":               {"COXFIR"},
	"Flexfit":                 {"COFF"},
	"Fruit":                   {"COFR", "COFJ"},
	"Gildan":                  {"COGI"},
	"Innex":                   {"COINNE"},
	"Joma":                    {"COJOMA", "COJMP"},
	"Korntex":                 {"COLKTX", "COLKAC"},
	"Neutral":                 {"CONEU"},
	"Next Level Apparel":      {"CONL"},
	"Palltex":                 {"COPTX"},
	"Portwest":                {"COPORT"},
	"Produkt by Jack & Jones": {"COPKT"},
	"Regatta":                 {"COREG"},
	"Result":                  {"CORES", "CORESC"},
	"Rica Lewis":              {"CORL"},
	"Russell":                 {"COJE", "COTGU"},
	"See Bag":                 {"COSEE"},
	"Sportika":                {"COSP"},
	"Stedman":                 {"COST"},
	"Thelo":                   {"COTH"},
	"Vesti":                   {"COVES"},
	"WestCap":                 {"COWTX"},
	"Westex":                  {"COWX"},
}
