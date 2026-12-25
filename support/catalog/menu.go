package catalog

import (
	"context"
	"regexp"
	"strings"
	"unicode/utf8"

	"go.laravel.com/db"
)

type MenuItem struct {
	Label   string   `json:"label"`
	English string   `json:"english"`
	Kind    string   `json:"kind"`
	Slugs   []string `json:"slugs"`
	Href    string   `json:"href"`
	Hidden  bool     `json:"hidden"`
}

type Menu struct {
	Revision int64      `json:"revision"`
	Items    []MenuItem `json:"items"`
}

func ReadMenu(ctx context.Context) (Menu, error) {
	row, err := db.SelectOne[struct {
		Revision int64               `db:"revision"`
		Items    db.JSON[[]MenuItem] `db:"items"`
	}](ctx, "SELECT revision,items FROM catalog_menu WHERE id=1")
	return Menu{Revision: row.Revision, Items: row.Items.V}, err
}

var menuPath = regexp.MustCompile(`^/([a-zA-Z0-9_-]+/)*[a-zA-Z0-9_-]*(\?[a-zA-Z0-9_=&+-]+)?$`)

func (m Menu) Valid() bool {
	if len(m.Items) > 40 {
		return false
	}
	brands := false
	for i := range m.Items {
		item := &m.Items[i]
		item.Label = strings.TrimSpace(item.Label)
		item.English = strings.TrimSpace(item.English)
		if item.Label == "" || utf8.RuneCountInString(item.Label) > 60 || utf8.RuneCountInString(item.English) > 60 {
			return false
		}
		if item.Kind != "link" {
			item.Href = ""
		}
		if item.Kind != "categories" {
			item.Slugs = []string{}
		}
		switch item.Kind {
		case "brands":
			if brands {
				return false
			}
			brands = true
		case "link":
			if len(item.Href) > 300 || !menuPath.MatchString(item.Href) {
				return false
			}
		case "categories":
			if len(item.Slugs) == 0 || len(item.Slugs) > 100 {
				return false
			}
			seen := map[string]bool{}
			for _, slug := range item.Slugs {
				if seen[slug] || !ValidSlug(slug) {
					return false
				}
				seen[slug] = true
			}
		default:
			return false
		}
	}
	return true
}

// Hidden drafts stay local even when a shop requests the central template.
func MenuTemplate(ctx context.Context) ([]MenuItem, error) {
	m, err := ReadMenu(ctx)
	var items []MenuItem
	if len(m.Items) > 0 {
		items = []MenuItem{}
	}
	for _, item := range m.Items {
		if !item.Hidden {
			items = append(items, item)
		}
	}
	return items, err
}
