package koala

import (
	"app/internal/supplierconnectors/camac"
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"

	"io"
	"regexp"
	"slices"
	"strings"
)

var catalogs = map[string]string{
	"imaco":       "catalogo.csv + schede.json (.zip)",
	"toptex":      "products + prices + stock.json",
	"torregrossa": "products.json",
	"makito":      "alldatafile_ita.xml + pricefile.xml (.zip)",
	"rossini":     "prodotti.csv + stocks.csv + listino.csv (+ chef.csv, health.csv) (.zip)",
	"socim":       "articoli.xml + abbigliamento.csv + antinf.csv + calzature.csv + metaxuno.csv + xild.csv (+ note.xml) (.zip)",
	"malfini":     "xml_feed.xml",
	"silicon":     "export-prodotti.xml",
	"gpitalia":    "feed.json",
	"sols":        "products.json",
	"isacco":      "catalog.json + colors.json + sizes.json (.zip)",
	"james_ross":  "products.json",
	"basic":       "prodotti.json",
	"silan":       "silan_master_file_full.csv",
	"portwest":    "product_sheet.csv",
	"logica":      "GIACENZE.csv",
	"sipec":       "database_anagrafiche_articoli.json",
	"promit":      "listino_promit.json",
	"stricker":    "products_IT.json + optionals_IT.json (.zip)",
}

func CatalogFiles() map[string]string { return catalogs }

var imagePaths = map[string]*regexp.Regexp{
	"socim":       regexp.MustCompile(`^https://b2b\.socim\.it/Web/javax\.faces\.resource/AR%253B%253B([a-zA-Z0-9._-]|%20)+\.jsf\?ln=smeupImages$`),
	"imaco":       regexp.MustCompile(`^https://store\.imacosrl\.com/upload/immagini_prodotto/[a-zA-Z0-9_./%-]+\.(?i:bmp|jpg|jpeg|png)$`),
	"toptex":      regexp.MustCompile(`^https://(cdn\.toptex\.com|media\.toptex\.com|media\.europeancatalog\.com)/[a-zA-Z0-9_./%-]+\.(?i:jpg|jpeg|png|webp)$`),
	"torregrossa": regexp.MustCompile(`^https://www\.grafichetorregrossa\.it/storage/[a-zA-Z0-9_./%-]+\.(?i:jpg|jpeg|png|webp)(\?v=[0-9]+)?$`),
	"makito":      regexp.MustCompile(`^https://imgresources\.makito\.es/media/img_web/[a-zA-Z0-9_./%-]+\.(?i:jpg|jpeg|png)$`),
	"rossini":     regexp.MustCompile(`^https://rossini1969\.it/ecommerce/immagini540/[a-zA-Z0-9_-]+\.jpg$`),
	"malfini":     regexp.MustCompile(`^https://api\.malfini\.com/image/product/[A-Za-z0-9_./~-]+\.(?i:jpg|png)$`),
	"silicon":     regexp.MustCompile(`^https://www\.siliconsrl\.it/media/catalog/product/[A-Za-z0-9_./-]+\.(?i:jpg|jpeg|png)$`),
	"sols":        regexp.MustCompile(`^https://s7v3\.scene7\.com/is/image/soloinvest/[A-Za-z0-9_-]+(\?\$big_image_web\$)?$`),
	"isacco":      regexp.MustCompile(`^https://www\.isacco\.it/pub/media/catalog/product/[A-Za-z0-9_./%-]+\.(?i:jpg|png|jpeg)$`),
	"gpitalia":    regexp.MustCompile(`^https://shop\.divisalavoro\.com/WebRoot/epagesIT/Shops/54770/[a-zA-Z0-9_./%-]+\.(?i:jpg|jpeg|png)$`),
	"james_ross":  regexp.MustCompile(`^https://www\.jamesross\.it/images/products/[a-zA-Z0-9_.-]+\.(?i:jpg|jpeg|png)$`),
	"basic":       regexp.MustCompile(`^https://basicweb\.it/images/products/[a-zA-Z0-9_.%-]+\.(?i:jpg|jpeg|png)$`),
	"silan":       regexp.MustCompile(`^https://www\.silanpromozioni\.com/media/catalog/product/[a-zA-Z0-9_./%-]+\.(?i:jpg|jpeg|png)$`),
	"portwest":    regexp.MustCompile(`^https://d11ak7fd9ypfb7\.cloudfront\.net/styles1100px/[a-zA-Z0-9_.-]+\.(?i:jpg|jpeg|png)$`),
	"logica":      logicaImage,
	"sipec":       regexp.MustCompile(`^https://media\.on-gadget\.com/media/filer_public/[a-zA-Z0-9_./%-]+\.(?i:jpg|jpeg|webp|png)$`),
	"promit":      regexp.MustCompile(`^https://catalogs-online\.com/images/[a-zA-Z0-9_./%-]+\.(?i:jpg|jpeg|webp|png)$`),
	"stricker":    regexp.MustCompile(`^https://www\.stricker-europe\.com/fotos/produtos/[a-zA-Z0-9_.-]+\.(?i:jpg|jpeg|webp|png)$`),
}

