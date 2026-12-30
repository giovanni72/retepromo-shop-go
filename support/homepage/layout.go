package homepage

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.laravel.com/lang"

	"app/support/catalog"
	"app/support/shoplocale"
	"app/support/storecontent"
)

type Copy struct {
	Title  string `json:"title"`
	Text   string `json:"text"`
	Button string `json:"button"`
	Href   string `json:"href"`
	Alt    string `json:"alt"`
}

type Translation map[string]Copy

func (t Translation) For(code string, fallback ...string) Copy {
	c := t[code]
	for _, language := range append(fallback, "it") {
		base := t[language]
		if strings.TrimSpace(c.Title) == "" {
			c.Title = base.Title
		}
		if strings.TrimSpace(c.Text) == "" {
			c.Text = base.Text
		}
		if strings.TrimSpace(c.Button) == "" {
			c.Button = base.Button
		}
		if c.Href == "" {
			c.Href = base.Href
		}
		if strings.TrimSpace(c.Alt) == "" {
			c.Alt = base.Alt
		}
	}
	// Draft destinations are editable text until they are complete.
	if !storecontent.ValidBannerLink(c.Href) {
		c.Href = ""
	}
	return c
}

func incompleteLink(value string) bool {
	if !catalog.ValidText(value, 2048, false, false) || strings.ContainsAny(value, "\\ <>") || strings.HasPrefix(value, "//") {
		return false
	}
	if !strings.Contains(value, ":") {
		return true
	}
	switch strings.ToLower(value) {
	case "http:", "http:/", "http://", "https:", "https:/", "https://":
		return true
	}
	return false
}

func (c Copy) HasContent() bool {
	return strings.TrimSpace(c.Title+c.Text+c.Button) != ""
}

type Tile struct {
	Copy   Translation `json:"copy"`
	Image  int64       `json:"image"`
	Mobile int64       `json:"mobile"`
}

type Section struct {
	Names      map[string]string `json:"names,omitempty"`
	Fallback   string            `json:"fallback,omitempty"`
	Kind       string            `json:"kind"`
	Copy       Translation       `json:"copy"`
	Hidden     bool              `json:"hidden"`
	Device     string            `json:"device"`
	Start      int64             `json:"start"`
	End        int64             `json:"end"`
	Tone       string            `json:"tone"`
	Layout     string            `json:"layout"`
	Columns    int               `json:"columns"`
	Limit      int               `json:"limit"`
	Tiles      []Tile            `json:"tiles"`
	Banners    []int64           `json:"banners"`
	Products   []string          `json:"products"`
	Categories []string          `json:"categories"`
	Brands     []string          `json:"brands"`
	Source     string            `json:"source"`
	Available  bool              `json:"available"`
	MaxPrice   int64             `json:"max_price"`
}

type Layout []Section

func (s Section) Visible(now int64) bool {
	return !s.Hidden && s.Start <= now && (s.End == 0 || s.End > now)
}

