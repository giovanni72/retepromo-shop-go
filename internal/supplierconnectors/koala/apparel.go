package koala

import (
	"app/internal/supplierconnectors/camac"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"regexp"
	"strconv"
	"strings"
)

func (c Catalog) basic(r io.Reader) error {
	var feed struct {
		Prodotti []struct {
			Prodotto, Marchio, Descrizionebreve, Descrizioneestesaunificata, Immagine string
			Abbinamenti                                                               []struct {
				Barcode, Immagine string
				Size              string `json:"des_taglia"`
				Colore            struct{ Descrizione string }
				Prezzo            []struct{ Valore json.Number }
			}
		}
	}
	d := json.NewDecoder(r)
	if d.Decode(&feed) != nil || d.Decode(new(any)) != io.EOF {
		return invalid
	}
	image := func(key string) string {
		if key == "" {
			return ""
		}
		return "https://basicweb.it/images/products/" + strings.NewReplacer("/", "", " ", "%20").Replace(key)
	}
	for _, p := range feed.Prodotti {
		for _, x := range p.Abbinamenti {
			if x.Barcode == "" {
				continue
			}
			price := ""
			if len(x.Prezzo) > 0 {
				price = x.Prezzo[0].Valore.String()
			}
			v := record{model: p.Prodotto, brand: p.Marchio, sku: x.Barcode, name: p.Descrizionebreve + " " + p.Prodotto, description: p.Descrizioneestesaunificata, price: price, color: strings.ReplaceAll(x.Colore.Descrizione, "'", ""), size: x.Size, image: image(x.Immagine), main: image(p.Immagine)}
			if e := c.append("basic", v); e != nil {
				return e
			}
		}
	}
	return nil
}

var removeTags = regexp.MustCompile(`<[^>]+>`)
var jrcName = strings.NewReplacer("GILET ", "", "GIUBBOTTO ", "", "PILE ", "", "KNITTED FLEECE ", "", "FELPA ", "", "PANTALONE ", "", "POLO ", "", "T-SHIRT ", "", "CALZA TECNICA ", "", "GIUBBINO ", "", "CANOTTIERA ", "")

func (c Catalog) jrc(r io.Reader, discount string) error {
	if !regexp.MustCompile(`^[0-9]{1,2}([.,][0-9]{1,2})?$`).MatchString(discount) {
		return errors.New("Sconto cliente James Ross obbligatorio (0–99,99)")
	}
	whole, fraction, _ := strings.Cut(strings.ReplaceAll(discount, ",", "."), ".")
	bp, _ := strconv.Atoi(whole + (fraction + "00")[:2])
	var groups []struct {
		Products []struct {
			Active             bool
			Title, Description string
			Variants           []struct {
				Active                bool
				Code, Name, MainImage string
				Sizes                 []string
				Price                 json.Number  `json:"price_unpacked"`
				Single                *json.Number `json:"price_single"`
				Pack                  int          `json:"pieces_pack"`
			}
		}
	}
	d := json.NewDecoder(r)
	if d.Decode(&groups) != nil || d.Decode(new(any)) != io.EOF {
		return invalid
	}
	for _, g := range groups {
		for _, p := range g.Products {
			if !p.Active {
				continue
			}
			code := strings.Trim(separators.ReplaceAllString(jrcName.Replace(strings.ToUpper(p.Title)), "-"), "-")
			for _, x := range p.Variants {
				if !x.Active {
					continue
				}
				pack := 1
				if x.Single != nil && x.Pack > 1 {
					single, e := x.Single.Float64()
					if e != nil {
						return invalid
					}
					if single <= 0 {
						pack = x.Pack
					}
				}
				net, err := camac.Net(x.Price.String())
				if err != nil || net > 1000000000000 {
					return invalid
				}
				cents := (net*int64(10000-bp) + 500000) / 1000000
				for _, size := range x.Sizes {
					v := record{model: code, sku: x.Code + "_" + strings.ToUpper(size), name: p.Title, description: html.UnescapeString(removeTags.ReplaceAllString(p.Description, " ")), image: x.MainImage, shade: x.Code, color: x.Name, size: size, price: fmt.Sprintf("%d.%02d", cents/100, cents%100), step: pack, min: pack}
					if e := c.append("james_ross", v); e != nil {
						return e
					}
				}
			}
		}
	}
	return nil
}

