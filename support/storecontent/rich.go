package storecontent

import (
	"bytes"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

var richTags = map[string]bool{
	"p": true, "br": true, "h2": true, "h3": true, "h4": true, "h5": true, "strong": true, "b": true, "em": true, "i": true,
	"u": true, "s": true, "ul": true, "ol": true, "li": true, "blockquote": true, "code": true, "pre": true, "hr": true, "a": true, "img": true,
	"table": true, "caption": true, "thead": true, "tbody": true, "tfoot": true, "tr": true, "td": true, "th": true,
}
var discardedTags = map[string]bool{"script": true, "style": true, "iframe": true, "object": true, "embed": true, "template": true, "noscript": true}

func SanitizeHTML(value string) (string, error) {
	document, err := cleanDocument(value, false)
	if err != nil {
		return "", err
	}
	return renderDocument(document)
}

func cleanDocument(value string, pageImages bool) (*html.Node, error) {
	nodes, err := html.ParseFragment(strings.NewReader(value), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return nil, err
	}
	result := &html.Node{Type: html.DocumentNode}
	for _, node := range nodes {
		copyRich(result, node, pageImages)
	}
	return result, nil
}

func renderDocument(document *html.Node) (string, error) {
	var body bytes.Buffer
	err := html.Render(&body, document)
	return strings.TrimSpace(body.String()), err
}

func copyRich(target, source *html.Node, pageImages bool) {
	switch source.Type {
	case html.TextNode:
		target.AppendChild(&html.Node{Type: html.TextNode, Data: source.Data})
	case html.ElementNode:
		if source.Namespace != "" || discardedTags[source.Data] {
			return
		}
		if richTags[source.Data] {
			node := &html.Node{Type: html.ElementNode, Data: source.Data, DataAtom: source.DataAtom}
			if pageImages && source.Data == "img" && copyManagedImage(node, source) {
				target.AppendChild(node)
				return
			}
			for _, attr := range source.Attr {
				if attr.Namespace == "" && allowedAttribute(source.Data, attr.Key, attr.Val) {
					node.Attr = append(node.Attr, attr)
				}
			}
			if node.Data == "img" {
				hasSource := false
				for _, attr := range node.Attr {
					if attr.Key == "src" {
						hasSource = true
						break
					}
				}
				if !hasSource {
					return
				}
				addImageLoading(node)
			}
			target.AppendChild(node)
			target = node
		}
		for child := source.FirstChild; child != nil; child = child.NextSibling {
			copyRich(target, child, pageImages)
		}
	}
}

func addImageLoading(node *html.Node) {
	node.Attr = append(node.Attr, html.Attribute{Key: "loading", Val: "lazy"}, html.Attribute{Key: "decoding", Val: "async"})
}

func allowedAttribute(tag, key, value string) bool {
	switch {
	case tag == "a" && key == "href":
		return safeURL(value, true)
	case tag == "img" && key == "src":
		return safeURL(value, false)
	case (tag == "a" && key == "title") || (tag == "img" && key == "alt"):
		return true
	case (tag == "th" || tag == "td") && (key == "colspan" || key == "rowspan"):
		size, err := strconv.Atoi(value)
		return err == nil && size >= 1 && size <= 100
	case tag == "th" && key == "scope":
		return value == "col" || value == "row" || value == "colgroup" || value == "rowgroup"
	default:
		return false
	}
}

func safeURL(value string, link bool) bool {
	if value == "" || strings.ContainsRune(value, '\\') || strings.ContainsFunc(value, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) {
		return false
	}
	uri, err := url.Parse(value)
	if err != nil || uri.User != nil {
		return false
	}
	switch uri.Scheme {
	case "":
		return (strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "//") && uri.Host == "") ||
			(link && strings.HasPrefix(value, "#"))
	case "https", "http":
		return uri.Hostname() != ""
	case "mailto", "tel":
		return link && uri.Opaque != ""
	default:
		return false
	}
}
