package camac

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type Item struct {
	SKU, Name     string
	Price, Weight json.Number
	Status        int
	Extension     struct {
		Websites []int `json:"website_ids"`
	} `json:"extension_attributes"`
	Attributes []struct {
		Code  string `json:"attribute_code"`
		Value any
	} `json:"custom_attributes"`
	Gallery []struct {
		File     string
		Disabled bool
		Types    []string
	} `json:"media_gallery_entries"`
}
type Page struct {
	Items []Item
	Total int `json:"total_count"`
}
type Product struct {
	Minimum                                     int      `json:",omitempty"`
	ExcludedSKUs                                []string `json:",omitempty"`
	Model, Name, Description, Problem, Excluded string
	Weight                                      string
	Packs                                       int64
	Images                                      []string
	Variants                                    []Variant
}
type Variant struct {
	NetTiers                     map[int]int64 `json:",omitempty"`
	PriceSource                  string        `json:",omitempty"`
	SKU, Color, Size, EAN, Image string
	Net                          int64
}
type Options map[string]map[string]string

var OptionNames = []string{"camac_tessuto", "camac_fit", "camac_certificazione"}
var baseCode = regexp.MustCompile("^[A-Z0-9]+$")
var tags = regexp.MustCompile("<[^>]+>")

func Labels(data []byte) (map[string]string, error) {
	var entries []struct {
		Label string
		Value any
	}
	if json.Unmarshal(data, &entries) != nil {
		return nil, errors.New("elenco Camac non valido")
	}
	result := map[string]string{}
	for _, entry := range entries {
		id := fmt.Sprint(entry.Value)
		name := strings.TrimSpace(entry.Label)
		if brandCode.MatchString(id) && name != "" {
			result[id] = name
		}
	}
	if len(result) == 0 {
		return nil, errors.New("elenco Camac vuoto")
	}
	return result, nil
}

func (item Item) attrs() map[string]string {
	a := map[string]string{}
	for _, v := range item.Attributes {
		if v.Value != nil {
			a[v.Code] = strings.TrimSpace(fmt.Sprint(v.Value))
		}
	}
	return a
}
func (item Item) images() []string {
	paths := []string{}
	for _, g := range item.Gallery {
		if g.Disabled || !mediaPath.MatchString(g.File) || strings.Contains(g.File, "..") || slices.Contains(paths, g.File) {
			continue
		}
		if slices.Contains(g.Types, "image") {
			paths = slices.Insert(paths, 0, g.File)
		} else {
			paths = append(paths, g.File)
		}
	}
	return paths
}
func exclude(item Item, a map[string]string) string {
	if item.Status == 2 {
		return "Disabilitato"
	}
	sites := item.Extension.Websites
	if sites != nil && (len(sites) == 0 || len(sites) == 1 && sites[0] == 2) {
		return "Sito non abilitato"
	}
	type label struct {
		Label string
		Value any
	}
	var list []label
	raw := []byte(a["product_labels"])
	if json.Unmarshal(raw, &list) != nil {
		var m map[string]label
		if json.Unmarshal(raw, &m) == nil {
			for key, l := range m {
				if l.Label == "" {
					l.Label = key
				}
				list = append(list, l)
			}
		}
	}
	for _, v := range list {
		if v.Label == "stockout" && fmt.Sprint(v.Value) == "1" {
			return v.Label
		}
	}
	return ""
}
func packs(a map[string]string) int64 {
	field := "camac_imballo"
	switch a["camac_order"] {
	case "103":
		field = "camac_cartone"
	case "102", "105":
	default:
		return 1
	}
	n, _ := strconv.ParseInt(a[field], 10, 32)
	return n
}
func description(a map[string]string, opts Options) (string, error) {
	parts := []string{strings.TrimSpace(html.UnescapeString(tags.ReplaceAllString(a["short_description"], " ")))}
	if n, err := strconv.ParseFloat(a["camac_peso_tessuto"], 64); err == nil && n > 0 {
		parts = append(parts, fmt.Sprintf("Grammatura: %g g/m²", n))
	}
	for i, code := range OptionNames {
		labels := []string{}
		for _, v := range strings.Split(a[code], ",") {
			id := strings.TrimSpace(v)
			if id == "" || id == "0" {
				continue
			}
			l := opts[code][id]
			if l == "" {
				return "", fmt.Errorf("opzione %s mancante (%s)", code, id)
			}
			if !slices.Contains(labels, l) {
				labels = append(labels, l)
			}
		}
		if len(labels) > 0 {
			parts = append(parts, []string{"Tessuto", "Vestibilità", "Certificazioni"}[i]+": "+strings.Join(labels, ", "))
		}
	}
	var care map[string]json.RawMessage
	if json.Unmarshal([]byte(a["camac_simboli"]), &care) == nil {
		for _, key := range []string{"CE", "LA", "SE", "CA", "AS", "SR"} {
			var values []string
			if key == "CE" && a["camac_certificazione"] != "" && a["camac_certificazione"] != "0" {
				continue
			}
			if json.Unmarshal(care[key], &values) == nil && len(values) > 0 {
				parts = append(parts, strings.Join(values, ", "))
			}
		}
	}
	var sizes map[string]map[string]any
	if json.Unmarshal([]byte(a["camac_misure"]), &sizes) == nil {
		for _, s := range slices.Sorted(maps.Keys(sizes)) {
			dims := []string{}
			for _, key := range []string{"l", "h"} {
				if n, e := strconv.ParseFloat(fmt.Sprint(sizes[s][key]), 64); e == nil && n > 0 {
					dims = append(dims, fmt.Sprintf("%s %g cm", key, n))
				}
			}
			if len(dims) > 0 {
				parts = append(parts, s+": "+strings.Join(dims, ", "))
			}
		}
	}
	return strings.TrimSpace(strings.Join(parts, "\n")), nil
}

