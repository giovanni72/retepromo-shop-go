package koala

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"

	"app/internal/supplierconnectors/camac"
)

func money4(n int64) string { return fmt.Sprintf("%d.%04d", n/10000, n%10000) }
func (c Catalog) malfini(r io.Reader) error {
	var feed struct {
		Rows []struct {
			Code   string `xml:"PAIR_CODE"`
			Name   string `xml:"PRODUCT_NAME"`
			Desc   string `xml:"DESCRIPTION"`
			Title  string `xml:"TITLE"`
			Images []struct {
				View string `xml:"view,attr"`
				URL  string `xml:",chardata"`
			} `xml:"IMAGES>IMAGE"`
			Attributes []struct {
				Name struct {
					Code string `xml:"code,attr"`
				} `xml:"NAME"`
				Value string `xml:"VALUE"`
			} `xml:"ATTRIBUTES>ATTRIBUTE"`
			Variants []struct {
				SKU   string `xml:"CODE"`
				Price string `xml:"PRICE"`
				Size  string `xml:"VARIANT_NAME"`
				EAN   string
				Qty   *int32 `xml:"STOCK_AMOUNT"`
			} `xml:"VARIANTS>VARIANT"`
		} `xml:"PRODUCT"`
	}
	if xml.NewDecoder(r).Decode(&feed) != nil {
		return invalid
	}
	for _, p := range feed.Rows {
		v := record{model: p.Code, name: p.Name, description: strings.TrimSpace(p.Title + " " + p.Desc)}
		for _, a := range p.Attributes {
			if a.Name.Code == "color" {
				v.color = a.Value
			}
		}
		for _, i := range p.Images {
			if v.image == "" || strings.EqualFold(i.View, "a") {
				v.image = i.URL
			}
		}
		for _, x := range p.Variants {
			v.sku = x.SKU
			v.size = x.Size
			v.ean = x.EAN
			v.price = x.Price
			if e := c.append("malfini", v); e != nil {
				return e
			}
			if x.Qty != nil {
				c.Stock["MAL-"+x.SKU] = max(0, int64(*x.Qty))
			}
		}
	}
	return nil
}

func (c Catalog) silicon(r io.Reader) error {
	var feed struct {
		Rows []struct {
			Code        string `xml:"codiceArticolo"`
			SKU         string `xml:"codicecompletoArticolo"`
			Name        string `xml:"titoloArticolo"`
			Description string `xml:"descrizioneArticolo"`
			Color       string `xml:"descrizioneSubCodice"`
			Image       string `xml:"fotoTh"`
			List        string `xml:"prezzoListino"`
			EAN         string `xml:"ean"`
		} `xml:"articolo"`
	}
	if xml.NewDecoder(r).Decode(&feed) != nil {
		return invalid
	}
	for _, x := range feed.Rows {
		list, _ := camac.Net(x.List)
		cents := (list*3825 + 500000) / 1000000
		if e := c.append("silicon", record{model: strings.ToUpper(x.Code), sku: strings.ReplaceAll(x.SKU, "/", ""), name: strings.TrimSpace(strings.TrimPrefix(x.Name, "*")), description: x.Description, image: strings.TrimSpace(x.Image), shade: strings.TrimPrefix(x.SKU, x.Code), color: x.Color, price: money4(cents * 100), ean: x.EAN}); e != nil {
			return e
		}
	}
	return nil
}

