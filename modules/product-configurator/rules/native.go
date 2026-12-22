package rules

import (
	"bytes"
	"cmp"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"slices"
	"strconv"
	"strings"

	p "app/internal/configprotocol"
)

//go:embed native.gohtml
var nativeHTML string
var nativeTemplate = template.Must(template.New("quote").Parse(nativeHTML))

type printOption struct {
	Value, Label string
	Price        []pricePart
	Selected     bool
}

type printPosition struct {
	Name, Image string
	Options     []printOption
}

type nativeView struct {
	p.NativePage
	Selected        []p.NativeVariant
	Groups          []quantityGroup
	Sizes           []string
	Steps           []string
	Current         int
	Positions       []printPosition
	Files           []p.NativeOption
	Total, TotalNet int64
	Configuration   string
}

func (v nativeView) Text(it, en string) string {
	if s := v.Phrases[en]; s != "" {
		return s
	}
	if v.Locale == "en" {
		return en
	}
	return it
}

type pricePart struct {
	Amount, Tax string
}

func (v nativeView) Price(net, gross int64) []pricePart {
	excluded := pricePart{v.Money(net), v.Text("+ IVA", "+ VAT")}
	included := pricePart{v.Money(gross), v.Text("IVA inclusa", "incl. VAT")}
	switch v.PriceDisplay {
	case "exclusive":
		return []pricePart{excluded}
	case "both":
		return []pricePart{excluded, included}
	default:
		return []pricePart{included}
	}
}

func (v nativeView) Money(amount int64) string {
	currency := v.Currency
	if currency == "EUR" {
		currency = "€"
	}
	return fmt.Sprintf("%d%s%02d %s", amount/100, v.Text(",", "."), amount%100, currency)
}

type quantityGroup struct {
	Name, Photo, Color string
	Rows               []p.NativeVariant
	Cells              map[string]p.NativeVariant
}

func (v *nativeView) groupVariants() {
	groups := map[string]int{}
	sizes := map[string]bool{}
	for _, row := range v.Variants {
		row.Locked = v.Configuration != ""
		i, ok := groups[row.Group]
		if !ok {
			i = len(v.Groups)
			groups[row.Group] = i
			v.Groups = append(v.Groups, quantityGroup{Name: row.Group, Photo: row.Photo, Color: row.Color, Cells: map[string]p.NativeVariant{}})
		}
		g := &v.Groups[i]
		g.Rows = append(g.Rows, row)
		if row.Size != "" && v.Layout == "table" {
			if !sizes[row.Size] {
				sizes[row.Size] = true
				v.Sizes = append(v.Sizes, row.Size)
			}
			g.Cells[row.Size] = row
		}
	}
	slices.SortStableFunc(v.Groups, func(a, b quantityGroup) int { return strings.Compare(a.Name, b.Name) })
	order := strings.Fields("XXXS XXS XS S M L XL XXL 2XL XXXL 3XL 4XL 5XL 6XL 7XL 8XL")
	slices.SortStableFunc(v.Sizes, func(a, b string) int { return cmp.Compare(slices.Index(order, a), slices.Index(order, b)) })
}

func (v *nativeView) Unit() []pricePart {
	if v.Quantity == 0 {
		return nil
	}
	q := int64(v.Quantity)
	return v.Price((v.TotalNet+q/2)/q, (v.Total+q/2)/q)
}
func (v *nativeView) Number(i int) int { return i + 1 }

func renderNative(page p.NativePage) map[string]string {
	v := nativeView{NativePage: page, Total: page.Goods, TotalNet: page.GoodsNet}
	for _, row := range page.Variants {
		if row.Quantity > 0 {
			v.Selected = append(v.Selected, row)
		}
	}
	if v.Step == "" {
		v.Step = "quantity"
		if v.Printable {
			v.Step = "supply"
		}
	}
	if v.Mode == "" {
		v.Mode = "neutral"
	}
	if v.Step == "refresh" {
		v.Step = "quantity"
	}
	if v.Revision != "" {
		v.prepare()
		if v.Mode == "neutral" {
			v.Step = "quantity"
		} else if v.Error != "" && len(v.Positions) == 0 {
			v.Step = "quantity"
		} else if v.Configuration == "" {
			v.Step = "print"
			v.TotalNet = v.GoodsNet
			v.Total = v.Goods
		}
	}
	if v.Step == "quantity" {
		v.groupVariants()
	}
	if v.Printable {
		v.Steps = append(v.Steps, v.Text("Fornitura", "Supply"))
	}
	v.Steps = append(v.Steps, v.Text("Colori e quantità", "Colours and quantities"))
	v.Current = len(v.Steps) - 1
	if v.Mode == "print" && v.Step != "supply" {
		v.Steps = append(v.Steps, v.Text("Stampa", "Printing"), v.Text("File e conferma", "Artwork and confirmation"))
	}
	switch v.Step {
	case "supply":
		v.Current = 0
	case "print":
		v.Current++
	case "review":
		v.Current += 2
	}
	fragments := make(map[string]string)
	for _, view := range []string{"wizard", "link", "examples"} {
		var body bytes.Buffer
		if err := nativeTemplate.ExecuteTemplate(&body, view, &v); err != nil {
			return nil
		}
		fragments[view] = body.String()
	}
	return fragments
}