func (c Catalog) apparel(id string, r io.Reader) error {
	rd := csv.NewReader(r)
	required := []string{"Item", "Style Code", "Col Fit", "Size", "Image", "Product", "Description", "Colour", "Price"}
	if id == "silan" {
		rd.Comma = ';'
		required = []string{"type", "name", "sku", "parent_sku", "unit_price", "taglia", "colore", "image", "description", "qty_increments"}
	}
	header, e := rd.Read()
	if e != nil {
		return invalid
	}
	fields := map[string]string{}
	for i, k := range header {
		k = strings.TrimSpace(strings.TrimPrefix(k, "\ufeff"))
		if _, ok := fields[k]; ok {
			return invalid
		}
		fields[k] = ""
		header[i] = k
	}
	for _, k := range required {
		if _, ok := fields[k]; !ok {
			return fmt.Errorf("Colonna mancante: %s", k)
		}
	}
	for n := 2; ; n++ {
		row, e := rd.Read()
		if e == io.EOF {
			break
		}
		if e != nil {
			return fmt.Errorf("CSV non valido alla riga %d", n)
		}
		for i, k := range header {
			fields[k] = strings.TrimSpace(strings.TrimPrefix(row[i], "\ufeff"))
		}
		var v record
		if id == "silan" {
			if fields["type"] != "simple" || fields["parent_sku"] == "" || fields["category_name"] == "Outlet" || fields["category_name"] == "Offerte Stock Out" || strings.Contains(strings.ToUpper(fields["name"]), "ROLY") {
				continue
			}
			code := fields["parent_sku"]
			sku := strings.ToUpper(fields["sku"])
			shade := sku[strings.LastIndex(sku, "_")+1:]
			color := silanColors[shade]
			if color == "" {
				color = fields["colore"]
				shade = ""
			}
			if strings.EqualFold(fields["taglia"], "UNICA") {
				fields["taglia"] = ""
			}
			step, e := strconv.Atoi(fields["qty_increments"])
			if e != nil && fields["qty_increments"] != "" {
				return invalid
			}
			v = record{model: strings.ToUpper(code), sku: sku, name: fields["name"], description: fields["description"], color: color, shade: shade, size: fields["taglia"], image: fields["image"], price: fields["unit_price"], step: step, min: step}
		} else {
			if _, e := camac.Net(fields["Price"]); e != nil {
				continue
			}
			v = record{model: fields["Style Code"], sku: fields["Item"], name: fields["Product"] + " " + fields["Style Code"], description: fields["Description"], shade: fields["Col Fit"], color: fields["Colour"], size: fields["Size"], image: fields["Image"], price: fields["Price"], ean: fields["EAN13"]}
		}
		if e := c.append(id, v); e != nil {
			return e
		}
	}
	return nil
}

