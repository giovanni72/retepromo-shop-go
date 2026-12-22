package products

import (
	texts "app/resources/translations"
	"strings"

	"go.laravel.com/web"

	"app/handlers/shop/productcustomizations"
	p "app/internal/configprotocol"
	"app/support/catalog"
	"app/support/fiscal"
	"app/support/shoplocale"
)

func nativeQuote(r *web.Request, item product, axes []publicAxis, variants []variant, limits map[int64]int, tariff fiscal.Tariff, data *configuratorData, selected *variant, quantity int, digest, priceDisplay string, render func(map[string]string) *web.Response) *web.Response {
	locale := shoplocale.Current(r)
	path := func(url string) string { return shoplocale.For(r).Path(locale, url) }
	page := p.NativePage{
		PriceDisplay: priceDisplay,
		AssetURL:     "/module-assets/product-configurator/" + digest + "/", Model: item.Model, Image: item.Image, Layout: data.QuantityLayout, Locale: shoplocale.Text(r, "it", "en"), Phrases: texts.Localized(r, "configurator", locale), Product: item.Name, ProductID: item.ID,
		ProductURL: path("/products/" + item.Slug),
		Action:     path("/products/"+item.Slug+"/configure/"+digest) + "?country=" + tariff.Country + "#product-quote",
		CartURL:    path("/cart/configurations/" + digest),
		Token:      r.Session().Token(), Country: tariff.Country, Currency: tariff.Currency,
		Minimum: catalog.FirstQuantity(item.MinimumQuantity, item.Packs),
		Packs:   item.Packs, Printable: data.Minimum != nil,
	}
	for _, ex := range data.Examples {
		example := p.NativeExample{Quantity: ex.Quantity, Neutral: ex.Neutral, NeutralNet: ex.NeutralNet, Printed: ex.Printed}
		if ex.PrintedNet != nil {
			example.PrintedNet = *ex.PrintedNet
		}
		page.Examples = append(page.Examples, example)
	}
	if data.Minimum != nil {
		page.PrintMinimum = *data.Minimum
	}
	quantities := map[int64]int{}
	if r.Method == "POST" {
		form, err := r.Bind[struct {
			Step    string   `json:"step"`
			Mode    string   `json:"mode"`
			Choices []string `json:"choices"`
			Lines   []struct {
				ID       int64 `json:"id"`
				Quantity int   `json:"quantity"`
			} `json:"lines"`
		}]()
		if err != nil {
			return web.Fail(err)
		}
		if form.Mode != "neutral" && form.Mode != "print" {
			return web.Abort(400)
		}
		switch form.Step {
		case "quantity", "print", "review", "refresh", "supply":
			page.Step = form.Step
		default:
			return web.Abort(400)
		}
		page.Mode = form.Mode
		page.Choices = form.Choices
		for _, line := range form.Lines {
			if line.ID == 0 && line.Quantity == 0 {
				continue
			}
			if _, exists := quantities[line.ID]; exists {
				return web.Abort(400)
			}
			quantities[line.ID] = line.Quantity
		}
	} else {
		if selected != nil && selected.Available {
			quantities[selected.ID] = quantity
		}
		for _, issue := range r.Session().Errors("") {
			page.Error += strings.Join(issue.Messages, " ")
		}
	}
	labels := map[int64]string{}
	group := 0
	for i, a := range axes {
		if a.Kind == "color" {
			group = i
			break
		}
	}
	colors := map[int64]string{}
	for _, a := range axes {
		for _, v := range a.Values {
			labels[v.ID] = v.Name
			if v.Swatch != nil && len(v.Swatch.HexCodes) > 0 {
				colors[v.ID] = v.Swatch.HexCodes[0]
			}
		}
	}
	for _, v := range variants {
		limit := catalog.MaxQuantity
		if limits != nil {
			limit = limits[v.ID]
		}
		names := []string{v.SKU}
		for _, id := range v.ValueIDs.V {
			if labels[id] != "" {
				names = append(names, labels[id])
			}
		}
		row := p.NativeVariant{Minimum: page.Minimum, Packs: page.Packs, Index: len(page.Variants), ID: v.ID, Label: strings.Join(names, " · "), Limit: limit, Quantity: quantities[v.ID]}
		for i, axis := range axes {
			if axis.Position < 1 || axis.Position > len(v.ValueIDs.V) {
				continue
			}
			id := v.ValueIDs.V[axis.Position-1]
			if i == group {
				row.Group = labels[id]
				row.Photo = axis.ColorPhotos[id]
				row.Color = colors[id]
			} else if len(axes) == 2 {
				row.Size = labels[id]
			}
		}
		page.Variants = append(page.Variants, row)
		delete(quantities, v.ID)
	}
	if len(quantities) > 0 {
		page.Error = texts.Get(r, "Variants changed. Check quantities.")
	}
	return productcustomizations.Native(r, &productcustomizations.NativeQuote{NativePage: &page, Render: render})
}