func (v *nativeView) positionImage(code string) string {
	if strings.HasPrefix(code, "https://") {
		return code
	}
	switch code {
	case "001", "002", "003", "004", "005", "006", "007", "011":
		return v.AssetURL + code + ".webp"
	case "008":
		return v.AssetURL + code + ".png"
	case "010":
		return v.AssetURL + code + ".jpg"
	}
	return ""
}

func (v *nativeView) Starting(printed bool) *p.NativeExample {
	var best *p.NativeExample
	for i := range v.Examples {
		row := &v.Examples[i]
		if printed {
			if row.Printed != nil && (best == nil || *row.Printed < *best.Printed) {
				best = row
			}
		} else if best == nil || row.Neutral < best.Neutral {
			best = row
		}
	}
	return best
}

type nativeLine struct {
	ID       int64 `json:"variant_id"`
	Quantity int   `json:"quantity"`
}

func (v *nativeView) prepare() {
	var prints []p.PrintChoice
	if v.Mode == "print" {
		if !v.Printable || len(v.Options) == 0 || v.Quantity < v.PrintMinimum {
			v.Error = v.Text("Stampa non disponibile per queste quantità.", "Printing unavailable for these quantities.")
			return
		}
		prints = v.printOptions()
		if v.Step != "review" {
			return
		}
		if len(prints) == 0 || v.Error != "" {
			return
		}
	}
	lines := []nativeLine{}
	for _, row := range v.Variants {
		if row.Quantity > 0 {
			lines = append(lines, nativeLine{row.ID, row.Quantity})
		}
	}
	var key [16]byte
	rand.Read(key[:])
	payload, err := json.Marshal(map[string]any{
		"product_id": v.ProductID, "country": v.Country, "currency": v.Currency,
		"revision": v.Revision, "total_gross": strconv.FormatInt(v.Total, 10),
		"request_key": hex.EncodeToString(key[:]), "lines": lines, "prints": prints,
	})
	if err == nil {
		v.Configuration = string(payload)
	}
}

func (v *nativeView) printOptions() []p.PrintChoice {
	var prints []p.PrintChoice
	indexes := map[int64]int{}
	chosen := map[int64]bool{}
	for _, o := range v.Options {
		index, ok := indexes[o.PositionID]
		if !ok {
			index = len(v.Positions)
			indexes[o.PositionID] = index
			v.Positions = append(v.Positions, printPosition{Name: o.Position, Image: v.positionImage(o.Image)})
		}
		position := &v.Positions[index]
		add := func(format string, net, amount int64) {
			value := fmt.Sprint(o.ID, "-", format)
			selected := slices.Contains(v.Choices, value)
			label := strings.TrimSpace(o.Technique + " " + format)
			position.Options = append(position.Options, printOption{Value: value, Label: label, Price: v.Price(net, amount), Selected: selected})
			if selected && v.Step == "review" {
				if chosen[o.PositionID] {
					v.Error = v.Text("Scegli una sola tecnica per posizione.", "Choose one technique per position.")
					return
				}
				chosen[o.PositionID] = true
				v.TotalNet += net
				v.Total += amount
				prints = append(prints, p.PrintChoice{CombinationID: o.ID, Format: format})
				if o.Upload {
					v.Files = append(v.Files, o)
				}
			}
		}
		if o.A3 == nil {
			add("", o.Net, o.Gross)
		} else {
			add("A4", o.Net, o.Gross)
			add("A3", o.A3Net, *o.A3)
		}
	}
	count := 0
	for _, choice := range v.Choices {
		if choice != "none" {
			count++
		}
	}
	if v.Step == "review" && v.Error == "" && (count == 0 || count != len(prints)) {
		v.Error = v.Text("Ricontrolla le tecniche di stampa.", "Review print techniques.")
	}
	return prints
}
