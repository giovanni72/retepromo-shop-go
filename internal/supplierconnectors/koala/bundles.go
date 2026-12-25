package koala

import (
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"io"
	"strings"
	"unicode/utf8"

	"app/internal/supplierconnectors/camac"
	"golang.org/x/net/html/charset"
	"golang.org/x/text/encoding/charmap"
)

func (c Catalog) makito(r io.Reader) error {
	b, e := bundle(r, "alldatafile_ita.xml", "pricefile.xml")
	if e != nil {
		return e
	}
	var prices struct {
		Rows []struct {
			Code  string `xml:"ref"`
			Price string `xml:"price1"`
		} `xml:"product"`
	}
	var items struct {
		Rows []struct {
			Code     string `xml:"ref"`
			Name     string `xml:"name"`
			Kind     string `xml:"type"`
			Desc     string `xml:"extendedinfo"`
			Main     string `xml:"imagemain"`
			Variants []struct {
				Code  string `xml:"matnr"`
				Size  string `xml:"size"`
				Color string `xml:"colourname"`
				Image string `xml:"image500px"`
			} `xml:"variants>variant"`
		} `xml:"product"`
	}
	if xml.Unmarshal(b["pricefile.xml"], &prices) != nil || xml.Unmarshal(b["alldatafile_ita.xml"], &items) != nil {
		return invalid
	}
	index := map[string]string{}
	for _, p := range prices.Rows {
		v, e := camac.Net(p.Price)
		if e == nil {
			index[p.Code] = money4((v + 45) / 90 * 100)
		}
	}
	for _, p := range items.Rows {
		for _, x := range p.Variants {
			if strings.TrimSpace(x.Code) == "" {
				continue
			}
			if x.Size == "S/T" {
				x.Size = ""
			}
			if err := c.append("makito", record{model: p.Code, sku: x.Code, name: p.Kind + " " + p.Name, description: p.Desc, main: p.Main, image: x.Image, price: index[p.Code], color: x.Color, size: x.Size}); err != nil {
				return err
			}
		}
	}
	return nil
}

func legacyCSV(data []byte, minFields int, fn func([]string) error) error {
	if !utf8.Valid(data) {
		data, _ = charmap.Windows1252.NewDecoder().Bytes(data)
	}
	rd := csv.NewReader(bytes.NewReader(data))
	rd.Comma = ';'
	rd.LazyQuotes = true
	rd.FieldsPerRecord = -1
	for {
		row, e := rd.Read()
		if e == io.EOF {
			return nil
		}
		if e != nil || len(row) < minFields {
			return invalid
		}
		for i, s := range row {
			row[i] = strings.TrimSpace(strings.TrimPrefix(s, "\ufeff"))
		}
		if e := fn(row); e != nil {
			return e
		}
	}
}

func rossiniCode(row []string) (string, string, string) {
	code, size, color := strings.ToUpper(row[0]), "", ""
	if strings.Contains(row[2], "TG.") {
		size = row[1]
	} else if row[1] != "" && row[1] != "0" {
		color = row[1]
		code += "_" + color
	}
	if strings.Contains(row[4], "TG.") {
		size = row[3]
	}
	if size != "" && size != "0" {
		code += "_" + strings.ToUpper(size)
	}
	return code, color, size
}

