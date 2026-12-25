package koala

import (
	"encoding/csv"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"app/internal/supplierconnectors/camac"
)

type Catalog struct {
	owners, shades map[string]string
	Products       map[string]*camac.Product
	Brands         map[string]string
	Prices, Stock  map[string]int64
}

func newCatalog() Catalog {
	return Catalog{owners: map[string]string{}, shades: map[string]string{}, Products: map[string]*camac.Product{}, Brands: map[string]string{}, Prices: map[string]int64{}, Stock: map[string]int64{}}
}

var logicaImage = regexp.MustCompile(`^https://logicaguantificio\.arezzostore\.it/ordwebguantificio/files/img/[a-zA-Z0-9_.-]+\.(?i:jpg|jpeg|png|gif|webp)$`)

func Logica(r io.Reader) (Catalog, error) {
	c := newCatalog()
	rd := csv.NewReader(r)
	rd.Comma = ';'
	head, e := rd.Read()
	if e != nil {
		return Catalog{}, invalid
	}
	fields := map[string]string{}
	for i, k := range head {
		k = strings.TrimSpace(strings.TrimPrefix(k, "\ufeff"))
		if _, ok := fields[k]; ok || k == "" {
			return Catalog{}, invalid
		}
		head[i] = k
		fields[k] = ""
	}
	for _, k := range []string{"art. raggrup.", "articolo", "taglia", "disponibilita", "listino", "qta confezione", "qta cartone", "aliquota", "descrizione", "codice a barre", "link immagine"} {
		if _, ok := fields[k]; !ok {
			return Catalog{}, fmt.Errorf("Colonna Logica mancante: %s", k)
		}
	}
	rd.LazyQuotes = true
	seen := map[string]string{}
	groups := map[string]string{}
	for n := 2; ; n++ {
		row, e := rd.Read()
		if e == io.EOF {
			break
		}
		bad := fmt.Errorf("Dati Logica non validi alla riga %d", n)
		if e != nil {
			return Catalog{}, bad
		}
		for i, s := range row {
			if !utf8.ValidString(s) || strings.ContainsAny(s, "\x00\r\n") {
				return Catalog{}, bad
			}
			fields[head[i]] = strings.TrimSpace(s)
		}
		code, article := fields["art. raggrup."], fields["articolo"]
		code = strings.ToUpper(code)
		sku := "LOG-" + strings.ToUpper(article)
		if code == "" || article == "" || len(sku) > 64 || len(code) > 60 {
			return Catalog{}, bad
		}
		for _, k := range []string{"disponibilita", "qta confezione", "qta cartone", "aliquota", "listino"} {
			if !number.MatchString(fields[k]) || strings.Contains(fields[k], ".") {
				return Catalog{}, bad
			}
		}
		raw, _, _ := strings.Cut(fields["disponibilita"], ",")
		q, e := strconv.ParseInt(raw, 10, 32)
		if e != nil {
			return Catalog{}, bad
		}
		pack, e := strconv.Atoi(fields["qta confezione"])
		if e != nil || pack < 1 || pack > 1000000 {
			return Catalog{}, bad
		}
		list, e := camac.Net(fields["listino"])
		if e != nil || list > 1000000000000 {
			return Catalog{}, bad
		}
		vat, e := strconv.ParseFloat(strings.ReplaceAll(fields["aliquota"], ",", "."), 64)
		if e != nil || vat < 0 || vat > 100 {
			return Catalog{}, bad
		}
		if s := fields["sconto"]; s != "" && s != "64" {
			return Catalog{}, fmt.Errorf("Sconto Logica diverso dal 64%% alla riga %d", n)
		}
		net := (list*36 + 50) / 100
		if net == 0 {
			return Catalog{}, bad
		}
		commercial := strings.Join([]string{fields["listino"], fields["qta confezione"], fields["aliquota"]}, "|")
		if prev, ok := groups[code]; ok && prev != commercial {
			return Catalog{}, bad
		}
		groups[code] = commercial
		p := c.Products[code]
		if p == nil {
			desc := strings.Join(strings.Fields(fields["note"]), " ")
			if desc == "" {
				desc = fields["descrizione"]
			}
			p = &camac.Product{Model: "LOG-" + code, Name: fields["descrizione"], Description: desc, Packs: int64(pack), Minimum: pack}
			c.Products[code] = p
			c.Brands[code] = "Logica"
		}
		img := fields["link immagine"]
		if img != "" && img != "https://logicaguantificio.arezzostore.it/ordwebguantificio/files/img/.jpg" {
			if !ImageURL("logica", img) {
				return Catalog{}, bad
			}
			if !slices.Contains(p.Images, img) {
				p.Images = append(p.Images, img)
			}
		}
		key := strings.ToLower(sku)
		identity := strings.Join([]string{code, sku, fields["taglia"], fields["disponibilita"], fields["codice a barre"], fields["qta cartone"], commercial}, "\x00")
		if prev, ok := seen[key]; ok {
			if prev != identity {
				return Catalog{}, fmt.Errorf("SKU Logica discordante alla riga %d", n)
			}
			continue
		}
		seen[key] = identity
		c.Stock[sku] = max(0, q)
		c.Prices[sku] = net
		size := fields["taglia"]
		if size == "" {
			size = "UNICA"
		}
		for _, v := range p.Variants {
			if strings.EqualFold(v.Size, size) {
				p.Problem = "Taglia duplicata"
			}
		}
		p.Variants = append(p.Variants, camac.Variant{SKU: sku, Size: size, Net: net, EAN: fields["codice a barre"]})
	}
	if len(c.Products) == 0 {
		return Catalog{}, invalid
	}
	for _, p := range c.Products {
		if len(p.Images) > 0 {
			for i := range p.Variants {
				p.Variants[i].Image = p.Images[0]
			}
		}
	}
	return c, nil
}