func ImageURL(id, path string) bool {
	re := imagePaths[id]
	return re != nil && len(path) < 512 && !strings.Contains(path, "..") && re.MatchString(path)
}

type record struct {
	shade                                                                      string
	model, sku, brand, name, description, color, size, ean, price, image, main string
	min, step                                                                  int
}

func modelKey(model string) string { return strings.Join(strings.Fields(strings.ToUpper(model)), "-") }
func (c Catalog) append(id string, v record) error {
	src := Sources[id]
	v.model = modelKey(v.model)
	v.sku = strings.ToUpper(strings.TrimSpace(v.sku))
	if v.model == "" || v.sku == "" || strings.ContainsAny(v.model+v.sku, "\r\n\x00") {
		return invalid
	}
	sku := src.Prefix + v.sku
	if v.brand == "" {
		v.brand = src.Name
	}
	p := c.Products[v.model]
	if p == nil {
		p = &camac.Product{Model: src.Prefix + v.model, Name: strings.TrimSpace(v.name), Description: strings.TrimSpace(v.description), Packs: int64(max(1, v.step)), Minimum: max(1, v.min)}
		if p.Name == "" {
			p.Name = p.Model
		}
		c.Products[v.model] = p
		c.Brands[v.model] = v.brand
	}
	if prior, ok := c.owners[sku]; ok {
		p.Problem = "SKU duplicato: " + sku
		c.Products[prior].Problem = p.Problem
		delete(c.Prices, sku)
		return nil
	}
	c.owners[sku] = v.model
	if p.Packs != int64(max(1, v.step)) || p.Minimum != max(1, v.min) {
		p.Problem = "Multipli diversi tra varianti"
	}
	if c.Brands[v.model] != v.brand {
		p.Problem = "Marchi discordanti"
	}
	net, e := camac.Net(v.price)
	if e != nil {
		p.Problem = "Prezzo mancante o non valido"
	}
	if e == nil {
		c.Prices[sku] = net
	}
	if !ImageURL(id, v.image) {
		v.image = ""
	}
	if len(p.Images) == 0 {
		if ImageURL(id, v.main) {
			p.Images = []string{v.main}
		} else if v.image != "" {
			p.Images = []string{v.image}
		}
	}
	color := strings.TrimSpace(strings.ReplaceAll(v.color, "/", "-"))
	size := strings.TrimSpace(strings.ToUpper(v.size))
	c.shades[sku] = strings.TrimSpace(v.shade)
	p.Variants = append(p.Variants, camac.Variant{SKU: sku, Color: color, Size: size, Image: v.image, Net: net, EAN: v.ean})
	return nil
}

func List(id string, r io.Reader, discount string) (Catalog, error) {
	if id == "logica" {
		return Logica(r)
	}
	c := newCatalog()
	var err error
	switch id {
	case "imaco":
		err = c.imaco(r)
	case "toptex":
		err = c.toptex(r)
	case "torregrossa":
		err = c.torregrossa(r)
	case "makito":
		err = c.makito(r)
	case "socim":
		err = c.socim(r)
	case "rossini":
		err = c.rossini(r)
	case "malfini":
		err = c.malfini(r)
	case "silicon":
		err = c.silicon(r)
	case "gpitalia":
		err = c.gp(r, discount)
	case "isacco":
		err = c.isacco(r)
	case "sols":
		err = c.sols(r)
	case "basic":
		err = c.basic(r)
	case "james_ross":
		err = c.jrc(r, discount)
	case "silan",
		"portwest":
		err = c.apparel(id, r)
	case "sipec", "promit":
		err = c.promotional(id, r)
	case "stricker":
		err = c.stricker(r)
	default:
		return Catalog{}, errors.New("Catalogo non disponibile per questo fornitore")
	}
	if err != nil {
		return Catalog{}, err
	}
	if len(c.Products) == 0 || len(c.Prices) == 0 {
		return Catalog{}, invalid
	}
	for _, p := range c.Products {
		normalizeAxes(p, c.shades)
		if p.Problem != "" {
			for _, v := range p.Variants {
				delete(c.Prices, v.SKU)
			}
		}
	}
	if len(c.Prices) == 0 {
		return Catalog{}, invalid
	}
	return c, nil
}

