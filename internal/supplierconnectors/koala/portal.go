package koala

import (
	"app/internal/supplierconnectors/camac"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
)

func imacoKey(c, s string) string {
	norm := func(x string) string { return strings.ToUpper(strings.Join(strings.Fields(x), " ")) }
	s = norm(s)
	switch s {
	case "UN", "UNICO", "UNICA", "U", "TU":
		s = "UNICO"
	}
	return norm(strings.ReplaceAll(c, "/", "-")) + "\x00" + s
}
func (c Catalog) imaco(r io.Reader) error {
	files, e := bundle(r, "catalogo.csv", "schede.json")
	if e != nil {
		return e
	}
	var cards []struct {
		Product struct {
			Code                                        string `json:"codice_prodotto"`
			DescrizioneProdotto, Informazioni, Immagine string
			Singolo                                     json.Number
			IsOutlet                                    int
			CodiciVariante                              map[string]struct {
				Info   struct{ DescrizioneColore, FotoVariante string }
				Taglie map[string]struct{ Descrizione, DescrizioneColore, PrezzoSingolo, EAN string }
			}
		}
	}
	if json.Unmarshal(files["schede.json"], &cards) != nil {
		return invalid
	}
	index := map[string]map[string]record{}
	norm := func(s string) string { return strings.ToUpper(strings.Join(strings.Fields(s), " ")) }
	for _, x := range cards {
		p := x.Product
		if p.IsOutlet != 0 {
			continue
		}
		key := norm(p.Code)
		if key == "" || index[key] != nil {
			return invalid
		}
		pack, e := strconv.Atoi(p.Singolo.String())
		if e != nil || pack < 1 {
			return invalid
		}
		options := map[string]record{}
		index[key] = options
		for _, color := range p.CodiciVariante {
			for k, size := range color.Taglie {
				shade := size.DescrizioneColore
				if shade == "" {
					shade = color.Info.DescrizioneColore
				}
				label := size.Descrizione
				if label == "" {
					label = k
				}
				price := strings.NewReplacer("€", "", " ", "", "\u00a0", "").Replace(size.PrezzoSingolo)
				if strings.Contains(price, ",") {
					price = strings.ReplaceAll(price, ".", "")
				}
				net, err := camac.Net(price)
				if err != nil {
					continue
				}
				opt := imacoKey(shade, label)
				if _, dup := options[opt]; dup {
					return invalid
				}
				options[opt] = record{model: strings.Trim(separators.ReplaceAllString(key, "-"), "-"), name: p.DescrizioneProdotto, description: p.Informazioni, main: p.Immagine, image: color.Info.FotoVariante, color: shade, size: label, price: money4((net + 50) / 100 * 100), ean: size.EAN, min: pack, step: pack}
			}
		}
	}
	return legacyCSV(files["catalogo.csv"], 10, func(f []string) error {
		options := index[norm(f[0])]
		if options == nil {
			return nil
		}
		v, ok := options[imacoKey(f[7], f[8])]
		if !ok {
			return fmt.Errorf("Variante Imaco non trovata sul portale: %s", f[4])
		}
		v.brand = f[1]
		v.sku = strings.Trim(separators.ReplaceAllString(norm(f[4]), "-"), "-")
		return c.append("imaco", v)
	})
}

func (c Catalog) torregrossa(r io.Reader) error {
	type price struct{ Customer json.Number }
	type picture struct{ URL string }
	var feed struct {
		Data []struct {
			Model, Name, Description string
			Type                     string `json:"product_type"`
			Flags                    struct{ Active bool }
			Manufacturer             struct{ Name string }
			Price                    price
			Stock                    struct {
				Packs   int
				Minimum int `json:"min_order_qty"`
			}
			Images struct {
				Main    picture
				Gallery []picture
			}
			Variants []struct {
				SKU        string
				Status     bool
				Price      price
				Attributes struct{ Color, Size string }
				Image      picture
			}
		}
	}
	d := json.NewDecoder(r)
	if d.Decode(&feed) != nil || d.Decode(new(any)) != io.EOF {
		return invalid
	}
	image := func(s string) string {
		if strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "//") {
			s = "https://www.grafichetorregrossa.it" + s
		}
		return strings.ReplaceAll(s, " ", "%20")
	}
	for _, p := range feed.Data {
		if !p.Flags.Active {
			continue
		}
		v := record{model: p.Model, name: p.Name, description: p.Description, brand: p.Manufacturer.Name, min: p.Stock.Minimum, step: p.Stock.Packs, main: image(p.Images.Main.URL)}
		var gallery []string
		addPicture(&gallery, "torregrossa", v.main)
		for _, pic := range p.Images.Gallery {
			addPicture(&gallery, "torregrossa", image(pic.URL))
		}
		if len(gallery) > 0 {
			v.main = gallery[0]
		}
		if p.Type == "simple" && len(p.Variants) == 0 {
			v.sku = p.Model
			v.price = p.Price.Customer.String()
			v.image = v.main
			if e := c.append("torregrossa", v); e != nil {
				return e
			}
			if len(gallery) > 0 {
				c.Products[modelKey(v.model)].Images = gallery
			}
			continue
		}
		if p.Type != "configurable" {
			return invalid
		}
		for _, x := range p.Variants {
			if !x.Status {
				continue
			}
			v.sku = x.SKU
			v.color = x.Attributes.Color
			v.size = x.Attributes.Size
			v.price = x.Price.Customer.String()
			v.image = image(x.Image.URL)
			if e := c.append("torregrossa", v); e != nil {
				return e
			}
			if len(gallery) > 0 {
				c.Products[modelKey(v.model)].Images = gallery
			}
		}
	}
	return nil
}