// Dizionario colori del tracciato Silan usato anche da KoalaShop.
var silanColors = map[string]string{
	"S00":   "UNICO",
	"S01":   "TRASPARENTE",
	"S02":   "TRICOLORE",
	"S03":   "CAMOUFLAGE",
	"S04":   "MULTICOLORE",
	"S05":   "ARCOBALENO",
	"S10":   "BIANCO",
	"S1020": "BIANCO-NERO",
	"S1021": "BIANCO-MARRONE",
	"S1030": "BIANCO-GIALLO",
	"S1040": "BIANCO-ARANCIONE",
	"S1050": "BIANCO-ROSSO",
	"S1051": "BIANCO-FUXIA",
	"S1060": "BIANCO-BLU",
	"S1064": "BIANCO-SKY BLU",
	"S1066": "BIANCO-AZZURRO",
	"S1080": "BIANCO-VERDE",
	"S1091": "BIANCO-VERDE TIFFANY",
	"S11":   "GRIGIO ACCIAIO",
	"S12":   "GRIGIO",
	"S13":   "GRIGIO MELANGE",
	"S14":   "GRIGIO ANTRACITE",
	"S15":   "GRIGIO POLVERE",
	"S16":   "GRAFITE",
	"S17":   "CREMA",
	"S18":   "GRANATA MELANGE",
	"S19":   "NERO MELANGE",
	"S20":   "NERO",
	"S21":   "MARRONE",
	"S22":   "CUOIO",
	"S23":   "AVANA",
	"S24":   "TORTORA",
	"S25":   "BEIGE",
	"S26":   "ECRU",
	"S27":   "SABBIA",
	"S28":   "KAKI",
	"S29":   "NATURALE",
	"S30":   "GIALLO",
	"S3050": "GIALLO-ROSSO",
	"S3060": "GIALLO-BLU",
	"S31":   "GIALLO LIMONE",
	"S32":   "GIALLO FLUO",
	"S33":   "GIALLO CHIARO",
	"S34":   "UVA",
	"S35":   "CEDRO",
	"S36":   "CILIEGIA",
	"S37":   "OLIVA",
	"S38":   "CAFFE",
	"S39":   "KIWI",
	"S40":   "ARANCIONE",
	"S41":   "PESCA",
	"S42":   "CIPRIA",
	"S43":   "ARANCIONE FLUO",
	"S44":   "ARANCIONE SCURO",
	"S45":   "ROSA PESCO",
	"S46":   "PEONIA",
	"S47":   "ROSA CHIARO",
	"S49":   "MATTONE",
	"S50":   "ROSSO",
	"S5020": "ROSSO-NERO",
	"S5060": "ROSSO-BLU",
	"S51":   "FUXIA",
	"S52":   "ROSA",
	"S53":   "ROSA MELANGE",
	"S54":   "ROSA CONFETTO",
	"S55":   "BORDEAUX",
	"S56":   "VIOLA",
	"S57":   "FUXIA FLUO",
	"S58":   "GLICINE",
	"S59":   "LILLA",
	"S60":   "BLU",
	"S6020": "BLU-NERO",
	"S61":   "BLU SCURO",
	"S62":   "BLU NAVY",
	"S63":   "ROYAL BLU",
	"S64":   "ROYAL MELANGE",
	"S65":   "SKY BLU",
	"S66":   "AZZURRO",
	"S67":   "TURCHESE",
	"S68":   "BLU MENTA",
	"S69":   "CELESTE",
	"S70":   "TURCHESE MELANGE",
	"S71":   "BLU NOTTE",
	"S72":   "CIELO",
	"S73":   "LAVANDA",
	"S74":   "BLU PETROLIO",
	"S75":   "JEANS",
	"S76":   "ARGENTO",
	"S77":   "VERDE BOTTIGLIA",
	"S78":   "VERDE MILITARE",
	"S79":   "VERDE CHIARO",
	"S80":   "VERDE",
	"S81":   "VERDE ACIDO",
	"S82":   "VERDE ACQUA",
	"S83":   "VERDE FELCE",
	"S84":   "VERDE FLUO",
	"S85":   "VERDE LIME",
	"S86":   "VERDE MELANGE",
	"S87":   "VERDE PETROLIO",
	"S88":   "VERDE MENTA",
	"S89":   "VERDE SCURO",
	"S90":   "SILVER",
	"S91":   "VERDE TIFFANY",
	"S92":   "ORO",
	"S93":   "RAME",
	"S94":   "VERDE PERA",
	"S95":   "VERDE FORESTA",
	"S96":   "VERDE PRATO",
	"S97":   "VERDE OLIVA",
	"S98":   "VERDE SMERALDO",
	"S99":   "MANDORLA",
}