func (c Catalog) promotional(id string, r io.Reader) error {
	d := json.NewDecoder(r)
	d.UseNumber()
	var items []map[string]any
	if d.Decode(&items) != nil || d.Decode(new(any)) != io.EOF {
		return invalid
	}
	for _, item := range items {
		get := func(key string) string {
			switch x := item[key].(type) {
			case string:
				return strings.TrimSpace(x)
			case json.Number:
				return x.String()
			}
			return ""
		}
		v := record{sku: get("codice"), ean: get("ean")}
		if id == "sipec" {
			v.model = strings.ToUpper(get("prodotto__codice"))
			v.sku = strings.ToUpper(v.sku)
			v.brand = get("brand")
			v.name = get("titolo_it")
			v.description = get("descrizione_it")
			if long := get("descrizione_lunga_it"); long != "" {
				v.description = long
			}
			v.shade = get("colore_codice")
			v.color = get("colore_nome_it")
			if ink := get("colore_inchiostro"); ink != "" {
				v.color = strings.TrimSpace(v.color + " (inchiostro " + ink + ")")
			}
			v.size = get("taglia")
			v.price = get("prezzo_listino_rivenditore")
			v.image, _, _ = strings.Cut(get("link_immagine"), ",")
		} else {
			v.model = get("articolo_padre")
			v.name = get("nome_articolo")
			v.description = get("descrizione_articolo")
			v.shade = get("colore_articolo")
			v.color = get("deco_colore_articolo")
			if v.color == "" {
				v.color = get("colore_articolo")
			}
			v.size = get("taglia_articolo")
			v.price = get("Listino_rivenditori")
			links, _ := item["Link_Foto"].(map[string]any)
			switch x := links["Foto"].(type) {
			case string:
				v.image = x
			case []any:
				for _, raw := range x {
					url, _ := raw.(string)
					if ImageURL(id, url) && (v.image == "" || strings.Contains(url, "/700x700/")) {
						v.image = url
					}
				}
			}
		}
		if e := c.append(id, v); e != nil {
			return e
		}
	}
	return nil
}

func bundle(r io.Reader, names ...string) (map[string][]byte, error) {
	return optionalBundle(r, names, nil)
}

func optionalBundle(r io.Reader, names, optional []string) (map[string][]byte, error) {
	data, e := io.ReadAll(io.LimitReader(r, 192<<20+1))
	if e != nil || len(data) > 192<<20 {
		return nil, invalid
	}
	z, e := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if e != nil {
		return nil, invalid
	}
	files := map[string][]byte{}
	remaining := int64(192 << 20)
	for _, f := range z.File {
		if !slices.Contains(names, f.Name) && !slices.Contains(optional, f.Name) {
			continue
		}
		if _, dup := files[f.Name]; dup || f.UncompressedSize64 > uint64(remaining) {
			return nil, invalid
		}
		rd, e := f.Open()
		if e != nil {
			return nil, invalid
		}
		b, e := io.ReadAll(io.LimitReader(rd, remaining+1))
		rd.Close()
		remaining -= int64(len(b))
		if e != nil || remaining < 0 {
			return nil, invalid
		}
		files[f.Name] = b
	}
	for _, name := range names {
		if files[name] == nil {
			return nil, errors.New("File mancanti nello ZIP del fornitore")
		}
	}
	return files, nil
}

func (c Catalog) stricker(r io.Reader) error {
	files, e := bundle(r, "products_IT.json", "optionals_IT.json")
	if e != nil {
		return e
	}
	type product struct{ ProdReference, Name, Brand, MainImage, Description string }
	var products []product
	var rows []struct {
		ProdReference, Sku, ColorCode, ColorDesc1, Size, OptionalImage1 string
		YourPrice, Price1                                               json.Number
	}
	if json.Unmarshal(files["products_IT.json"], &products) != nil || json.Unmarshal(files["optionals_IT.json"], &rows) != nil {
		return invalid
	}
	index := map[string]product{}
	for _, p := range products {
		if p.ProdReference == "" || index[p.ProdReference].ProdReference != "" {
			return invalid
		}
		index[p.ProdReference] = p
	}
	const base = "https://www.stricker-europe.com/fotos/produtos/"
	for _, x := range rows {
		p, ok := index[x.ProdReference]
		if !ok {
			continue
		}
		price := string(x.YourPrice)
		if _, err := camac.Net(price); err != nil {
			price = string(x.Price1)
		}
		v := record{model: strings.ToUpper(x.ProdReference), sku: strings.ToUpper(x.Sku), brand: p.Brand, name: p.Name, description: p.Description, shade: x.ColorCode, color: x.ColorDesc1, size: x.Size, price: price, image: base + x.OptionalImage1, main: base + p.MainImage}
		if err := c.append("stricker", v); err != nil {
			return err
		}
	}
	return nil
}

// Supplier codes distinguish two colourways with the same translated name.
func normalizeAxes(p *camac.Product, codes map[string]string) {
	sizes := slices.ContainsFunc(p.Variants, func(v camac.Variant) bool { return v.Size != "" })
	labels := map[string]map[string]bool{}
	for i := range p.Variants {
		v := &p.Variants[i]
		if v.Color == "" {
			v.Color = "UNICO"
		}
		if v.Size == "" && sizes {
			v.Size = "UNICA"
		}
		name := strings.ToUpper(v.Color)
		if labels[name] == nil {
			labels[name] = map[string]bool{}
		}
		labels[name][codes[v.SKU]] = true
	}
	seen := map[[2]string]bool{}
	for i := range p.Variants {
		v := &p.Variants[i]
		if code := codes[v.SKU]; code != "" && len(labels[strings.ToUpper(v.Color)]) > 1 {
			v.Color += " (" + code + ")"
		}
		key := [2]string{strings.ToUpper(v.Color), strings.ToUpper(v.Size)}
		if seen[key] {
			p.Problem = "Combinazione colore e taglia duplicata"
		}
		seen[key] = true
	}
}