func (s Section) Media() []int64 {
	var ids []int64
	for _, tile := range s.Tiles {
		for _, id := range []int64{tile.Image, tile.Mobile} {
			if id > 0 && !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

func copyError(ctx context.Context, section, tile int, code, field, message string) error {
	return contentError(ctx, section, tile, code, field, message, false)
}

func contentError(ctx context.Context, section, tile int, code, field, message string, faq bool) error {
	prefix := fmt.Sprintf("sections.%d", section)
	if code != "" {
		message = strings.ToUpper(code) + " · " + message
	}
	if tile >= 0 {
		prefix += fmt.Sprintf(".tiles.%d", tile)
		format := lang.Get(ctx, "Column %d · %s")
		if faq {
			format = lang.Get(ctx, "Question %d · %s")
		}
		message = fmt.Sprintf(format, tile+1, message)
	}
	if code != "" {
		prefix += ".copy." + code + "." + field
	} else if field != "" {
		prefix += "." + field
	}
	return catalog.Invalid(prefix, fmt.Sprintf(lang.Get(ctx, "Section %d · %s"), section+1, message))
}

func (t Translation) check(ctx context.Context, section, tile int, required []string, template, strict, faq bool, primary, fallback string) error {
	invalid := func(code, field, message string) error {
		return contentError(ctx, section, tile, code, field, message, faq)
	}
	if len(t) > 48 {
		return invalid("", "", lang.Get(ctx, "Check the text and images."))
	}
	for _, code := range slices.Sorted(maps.Keys(t)) {
		c := t[code]
		if !shoplocale.Known(code) || !catalog.ValidText(c.Title, 150, false, false) || !catalog.ValidText(c.Text, 4000, false, true) || !catalog.ValidText(c.Alt, 250, false, false) || !catalog.ValidText(c.Button, 80, false, false) {
			return invalid("", "", lang.Get(ctx, "Check the text and images."))
		}
		if len(c.Href) > 2048 || !storecontent.ValidBannerLink(c.Href) && (strict || !incompleteLink(c.Href)) {
			return invalid(code, "href", lang.Get(ctx, "Invalid destination. Use a path starting with / or a full HTTP or HTTPS address."))
		}
		if template && code != "it" {
			required = append(required, code)
		}
	}
	for _, code := range required {
		resolved := t.For(code, primary, fallback)
		if strings.TrimSpace(resolved.Button) != "" && resolved.Href == "" {
			message := fmt.Sprintf(lang.Get(ctx, "Fill in Destination for the “%s” button."), resolved.Button)
			return invalid(code, "href", message)
		}
	}
	return nil
}

func (s Section) checkContent(ctx context.Context, i int, code, primary string) error {
	content := s.Copy.For(code, primary, s.Fallback).HasContent()
	for j, tile := range s.Tiles {
		c := tile.Copy.For(code, primary, s.Fallback)
		if tile.Mobile > 0 && tile.Image == 0 {
			return copyError(ctx, i, j, "", "image", lang.Get(ctx, "Choose a main image as well."))
		}
		if tile.Image > 0 && strings.TrimSpace(c.Alt) == "" {
			return copyError(ctx, i, j, code, "alt", lang.Get(ctx, "Enter the image alternative text."))
		}
		if s.Kind == "faq" {
			if strings.TrimSpace(c.Title) == "" {
				return contentError(ctx, i, j, code, "title", lang.Get(ctx, "Complete the question and answer."), true)
			}
			if strings.TrimSpace(c.Text) == "" {
				return contentError(ctx, i, j, code, "text", lang.Get(ctx, "Complete the question and answer."), true)
			}
		}
		content = content || tile.Image > 0 || c.HasContent()
	}
	if !content {
		return copyError(ctx, i, 0, code, "title", lang.Get(ctx, "Add text or images."))
	}
	return nil
}

func validList[T comparable](list []T, valid func(T) bool) bool {
	if len(list) > 24 {
		return false
	}
	seen := map[T]bool{}
	for _, v := range list {
		if seen[v] || !valid(v) {
			return false
		}
		seen[v] = true
	}
	return true
}

func oneOf(s string, values ...string) bool { return slices.Contains(values, s) }

func interval(start, end int64) bool {
	return start >= 0 && start < 253402300800 && end >= 0 && end < 253402300800 && (end == 0 || end > start)
}

func (l Layout) Check(ctx context.Context, strict, template bool) error {
	if l == nil || len(l) > 32 {
		return catalog.Invalid("sections", lang.Get(ctx, "Use up to 32 sections."))
	}
	primary := "it"
	var languages []string
	if template {
		languages = []string{"it"}
	} else if strict {
		enabled, err := shoplocale.Load(ctx)
		if err != nil {
			return err
		}
		primary = enabled.Primary
		languages = enabled.Ordered()
		// Report missing primary fields before translations inheriting them.
		if i := slices.Index(languages, primary); i > 0 {
			languages[0], languages[i] = languages[i], languages[0]
		}
	}
	total, visible := 0, 0
	validKey := validReference
	if template {
		validKey = catalog.ValidSlug
	}
	for i, s := range l {
		invalid := func(msg string) error {
			return catalog.Invalid("sections", fmt.Sprintf(lang.Get(ctx, "Section %d · %s"), i+1, msg))
		}
		required := languages
		if s.Hidden {
			required = nil
		} else if s.Kind != "divider" {
			visible++
		}
		if s.Fallback != "" && (template || !shoplocale.Known(s.Fallback)) || !interval(s.Start, s.End) || !oneOf(s.Device, "", "desktop", "mobile") || !oneOf(s.Tone, "", "soft", "brand") ||
			s.Columns < 0 || s.Columns > 4 || !validList(s.Products, validKey) || !validList(s.Categories, validKey) || !validList(s.Brands, validKey) ||
			!validList(s.Banners, func(v int64) bool { return v > 0 }) {
			return invalid(lang.Get(ctx, "Check content, links, dates and selections."))
		}
		if err := s.Copy.check(ctx, i, -1, required, template, strict, false, primary, s.Fallback); err != nil {
			return err
		}
		if template && (s.Hidden || len(s.Media()) != 0 || len(s.Banners) > 0 || len(s.Products) > 0 || s.Start != 0 || s.End != 0) {
			return invalid(lang.Get(ctx, "Shared templates require visible sections without dates, local images, specific banners or manual product selections."))
		}
		if s.Kind != "columns" && s.Kind != "faq" && len(s.Tiles) > 0 {
			return invalid(lang.Get(ctx, "Unexpected section content."))
		}
		if s.Kind != "products" && (len(s.Products) > 0 || s.Source != "" || s.MaxPrice != 0 || s.Available) ||
			s.Kind != "banners" && len(s.Banners) > 0 || s.Kind != "products" && s.Kind != "categories" && len(s.Categories) > 0 || s.Kind != "products" && s.Kind != "brands" && len(s.Brands) > 0 {
			return invalid(lang.Get(ctx, "The selection does not match the section type."))
		}
		switch s.Kind {
		case "products":
			if !oneOf(s.Source, "catalog", "new", "manual", "promotions", "best") || s.Limit < 1 || s.Limit > 24 || s.MaxPrice < 0 || s.MaxPrice > catalog.MaxPrice ||
				!oneOf(s.Layout, "", "grid", "carousel") || s.Columns < 2 || s.Source != "manual" && len(s.Products) > 0 {
				return invalid(lang.Get(ctx, "Check source, price, columns and product count."))
			}
			if len(required) > 0 && s.Source == "manual" && len(s.Products) == 0 {
				return invalid(lang.Get(ctx, "Select at least one product."))
			}
			if !s.Hidden {
				total += s.Limit
			}
		case "categories", "brands":
			if s.Columns < 2 || s.Limit < 1 || s.Limit > 24 || s.Layout != "" {
				return invalid(lang.Get(ctx, "Check columns and item count."))
			}
		case "banners":
			if !oneOf(s.Layout, "slider", "grid") || s.Columns < 1 {
				return invalid(lang.Get(ctx, "Check the banner layout."))
			}
		case "columns", "faq":
			if len(s.Tiles) < 1 || len(s.Tiles) > 4 || !oneOf(s.Layout, "", "wide-left", "wide-right") || s.Layout != "" && len(s.Tiles) != 2 {
				return invalid(lang.Get(ctx, "Check the column count."))
			}
			for j, tile := range s.Tiles {
				if err := tile.Copy.check(ctx, i, j, required, template, strict, s.Kind == "faq", primary, s.Fallback); err != nil {
					return err
				}
				if tile.Image < 0 || tile.Mobile < 0 || s.Kind == "faq" && (tile.Image > 0 || tile.Mobile > 0) {
					return invalid(lang.Get(ctx, "Check the text and images."))
				}
			}
			for _, code := range required {
				if err := s.checkContent(ctx, i, code, primary); err != nil {
					return err
				}
			}
		case "divider":
			if !oneOf(s.Layout, "line", "space") {
				return invalid(lang.Get(ctx, "Choose a divider or a space."))
			}
		default:
			return invalid(lang.Get(ctx, "Unsupported section type."))
		}
	}
	if total > 96 {
		return catalog.Invalid("sections", lang.Get(ctx, "Display up to 96 products on the home page."))
	}
	if strict && visible == 0 {
		return catalog.Invalid("sections", lang.Get(ctx, "Add at least one visible section."))
	}
	return nil
}