func (c Catalog) rossini(r io.Reader) error {
	files, e := optionalBundle(r, []string{"prodotti.csv", "stocks.csv", "listino.csv"}, []string{"chef.csv", "health.csv"})
	if e != nil {
		return e
	}
	items := map[string][]string{}
	if err := legacyCSV(files["prodotti.csv"], 7, func(row []string) error { items[row[0]] = row; return nil }); err != nil {
		return err
	}
	prices := map[string]string{}
	if err := legacyCSV(files["listino.csv"], 9, func(row []string) error {
		if row[1] != "" && strings.HasPrefix(row[0], row[1]) {
			prices[row[0]] = row[8]
		}
		return nil
	}); err != nil {
		return err
	}
	for _, name := range []string{"chef.csv", "health.csv"} {
		if data, ok := files[name]; ok {
			if err := legacyCSV(data, 12, func(row []string) error {
				key := row[1] + row[2]
				price := strings.TrimSpace(strings.ReplaceAll(row[11], "€", ""))
				if row[1] != "" && key == row[0] && price != "" {
					if prev := prices[key]; prev != "" && prev != price {
						return invalid
					}
					prices[key] = price
				}
				return nil
			}); err != nil {
				return err
			}
		}
	}
	if len(prices) == 0 {
		return invalid
	}
	return legacyCSV(files["stocks.csv"], 6, func(row []string) error {
		p := items[row[0]]
		if p == nil || row[0] == "Codice" {
			return nil
		}
		sku, col, size := rossiniCode(row)
		color := ""
		if col != "" {
			color = row[2]
		}
		key := row[0] + col
		price := prices[key]
		if price == "" {
			price = prices[row[0]]
		}
		return c.append("rossini", record{model: row[0], sku: sku, shade: col, color: color, size: size, name: p[1], description: strings.TrimSpace(p[5] + " " + p[6]), price: price, image: "https://rossini1969.it/ecommerce/immagini540/" + key + ".jpg"})
	})
}

func (c Catalog) socim(r io.Reader) error {
	names := []string{"articoli.xml", "abbigliamento.csv", "antinf.csv", "calzature.csv", "metaxuno.csv", "xild.csv"}
	b, e := optionalBundle(r, names, []string{"note.xml"})
	if e != nil {
		return e
	}
	prices := map[string]string{}
	for _, file := range names[1:] {
		if e := legacyCSV(b[file], 5, func(row []string) error {
			if row[0] != "" && strings.Contains(strings.ToUpper(row[2]), "NETTO") {
				prices[row[0]] = row[4]
			}
			return nil
		}); e != nil {
			return e
		}
	}
	if len(prices) == 0 {
		return invalid
	}
	var feed struct {
		Rows []struct {
			Data string `xml:"Fld,attr"`
		} `xml:"Righe>Riga"`
	}
	notes := map[string][]string{}
	if raw, ok := b["note.xml"]; ok {
		d := xml.NewDecoder(bytes.NewReader(raw))
		d.CharsetReader = charset.NewReaderLabel
		if d.Decode(&feed) != nil {
			return invalid
		}
		for _, r := range feed.Rows {
			parts := strings.Split(r.Data, "|")
			if len(parts) < 2 {
				return invalid
			}
			if text := strings.TrimSpace(parts[1]); text != "" {
				notes[parts[0]] = append(notes[parts[0]], text)
			}
		}
		feed.Rows = nil
	}
	d := xml.NewDecoder(bytes.NewReader(b["articoli.xml"]))
	d.CharsetReader = charset.NewReaderLabel
	if d.Decode(&feed) != nil {
		return invalid
	}
	for _, row := range feed.Rows {
		f := strings.Split(row.Data, "|")
		if f[0] != "ART" {
			continue
		}
		if len(f) < 38 {
			return invalid
		}
		model, col := f[3], ""
		if model == "" {
			model = f[1]
		} else {
			col = strings.TrimPrefix(f[1], model)
		}
		price := prices[f[1]]
		if price == "" {
			price = prices[model]
		}
		v := record{model: model, name: f[2], description: f[2], price: price, brand: f[5], color: col}
		if lines := notes[model]; len(lines) > 0 {
			v.description = strings.Join(lines, " - ")
		}
		if i := strings.LastIndex(f[7], "\\"); i >= 0 && strings.HasSuffix(strings.ToLower(f[7]), ".jpg") && len(f[7]) > i+5 {
			name := strings.ReplaceAll(f[7][i+1:len(f[7])-4], " ", "%20")
			v.image = "https://b2b.socim.it/Web/javax.faces.resource/AR%253B%253B" + name + ".jsf?ln=smeupImages"
		}
		found := false
		for _, s := range f[8:38] {
			if s == "" {
				continue
			}
			found = true
			v.size = s
			v.sku = f[1] + "_" + s
			if err := c.append("socim", v); err != nil {
				return err
			}
		}
		if !found {
			v.sku = f[1]
			if err := c.append("socim", v); err != nil {
				return err
			}
		}
	}
	return nil
}
