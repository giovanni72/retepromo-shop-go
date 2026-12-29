package storecontent

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"
	"golang.org/x/net/html"

	"app/support/media"
)

const pageImageAttribute = "data-media-id"

type PageImage struct {
	MediaID int64
	Locale  string
}

func (page *Page) PrepareBodies(ctx context.Context) ([]PageImage, error) {
	var images []PageImage
	for _, entry := range []struct {
		locale string
		value  *string
		rich   bool
	}{
		{"it", &page.Body, page.Rich},
		{"en", &page.BodyEN, page.RichEN},
	} {
		if !entry.rich {
			continue
		}
		document, err := cleanDocument(*entry.value, true)
		if err != nil {
			return nil, invalidBody(entry.locale, lang.Get(ctx, "The HTML content is not valid."))
		}
		seen := map[int64]bool{}
		for _, node := range pageImageNodes(document) {
			id := pageImageID(node)
			if id == 0 {
				return nil, invalidBody(entry.locale, lang.Get(ctx, "Select a valid image from the library."))
			}
			if !seen[id] {
				seen[id] = true
				images = append(images, PageImage{MediaID: id, Locale: entry.locale})
			}
		}
		*entry.value, err = renderDocument(document)
		if err != nil {
			return nil, invalidBody(entry.locale, lang.Get(ctx, "The HTML content is not valid."))
		}
	}
	return images, nil
}

func CheckPageImages(ctx context.Context, pageID int64, images []PageImage, mayAttach bool) error {
	if len(images) == 0 {
		return nil
	}
	if !mayAttach {
		current, err := media.PageImages.WhereEq("page_id", pageID).Distinct().Pluck[int64](ctx, "media_id")
		if err != nil {
			return err
		}
		for _, image := range images {
			if !slices.Contains(current, image.MediaID) {
				return &web.Error{Status: http.StatusForbidden}
			}
		}
	}
	ids := make([]int64, 0, len(images))
	for _, image := range images {
		ids = append(ids, image.MediaID)
	}
	available, err := media.LockAvailable(ctx, ids)
	if err != nil {
		return err
	}
	for _, image := range images {
		if !slices.Contains(available, image.MediaID) {
			return invalidBody(image.Locale, lang.Get(ctx, "An image is no longer available. Remove it or choose another from the library."))
		}
	}
	return nil
}

func ReplacePageImages(ctx context.Context, pageID int64, images []PageImage) error {
	return ReplaceLocalizedImages(ctx, pageID, images, []string{"it", "en"})
}
func ReplaceLocalizedImages(ctx context.Context, pageID int64, images []PageImage, locales []string) error {
	if _, err := media.PageImages.WhereEq("page_id", pageID).WhereIn("locale", locales).Delete(ctx); err != nil || len(images) == 0 {
		return err
	}
	rows := make([]db.Values, 0, len(images))
	for _, image := range images {
		rows = append(rows, db.Values{"page_id": pageID, "media_id": image.MediaID, "locale": image.Locale})
	}
	return media.PageImages.Insert(ctx, rows...)
}

func RenderPageHTML(ctx context.Context, pageID int64, locale, value string) (string, error) {
	document, err := cleanDocument(value, true)
	if err != nil {
		return "", err
	}
	nodes := pageImageNodes(document)
	if len(nodes) == 0 {
		return renderDocument(document)
	}
	owned := media.PageImages.WhereEq("page_id", pageID).WhereEq("locale", locale).Select("media_id")
	ids := make([]int64, 0, len(nodes))
	for _, node := range nodes {
		ids = append(ids, pageImageID(node))
	}
	files, err := media.Images.WhereIn("id", owned).WhereIn("id", ids).WhereNull("trashed_at").WhereEq("purging", false).
		Select("id", "width", "height", "responsive_format").Get[media.File](ctx)
	if err != nil {
		return "", err
	}
	byID := make(map[int64]media.File, len(files))
	for _, file := range files {
		byID[file.ID] = file
	}
	for _, node := range nodes {
		file, ok := byID[pageImageID(node)]
		if !ok {
			node.Parent.RemoveChild(node)
			continue
		}
		writePageImage(node, file)
	}
	return renderDocument(document)
}

func copyManagedImage(target, source *html.Node) bool {
	for _, attribute := range source.Attr {
		if attribute.Namespace != "" || attribute.Key != pageImageAttribute {
			continue
		}
		alt := html.Attribute{Key: "alt"}
		for _, field := range source.Attr {
			if field.Namespace == "" && field.Key == "alt" {
				alt.Val = field.Val
				break
			}
		}
		target.Attr = []html.Attribute{attribute, alt}
		return true
	}
	return false
}

func pageImageNodes(document *html.Node) []*html.Node {
	var nodes []*html.Node
	var visit func(*html.Node)
	visit = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "img" && len(node.Attr) > 0 && node.Attr[0].Key == pageImageAttribute {
			nodes = append(nodes, node)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(document)
	return nodes
}

func pageImageID(node *html.Node) int64 {
	value := node.Attr[0].Val
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id < 1 || strconv.FormatInt(id, 10) != value {
		return 0
	}
	return id
}

func writePageImage(node *html.Node, file media.File) {
	base := fmt.Sprintf("/catalog-media/%d/", file.ID)
	src := base + "original"
	photo := file.Presentation()
	var sources []string
	var previousWidth int
	for _, candidate := range photo.Sources {
		if candidate.Profile == "detail" {
			src = base + candidate.Profile
		}
		if candidate.Width == previousWidth {
			continue
		}
		previousWidth = candidate.Width
		sources = append(sources, fmt.Sprintf("%s%s %dw", base, candidate.Profile, candidate.Width))
	}
	node.Attr = append(node.Attr[1:], html.Attribute{Key: "src", Val: src},
		html.Attribute{Key: "width", Val: strconv.Itoa(photo.Width)}, html.Attribute{Key: "height", Val: strconv.Itoa(photo.Height)})
	if len(sources) > 1 {
		node.Attr = append(node.Attr, html.Attribute{Key: "srcset", Val: strings.Join(sources, ", ")},
			html.Attribute{Key: "sizes", Val: "(max-width: 767px) calc(100vw - 2rem), 48rem"})
	}
	addImageLoading(node)
}

func invalidBody(locale, message string) error {
	field := "body"
	if locale == "en" {
		field = "body_en"
	}
	var fields validation.Errors
	fields.Add(field, message)
	return &web.InputError{Fields: fields}
}

func InvalidTermsImages(ctx context.Context, field string) error {
	return Invalid(field, lang.Get(ctx, "Images are not allowed in the terms of sale. Remove them from all languages."))
}

// Inspect the HTML itself: remote images have no entry in the media library.
func (p Page) HasImages() bool {
	if hasImage(p.Body, p.Rich) || hasImage(p.BodyEN, p.RichEN) {
		return true
	}
	for _, v := range p.Localized.V {
		if hasImage(v.Body, v.Rich) {
			return true
		}
	}
	return false
}

func hasImage(body string, rich bool) bool {
	if !rich {
		return false
	}
	tokens := html.NewTokenizer(strings.NewReader(body))
	for {
		switch tokens.Next() {
		case html.ErrorToken:
			return false
		case html.StartTagToken, html.SelfClosingTagToken:
			name, _ := tokens.TagName()
			if string(name) == "img" {
				return true
			}
		}
	}
}