func (c Catalog) sols(r io.Reader) error {
	var feed struct {
		Products []struct {
			Model, Brand, Name, Description string
			Main                            string `json:"image_url"`
			Variants                        []struct {
				SKU, Color, Size string
				Price            json.Number
				Image            string `json:"image_url"`
			}
		}
	}
	d := json.NewDecoder(r)
	if d.Decode(&feed) != nil || d.Decode(new(any)) != io.EOF {
		return invalid
	}
	https := func(s string) string { return strings.Replace(s, "http://", "https://", 1) }
	for _, p := range feed.Products {
		for _, v := range p.Variants {
			if !strings.HasPrefix(p.Model, "SOL-") || !strings.HasPrefix(v.SKU, p.Model) {
				return invalid
			}
			if err := c.append("sols", record{model: p.Model[4:], brand: p.Brand, name: p.Name, description: p.Description, sku: v.SKU[4:], shade: strings.TrimSuffix(strings.TrimPrefix(v.SKU, p.Model), v.Size), color: v.Color, size: v.Size, price: string(v.Price), image: https(v.Image), main: https(p.Main)}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c Catalog) isacco(r io.Reader) error {
	b, e := bundle(r, "catalog.json", "colors.json", "sizes.json")
	if e != nil {
		return e
	}
	var colors, sizes map[string]string
	var feed struct {
		Items []struct {
			SKU, Name string
			Type      string `json:"type_id"`
			Price     json.Number
			Status    int
			Attr      []struct {
				Code  string `json:"attribute_code"`
				Value any
			} `json:"custom_attributes"`
		}
	}
	if json.Unmarshal(b["colors.json"], &colors) != nil || json.Unmarshal(b["sizes.json"], &sizes) != nil || json.Unmarshal(b["catalog.json"], &feed) != nil {
		return invalid
	}
	for _, x := range feed.Items {
		if x.Type != "simple" || x.Status != 1 {
			continue
		}
		a := map[string]string{}
		for _, v := range x.Attr {
			if v.Value != nil {
				a[v.Code] = fmt.Sprint(v.Value)
			}
		}
		if a["isacco_catalog_code"] == "" {
			continue
		}
		raw, _ := camac.Net(x.Price.String())
		cents := (raw + 122) / 244
		v := record{model: a["isacco_catalog_code"], sku: x.SKU, name: x.Name, description: html.UnescapeString(removeTags.ReplaceAllString(a["description"], " ")), shade: a["color"], color: strings.ReplaceAll(colors[a["color"]], "+", "-"), size: sizes[a["size"]], price: money4(cents * 100), image: "https://www.isacco.it/pub/media/catalog/product" + a["small_image"]}
		if err := c.append("isacco", v); err != nil {
			return err
		}
		if a["color"] != "" && v.color == "" || a["size"] != "" && v.size == "" {
			c.Products[modelKey(v.model)].Problem = "Opzione Isacco sconosciuta"
		}
	}
	return nil
}

func (c Catalog) gp(r io.Reader, discount string) error {
	rate, err := strconv.ParseFloat(strings.ReplaceAll(discount, ",", "."), 64)
	if err != nil || !(rate >= 0 && rate < 100) {
		return invalid
	}
	var feed struct {
		Products map[string]struct {
			Details struct {
				Model, Name, Description, Image, Type string
				Complete                              bool
				List                                  json.Number `json:"list_price"`
				Variants                              json.RawMessage
			}
		}
	}
	d := json.NewDecoder(r)
	if d.Decode(&feed) != nil || d.Decode(new(any)) != io.EOF {
		return invalid
	}
	price := func(raw json.Number) string {
		list, _ := camac.Net(raw.String())
		return money4(int64(float64(list)*(100-rate)/100 + 0.5))
	}
	for _, key := range slices.Sorted(maps.Keys(feed.Products)) {
		p := feed.Products[key].Details
		if !p.Complete {
			continue
		}
		if !strings.HasPrefix(p.Model, "GP-") {
			return invalid
		}
		v := record{model: p.Model[3:], name: p.Name, description: html.UnescapeString(removeTags.ReplaceAllString(p.Description, " ")), main: p.Image}
		if p.Type == "simple" {
			v.sku = modelKey(v.model)
			v.price = price(p.List)
			v.image = p.Image
			if err := c.append("gpitalia", v); err != nil {
				return err
			}
			continue
		}
		type variant struct {
			SKU, Color, Size, Image string
			List                    json.Number `json:"list_price"`
		}
		variants := map[string]variant{}
		if json.Unmarshal(p.Variants, &variants) != nil {
			var list []variant
			if json.Unmarshal(p.Variants, &list) != nil {
				return invalid
			}
			for _, x := range list {
				if _, ok := variants[x.SKU]; ok {
					return invalid
				}
				variants[x.SKU] = x
			}
		}
		for _, sku := range slices.Sorted(maps.Keys(variants)) {
			x := variants[sku]
			if !strings.HasPrefix(x.SKU, "GP-") {
				return invalid
			}
			v.sku = modelKey(x.SKU[3:])
			v.color = x.Color
			v.size = x.Size
			v.price = price(x.List)
			v.image = x.Image
			if err := c.append("gpitalia", v); err != nil {
				return err
			}
		}
	}
	return nil
}
