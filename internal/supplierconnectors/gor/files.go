// Package gor handles the two distinct GOR Factory master files and their mixed stock feeds.
package gor

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"app/internal/supplierconnectors/camac"
)

type Source struct{ Brand, Prefix, Endpoint string }

func Lookup(id string) Source {
	switch id {
	case "roly":
		return Source{"Roly", "ROL-", "https://www.roly.es/mvc/Download/Stock"}
	case "stamina":
		return Source{"Stamina", "STA-", "https://stamina-shop.com/mvc/Download/StockStm"}
	}
	return Source{}
}
func Supported(id string) bool { return Lookup(id).Brand != "" }

var code = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_-]{0,59}$`)
var cdn = regexp.MustCompile(`^https://static\.gorfactory\.es/images/models/[a-zA-Z0-9_/-]+\.(jpg|jpeg|png|webp)$`)

func ImageURL(s string) bool { return len(s) < 512 && cdn.MatchString(s) }

type Catalog struct {
	Products map[string]*camac.Product
	Prices   map[string]int64
	Outlet   int
}
type record map[string]string

func read(src io.Reader, stock bool, required []string, fn func(record) error) error {
	rd := csv.NewReader(src)
	rd.Comma = ';'
	head, e := rd.Read()
	if e != nil {
		return errors.New("Intestazione CSV assente")
	}
	head[0] = strings.TrimPrefix(head[0], "\ufeff")
	fields := record{}
	for _, k := range head {
		if _, ok := fields[k]; ok || k == "" {
			return errors.New("Colonna CSV duplicata o vuota")
		}
		fields[k] = ""
	}
	for _, k := range required {
		if _, ok := fields[k]; !ok {
			return fmt.Errorf("Colonna mancante: %s", k)
		}
	}
	// GOR writes inch marks literally in unquoted stock descriptions.
	rd.LazyQuotes = stock
	for n := 2; ; n++ {
		row, e := rd.Read()
		if e == io.EOF {
			return nil
		}
		if e != nil {
			return fmt.Errorf("CSV non valido alla riga %d", n)
		}
		for i, k := range head {
			if stock && (strings.ContainsAny(row[i], "\r\n") || k != "DESCRIPTION" && strings.ContainsRune(row[i], '"')) {
				return fmt.Errorf("Campo giacenze non valido alla riga %d", n)
			}
			if !utf8.ValidString(row[i]) || strings.ContainsRune(row[i], 0) {
				return fmt.Errorf("Testo non valido alla riga %d", n)
			}
			fields[k] = strings.TrimSpace(row[i])
		}
		if err := fn(fields); err != nil {
			return fmt.Errorf("Riga %d: %w", n, err)
		}
	}
}
func Stock(id string, src io.Reader) (map[string]int64, error) {
	if !Supported(id) {
		return nil, errors.New("Fornitore non valido")
	}
	out := map[string]int64{}
	err := read(src, true, []string{"PRODUCTCODE", "STOCK", "BRAND"}, func(r record) error {
		if !strings.EqualFold(id, r["BRAND"]) {
			return nil
		}
		sku := Lookup(id).Prefix + r["PRODUCTCODE"]
		q, e := strconv.ParseInt(r["STOCK"], 10, 32)
		_, dup := out[sku]
		if e != nil || q > 999999 || dup || !code.MatchString(r["PRODUCTCODE"]) {
			return errors.New("SKU duplicato o giacenza non valida")
		}
		out[sku] = max(0, q)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, errors.New("Nessuna giacenza del marchio richiesto")
	}
	return out, nil
}

var staminaPrices = []string{"PRICE < 500 UNITS", "PRICE FROM 500 TO 1999 UNITS", "PRICE FROM 2000 TO 4999 UNITS", "PRICE >= 5000 UNITS"}

func prices(id string, r record) (int64, map[int]int64, error) {
	labels := staminaPrices
	breaks := []int{1, 500, 2000, 5000}
	if id == "roly" {
		labels = []string{"PRICE UNIT", "PRICE PACK", "PRICE BOX"}
		pack, e1 := strconv.Atoi(r["UNITSPACK"])
		box, e2 := strconv.Atoi(r["UNITSBOX"])
		if e1 != nil || e2 != nil || pack < 1 || box < 1 {
			return 0, nil, errors.New("Confezione non valida")
		}
		breaks = []int{1, pack, box}
	}
	tiers := map[int]int64{}
	for i, k := range labels {
		net, e := camac.Net(r[k])
		if e != nil {
			return 0, nil, e
		}
		if i == 0 || breaks[i] > 1 {
			tiers[breaks[i]] = net
		}
	}
	return tiers[1], tiers, nil
}
func List(id string, src io.Reader) (Catalog, error) {
	c := Catalog{Products: map[string]*camac.Product{}, Prices: map[string]int64{}}
	source := Lookup(id)
	if source.Brand == "" {
		return c, errors.New("Fornitore non valido")
	}
	required := strings.Fields("PRODUCTCODE MODELCODE MODELNAME DESCRIPTION COMPOSITION OBSERVATION MEASURES SIZE COLOR COLORCODE PRODUCTIMAGE MODELIMAGE ISOUTLET MIN_ORDER_QTY STEP_ORDER_QTY EANCODE")
	if id == "roly" {
		required = append(required, "PRICE UNIT", "PRICE PACK", "PRICE BOX", "UNITSBOX", "UNITSPACK", "GENDER")
	} else {
		required = append(required, staminaPrices...)
	}
	seen := map[string]bool{}
	colors := map[string]map[string]bool{}
	colorCode := map[string]string{}
	err := read(src, false, required, func(r record) error {
		model, sku := r["MODELCODE"], source.Prefix+r["PRODUCTCODE"]
		if !code.MatchString(model) || !code.MatchString(r["PRODUCTCODE"]) || seen[sku] {
			return errors.New("Codice non valido o duplicato")
		}
		seen[sku] = true
		switch r["ISOUTLET"] {
		case "1":
			c.Outlet++
			return nil
		case "0":
		default:
			return errors.New("Stato outlet non valido")
		}
		minQty, e1 := strconv.Atoi(r["MIN_ORDER_QTY"])
		step, e2 := strconv.Atoi(r["STEP_ORDER_QTY"])
		if e1 != nil || e2 != nil || minQty < 1 || minQty > 999999 || step < 1 || step > 999999 || r["MODELNAME"] == "" || r["SIZE"] == "" || r["COLOR"] == "" {
			return errors.New("Modello, opzioni o quantità non validi")
		}
		net, tiers, e := prices(id, r)
		if e != nil {
			return e
		}
		images := strings.Split(r["PRODUCTIMAGE"], ",")
		image, main := images[0], r["MODELIMAGE"]
		if image != "" && !ImageURL(image) || main != "" && !ImageURL(main) {
			return errors.New("Indirizzo immagine non consentito")
		}
		p := c.Products[model]
		if p == nil {
			desc := []string{r["DESCRIPTION"]}
			for _, field := range []string{"GENDER", "COMPOSITION", "OBSERVATION", "MEASURES"} {
				if r[field] != "" {
					desc = append(desc, r[field])
				}
			}
			p = &camac.Product{Model: source.Prefix + model, Name: source.Brand + " " + r["MODELNAME"] + " " + model, Description: strings.Join(desc, "\n"), Packs: int64(step), Minimum: minQty}
			c.Products[model] = p
		}
		if p.Minimum != minQty || p.Packs != int64(step) {
			p.Problem = "Minimi o multipli diversi tra varianti"
		}
		if len(p.Images) == 0 && main != "" {
			p.Images = []string{main}
		}
		if id == "stamina" && r["COLOR"] == "ÉCRU" {
			r["COLOR"] = "ECRU"
		}
		v := camac.Variant{SKU: sku, Size: r["SIZE"], Color: strings.ReplaceAll(strings.ReplaceAll(r["COLOR"], "/", "-"), "VIGORÈ", "VIGORE"), Net: net, NetTiers: tiers, Image: image, EAN: r["EANCODE"]}
		for _, extra := range images[1:] {
			if !ImageURL(extra) {
				return errors.New("Indirizzo immagine non consentito")
			}
			if len(p.Images) > 0 && len(p.Images) < 13 && !slices.Contains(p.Images, extra) {
				p.Images = append(p.Images, extra)
			}
		}
		key := p.Model + "|" + strings.ToLower(v.Color)
		if colors[key] == nil {
			colors[key] = map[string]bool{}
		}
		colors[key][r["COLORCODE"]] = true
		colorCode[sku] = r["COLORCODE"]
		p.Variants = append(p.Variants, v)
		c.Prices[sku] = net
		return nil
	})
	if err != nil {
		return Catalog{}, err
	}
	if len(c.Products) == 0 {
		return Catalog{}, errors.New("Nessun modello ordinario nel catalogo")
	}
	for _, p := range c.Products {
		axes := map[string]bool{}
		single := id == "stamina"
		for _, v := range p.Variants {
			switch v.Size {
			case "TAGLIA UNICA ADULTO", "TALLA ÚNICA ADULTO", "TAGLIA UNICA BAMBINO", "UNICA", "UNICO":
			default:
				single = false
			}
			if p.Variants[0].Size != v.Size {
				single = false
			}
		}
		for i, v := range p.Variants {
			if single {
				p.Variants[i].Size = ""
				v.Size = ""
			}
			if len(colors[p.Model+"|"+strings.ToLower(v.Color)]) > 1 {
				v.Color += " (" + colorCode[v.SKU] + ")"
				p.Variants[i] = v
			}
			key := strings.ToLower(v.Color + "|" + v.Size)
			if axes[key] {
				p.Problem = "Combinazione colore e taglia duplicata"
			}
			axes[key] = true
			if len(p.Images) == 0 && v.Image != "" {
				p.Images = []string{v.Image}
			}
		}
	}
	return c, nil
}
