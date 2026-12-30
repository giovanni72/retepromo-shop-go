package homepages

import (
	"context"
	"strings"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/cart"
	"app/support/catalog"
	"app/support/homepage"
	"app/support/shoplocale"
	"app/support/storecontent"
	"app/support/storefront"
)

type Versions struct{}
type Archive struct{}
type Preview struct{}
type Products struct{}
type choice struct {
	ID    int64  `json:"id"`
	Depth int    `json:"depth,omitempty"`
	Name  string `json:"name"`
	Slug  string `json:"slug"`
	Model string `json:"model,omitempty"`
}

func Edit(r *web.Request) *web.Response {
	state, initial, err := homepage.Open(r)
	if err != nil {
		return web.Fail(err)
	}
	identity, err := storecontent.LoadIdentity(r)
	if err != nil {
		return web.Fail(err)
	}
	tree, err := catalog.NavigationCategories(r, "it", "", nil)
	if err != nil {
		return web.Fail(err)
	}
	categories := make([]choice, 0, len(tree))
	for _, c := range tree {
		categories = append(categories, choice{ID: c.ID, Name: c.Name, Slug: c.Slug, Depth: c.Depth})
	}
	brands, err := catalog.ActiveBrands.Select("id", "slug", "name").OrderBy("name").OrderBy("id").Get[choice](r)
	if err != nil {
		return web.Fail(err)
	}
	banners, err := storecontent.Banners.WhereEq("active", true).Select("id", "label").OrderBy("sort_order").OrderBy("id").Get[struct {
		ID    int64  `json:"id"`
		Label string `json:"label"`
	}](r)
	if err != nil {
		return web.Fail(err)
	}
	svc := services.From(r)
	var templates []homepage.Template
	offline := false
	if svc.Managed {
		ctx, cancel := context.WithTimeout(r, 2*time.Second)
		defer cancel()
		templates, err = svc.Central.HomeTemplates(ctx)
		offline = err != nil
		for i := range templates {
			if err := templates[i].Sections.Bind(r, false); err != nil {
				return web.Fail(err)
			}
		}
	}
	return inertia.Render("Admin/Content/HomeEditor", inertia.Props{
		"actor": models.CurrentUser(r).ID, "editor": state, "initial": initial, "categories": categories, "brands": brands, "banners": banners,
		"templates": templates, "offline": offline, "canShare": svc.Network != nil && adminaccess.Current(r).Owner(),
		"languages": identity.Languages, "styleSettings": identity.Presentation.Style(), "storeName": identity.Name,
		"standard": map[string]bool{"banners": identity.ShowHero, "products": identity.ShowFeatured},
	}).WithHeader("Cache-Control", "private, no-store")
}

func (Versions) Index(r *web.Request) *web.Response {
	q, err := r.Query[struct {
		Page int `json:"page"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if q.Page < 0 || q.Page > 100000 {
		return web.Abort(422)
	}
	return editorState(homepage.History(r, q.Page))
}

func (Archive) Destroy(r *web.Request) *web.Response {
	in, err := r.Bind[struct {
		Revision *int64 `json:"revision"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	return editorState(homepage.Prune(r, in.Revision))
}

func (Versions) Show(r *web.Request) *web.Response {
	id, err := r.PathInt("version")
	if err != nil {
		return web.Fail(err)
	}
	data, err := homepage.Get(r, id)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(data).WithHeader("Cache-Control", "private, no-store")
}

func (Versions) Store(r *web.Request) *web.Response {
	in, err := r.Bind[homepage.Input]()
	if err != nil {
		return web.Fail(err)
	}
	return editorState(homepage.Save(r, in, services.From(r).Network != nil))
}

func (Versions) Destroy(r *web.Request) *web.Response {
	id, err := r.PathInt("version")
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.Bind[struct {
		Revision *int64 `json:"revision"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	return editorState(homepage.Delete(r, id, in.Revision))
}

func editorState(state homepage.Editor, err error) *web.Response {
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(state).WithHeader("Cache-Control", "private, no-store")
}

func (Preview) Store(r *web.Request) *web.Response {
	in, err := r.Bind[struct {
		Locale   string          `json:"locale"`
		Sections homepage.Layout `json:"sections"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	languages, err := shoplocale.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	if in.Locale != "it" && !languages.Enabled(in.Locale) {
		return web.Abort(422)
	}
	if err := in.Sections.Check(r, false, false); err != nil {
		return web.Fail(err)
	}
	role := adminaccess.Current(r)
	if !role.Has(adminaccess.MediaRead) {
		for _, s := range in.Sections {
			for i := range s.Tiles {
				s.Tiles[i].Image, s.Tiles[i].Mobile = 0, 0
			}
		}
	} else if err := homepage.CheckMedia(r, in.Sections, role); err != nil {
		return web.Fail(err)
	}
	if err := in.Sections.Bind(r, false); err != nil {
		return web.Fail(err)
	}
	ctx := shoplocale.Recorded(r, languages, in.Locale)
	blocks, err := storefront.HomeBlocks(ctx, in.Sections, cart.Owner{}, true)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(blocks).WithHeader("Cache-Control", "private, no-store")
}

func (Products) Index(r *web.Request) *web.Response {
	query, err := r.Query[struct {
		Q string `json:"q"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	q := strings.TrimSpace(query.Q)
	if !catalog.ValidText(q, 120, false, false) {
		return web.Abort(422)
	}
	pattern := catalog.ContainsPattern(q)
	rows, err := catalog.PublicProducts.Select("id", "name", "model", "slug").WhereRaw("(name ILIKE ? ESCAPE '!' OR model ILIKE ? ESCAPE '!')", pattern, pattern).
		OrderByRaw("lower(model)=lower(?) DESC", q).OrderBy("name").OrderBy("id").Limit(25).Get[choice](r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(rows)
}
