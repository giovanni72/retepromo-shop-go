package koalaimport

import (
	"fmt"
	htmltext "html"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/text/unicode/norm"

	"app/support/catalog"
	"app/support/catalogimport"
	"app/support/fiscal"
	"app/support/koalasource"
)

func normalize(source koalasource.Product, job catalogimport.Job, req Request) catalogimport.ExternalItem {
	italian, english := source.Italian, source.English
	if strings.TrimSpace(italian.Name) == "" {
		italian = english
	}
	product := catalogimport.Product{
		SourceID: strconv.FormatInt(source.ID, 10), Model: strings.ToUpper(strings.TrimSpace(source.Model)),
		Stock: source.Stock, MinimumQuantity: max(source.Minimum, 1), Packs: max(source.Packs, 1),
		BrandID: &req.TargetBrandID, CategoryID: req.CategoryID, TaxClassID: job.TaxClassID,
	}
	product.Name = plainName(italian.Name)
	product.Slug = fmt.Sprintf("%s-%s-%d", slug(product.Name), strings.TrimPrefix(job.Source, "k:")[:8], source.ID)
	bad := func(problem string) catalogimport.ExternalItem {
		return catalogimport.ExternalItem{Product: product, Problem: problem}
	}
	var ok bool
	product.Price, ok = price(source.Price, req.SourcePriceMode, job.PriceMode, *job.TaxBasisPoints)
	if !ok {
		return bad("Prezzo del prodotto sorgente non valido.")
	}
	if source.Stock < 0 || source.Stock > catalog.MaxQuantity || source.Minimum > catalog.MaxQuantity || source.Packs > catalog.MaxQuantity {
		return bad("Giacenza, minimo o multiplo del prodotto sorgente non validi.")
	}
	if utf8.RuneCountInString(italian.Description) > 16000 || utf8.RuneCountInString(english.Description) > 16000 {
		return bad("La descrizione sorgente supera 16000 caratteri.")
	}
	product.Translation = translation(italian)
	if english.Name != "" || english.Description != "" {
		copy := translation(english)
		product.English = &copy
	}
	switch source.Kind {
	case "simple":
		return withSourceImages(product, source)
	case "configurable":
		if len(source.Variants) < 1 || len(source.Variants) > koalasource.VariantLimit {
			return bad("Un prodotto configurabile richiede da 1 a 2000 varianti.")
		}
	default:
		return bad("Tipo di prodotto Koala non supportato.")
	}
	var color, size bool
	for _, variant := range source.Variants {
		color = color || plainName(variant.Color) != ""
		size = size || plainName(variant.Size) != ""
	}
	if color {
		product.NamedAxes = append(product.NamedAxes, "Colore")
	}
	if size {
		product.NamedAxes = append(product.NamedAxes, "Taglia")
	}
	if !color && !size {
		product.NamedAxes = []string{"Variante"}
	}
	for _, variant := range source.Variants {
		sku := strings.ToUpper(strings.TrimSpace(variant.SKU))
		value, ok := price(variant.Price, req.SourcePriceMode, job.PriceMode, *job.TaxBasisPoints)
		if !ok || !catalog.ValidCode(sku) || variant.Stock < 0 || variant.Stock > catalog.MaxQuantity {
			return bad("SKU, prezzo o giacenza di una variante sorgente non validi.")
		}
		normalized := catalogimport.Variant{SKU: sku, Price: value, Stock: variant.Stock, Active: variant.Active}
		if color {
			normalized.ValueNames = append(normalized.ValueNames, label(variant.Color))
		}
		if size {
			normalized.ValueNames = append(normalized.ValueNames, label(variant.Size))
		}
		if !color && !size {
			normalized.ValueNames = []string{sku}
		}
		product.Variants = append(product.Variants, normalized)
	}
	return withSourceImages(product, source)
}

func withSourceImages(product catalogimport.Product, source koalasource.Product) catalogimport.ExternalItem {
	item := catalogimport.ExternalItem{Product: product}
	if len(source.Gallery) > 12 {
		item.Problem = "La galleria Koala supera il limite di 12 immagini."
		return item
	}
	images := catalogimport.SourceImages{Main: source.Image, Gallery: source.Gallery, Variants: make([]string, len(source.Variants))}
	for i, variant := range source.Variants {
		images.Variants[i] = variant.Image
	}
	for _, path := range imagePaths(images) {
		if !koalasource.ValidImagePath(path) {
			item.Problem = "Un percorso immagine Koala non è valido."
			return item
		}
		item.Images = &images
	}
	return item
}