type topItem struct {
	CatalogReference, SKU string
	Prices                []struct {
		Quantity int
		Price    json.Number
	}
	Warehouses []struct {
		ID    string
		Stock *int32
	}
}

func topStock(rows []topItem) (map[string]int64, error) {
	values := map[string]int64{}
	for _, x := range rows {
		key := "TTX-" + strings.ToUpper(x.SKU)
		if x.SKU == "" || strings.TrimSpace(x.SKU) != x.SKU || x.CatalogReference == "" {
			return nil, invalid
		}
		if _, dup := values[key]; dup {
			return nil, invalid
		}
		for _, w := range x.Warehouses {
			if w.ID != "toptex" {
				continue
			}
			if _, dup := values[key]; dup || w.Stock == nil {
				return nil, invalid
			}
			values[key] = max(int64(*w.Stock), 0)
		}
		if _, ok := values[key]; !ok {
			return nil, invalid
		}
	}
	if len(values) == 0 {
		return nil, invalid
	}
	return values, nil
}
func (c Catalog) toptex(r io.Reader) error {
	type localized struct{ IT string }
	var feed struct {
		Prices, Stock []topItem
		Products      []struct {
			CatalogReference, SaleState, Brand string
			Designation, Description           localized
			Images                             any
			Colors                             []struct {
				SaleState string
				Colors    localized
				Packshots any
				Sizes     []struct {
					SKU, SaleState, Size string
					SizeCountry          localized
					UnitsPerBox          int
					OrderMode            []string
				}
			}
		}
	}
	d := json.NewDecoder(r)
	if d.Decode(&feed) != nil || d.Decode(new(any)) != io.EOF {
		return invalid
	}
	stock, err := topStock(feed.Stock)
	if err != nil {
		return err
	}
	refs := map[string]string{}
	for _, x := range feed.Stock {
		refs[x.SKU] = x.CatalogReference
	}
	prices := map[string]map[int]int64{}
	for _, x := range feed.Prices {
		if refs[x.SKU] != x.CatalogReference || prices[x.SKU] != nil || len(x.Prices) == 0 {
			return invalid
		}
		tiers := map[int]int64{}
		for _, t := range x.Prices {
			net, e := camac.Net(t.Price.String())
			if t.Quantity < 1 || e != nil || tiers[t.Quantity] != 0 {
				return invalid
			}
			tiers[t.Quantity] = net
		}
		prices[x.SKU] = tiers
	}
	for _, p := range feed.Products {
		if p.SaleState == "discontinued_item" {
			continue
		}
		if p.SaleState != "active" || p.Brand == "" || p.Designation.IT == "" {
			return invalid
		}
		var gallery []string
		blocked := topImages(p.Images, &gallery)
		for _, color := range p.Colors {
			if color.SaleState == "discontinued_item" {
				continue
			}
			if color.SaleState != "active" {
				return invalid
			}
			var photos []string
			if topImages(color.Packshots, &photos) {
				blocked = true
			}
			cover := ""
			if len(photos) > 0 {
				cover = photos[0]
			}
			for _, src := range photos {
				addPicture(&gallery, "toptex", src)
			}
			for _, x := range color.Sizes {
				if x.SaleState == "discontinued_item" {
					continue
				}
				if x.SaleState != "active" || refs[x.SKU] != p.CatalogReference || len(prices[x.SKU]) == 0 || !slices.Contains(x.OrderMode, "unite") || x.UnitsPerBox < 0 {
					return invalid
				}
				tiers := prices[x.SKU]
				minimum := slices.Min(slices.Collect(maps.Keys(tiers)))
				size := x.SizeCountry.IT
				if size == "" {
					size = x.Size
				}
				v := record{model: p.CatalogReference, sku: x.SKU, brand: p.Brand, name: p.Designation.IT, description: removeTags.ReplaceAllString(p.Description.IT, " "), color: color.Colors.IT, size: size, price: money4(tiers[minimum]), min: minimum, step: x.UnitsPerBox, image: cover}
				if _, dup := c.owners["TTX-"+strings.ToUpper(x.SKU)]; dup {
					return invalid
				}
				if err := c.append("toptex", v); err != nil {
					return err
				}
				variants := c.Products[modelKey(v.model)].Variants
				variants[len(variants)-1].NetTiers = tiers
				c.Stock["TTX-"+strings.ToUpper(x.SKU)] = stock["TTX-"+strings.ToUpper(x.SKU)]
			}
		}
		if product := c.Products[modelKey(p.CatalogReference)]; product != nil {
			product.Images = gallery
			if blocked {
				product.Images = nil
				for i := range product.Variants {
					product.Variants[i].Image = ""
				}
			}
		}
	}
	return nil
}

func addPicture(images *[]string, id, src string) {
	if len(*images) < 13 && ImageURL(id, src) && !slices.Contains(*images, src) {
		*images = append(*images, src)
	}
}

// The portal may withhold the media library until its conditions are accepted.
func topImages(data any, images *[]string) bool {
	switch x := data.(type) {
	case string:
		if strings.HasPrefix(x, "//") {
			x = "https:" + x
		} else if !strings.Contains(x, ":") {
			x = "https://" + x
		}
		addPicture(images, "toptex", strings.ReplaceAll(x, " ", "%20"))
	case []any:
		for _, v := range x {
			if topImages(v, images) {
				return true
			}
		}
	case map[string]any:
		if x["error"] != nil {
			return true
		}
		if topImages(x["FACE"], images) {
			return true
		}
		for _, k := range slices.Sorted(maps.Keys(x)) {
			if k != "FACE" && topImages(x[k], images) {
				return true
			}
		}
	}
	return false
}