func Normalize(base Item, children []Item, opts Options) Product {
	code, _, _ := strings.Cut(base.SKU, "-")
	a := base.attrs()
	p := Product{Model: Prefix + code, Name: strings.ToUpper(strings.TrimSpace(base.Name) + " " + code), Weight: base.Weight.String(), Images: base.images(), Excluded: exclude(base, a)}
	if !baseCode.MatchString(code) || strings.TrimSpace(base.Name) == "" {
		p.Problem = "Modello o nome mancante"
		return p
	}
	desc, err := description(a, opts)
	if err != nil {
		p.Problem = err.Error()
	}
	if desc == "" {
		desc = base.Name
	}
	p.Description = desc
	seen := map[string]bool{}
	for _, child := range children {
		attrs := child.attrs()
		if exclude(child, attrs) != "" {
			p.ExcludedSKUs = append(p.ExcludedSKUs, Prefix+strings.ToUpper(child.SKU))
			continue
		}
		parts := strings.SplitN(child.SKU, "-", 3)
		sku := Prefix + strings.ToUpper(child.SKU)
		if len(parts) != 3 || parts[0] != code || parts[1] == "" || parts[2] == "" || seen[sku] {
			p.Problem = "SKU non valido o duplicato: " + sku
			continue
		}
		seen[sku] = true
		pack := packs(attrs)
		if pack <= 0 || p.Packs != 0 && p.Packs != pack {
			p.Problem = "Confezioni non valide o incompatibili"
		}
		p.Packs = pack
		net, _ := Net(child.Price.String())
		color := attrs["camac_color_name"]
		if color == "" {
			color = parts[1]
		}
		v := Variant{SKU: sku, Color: strings.ToLower(color), Size: strings.ToUpper(parts[2]), EAN: attrs["camac_ean"], Net: net}
		if imgs := child.images(); len(imgs) > 0 {
			v.Image = imgs[0]
			if len(p.Images) == 0 {
				p.Images = imgs[:1]
			}
		}
		p.Variants = append(p.Variants, v)
	}
	if len(p.Variants) == 0 && p.Problem == "" {
		p.Excluded = "Nessuna variante disponibile"
	}
	slices.SortFunc(p.Variants, func(a, b Variant) int { return strings.Compare(a.SKU, b.SKU) })
	return p
}