func imagePaths(images catalogimport.SourceImages) []string {
	seen := map[string]bool{"": true}
	paths := make([]string, 0, 1+len(images.Gallery)+len(images.Variants))
	for _, group := range [][]string{{images.Main}, images.Gallery, images.Variants} {
		for _, path := range group {
			if !seen[path] {
				paths = append(paths, path)
				seen[path] = true
			}
		}
	}
	return paths
}

func price(raw, from, to string, basis int64) (string, bool) {
	raw = strings.TrimSpace(raw)
	units, decimals, fractional := strings.Cut(raw, ".")
	if !digits(units) || (fractional && (!digits(decimals) || len(decimals) > 4)) || basis < 0 || basis > 10000 ||
		(from != fiscal.Inclusive && from != fiscal.Exclusive) || (to != fiscal.Inclusive && to != fiscal.Exclusive) {
		return "", false
	}
	whole, err := strconv.ParseInt(units, 10, 64)
	if err != nil || whole > 20_000_000_000 {
		return "", false
	}
	fraction, _ := strconv.ParseInt(decimals+strings.Repeat("0", 4-len(decimals)), 10, 64)
	numerator, denominator := whole*10000+fraction, int64(100)
	switch {
	case from == fiscal.Exclusive && to == fiscal.Inclusive:
		numerator *= 10000 + basis
		denominator *= 10000
	case from == fiscal.Inclusive && to == fiscal.Exclusive:
		numerator *= 10000
		denominator *= 10000 + basis
	}
	cents := (numerator + denominator/2) / denominator
	if cents > 999999999999 {
		return "", false
	}
	return fmt.Sprintf("%d.%02d", cents/100, cents%100), true
}

func digits(value string) bool {
	return value != "" && strings.IndexFunc(value, func(r rune) bool { return r < '0' || r > '9' }) < 0
}

func decoded(value string) string {
	return htmltext.UnescapeString(htmltext.UnescapeString(strings.ReplaceAll(value, "\u0092", "'")))
}

func plainName(value string) string {
	parser := html.NewTokenizer(strings.NewReader(decoded(value)))
	var text strings.Builder
	for {
		switch parser.Next() {
		case html.TextToken:
			text.Write(parser.Text())
		case html.ErrorToken:
			return strings.TrimSpace(text.String())
		}
	}
}

func label(value string) string {
	if name := plainName(value); name != "" {
		return name
	}
	return "Non specificato"
}

func translation(value koalasource.Translation) catalog.Translation {
	body := strings.TrimSpace(decoded(value.Description))
	rich := false
	parser := html.NewTokenizer(strings.NewReader(body))
	for !rich {
		token := parser.Next()
		if token == html.ErrorToken {
			break
		}
		rich = token == html.StartTagToken || token == html.EndTagToken || token == html.SelfClosingTagToken
	}
	if rich {
		body = withoutImages(body)
	}
	return catalog.Translation{Name: plainName(value.Name), Description: body, DescriptionRich: &rich}
}

func withoutImages(value string) string {
	nodes, err := html.ParseFragment(strings.NewReader(value), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return ""
	}
	var body strings.Builder
	for _, node := range nodes {
		if node.Type == html.ElementNode && node.DataAtom == atom.Img {
			continue
		}
		removeImages(node)
		_ = html.Render(&body, node)
	}
	return body.String()
}

func removeImages(node *html.Node) {
	for child := node.FirstChild; child != nil; {
		next := child.NextSibling
		if child.Type == html.ElementNode && child.DataAtom == atom.Img {
			node.RemoveChild(child)
		} else {
			removeImages(child)
		}
		child = next
	}
}

func slug(value string) string {
	var out strings.Builder
	dash := false
	for _, ch := range norm.NFD.String(strings.ToLower(value)) {
		if unicode.Is(unicode.Mn, ch) {
			continue
		}
		if ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' {
			if dash && out.Len() != 0 {
				out.WriteByte('-')
			}
			out.WriteRune(ch)
			dash = false
		} else {
			dash = true
		}
		if out.Len() >= 100 {
			break
		}
	}
	if out.Len() == 0 {
		return "articolo"
	}
	return out.String()
}
