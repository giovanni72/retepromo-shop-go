package translations

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/operationlog"
	"app/support/shoplocale"
	"app/support/storecontent"
)

type Entries struct{}
type directory struct {
	table, source, id, secondary string
	read, write                  adminaccess.Permission
	description                  bool
}

var directories = map[string]directory{
	"print_types":     {"print_types", "name", "id", "", adminaccess.ProductsRead, adminaccess.ProductsWrite, false},
	"print_positions": {"print_positions", "name", "id", "", adminaccess.ProductsRead, adminaccess.ProductsWrite, false},
	"print_codes":     {"print_codes", "name", "id", "", adminaccess.ProductsRead, adminaccess.ProductsWrite, false},
	"print_lists":     {"print_lists", "name", "id", "", adminaccess.ProductsRead, adminaccess.ProductsWrite, false},
	"shipping":        {"shop_checkout_methods", "name", "id", "", adminaccess.ShippingRead, adminaccess.ShippingWrite, true},
	"payments":        {"shop_checkout_methods", "name", "id", "", adminaccess.PaymentMethodsRead, adminaccess.PaymentMethodsWrite, true},
	"statuses":        {"shop_order_statuses", "name_it", "id", "", adminaccess.StatusesRead, adminaccess.StatusesWrite, true},
	"home":            {"store_identity", "heading", "id", "", adminaccess.SettingsRead, adminaccess.SettingsWrite, true},
	"pages":           {"store_pages", "name", "id", "", adminaccess.PagesRead, adminaccess.PagesWrite, true},
	"banners":         {"store_home_banners", "alt", "id", "", adminaccess.PagesRead, adminaccess.PagesWrite, true},
	"popups":          {"store_popups", "title", "id", "", adminaccess.PagesRead, adminaccess.PagesWrite, true},
	"categories":      {"catalog_categories", "name", "id", "", adminaccess.CategoriesRead, adminaccess.CategoriesWrite, true},
	"brands":          {"catalog_brands", "name", "id", "", adminaccess.BrandsRead, adminaccess.BrandsWrite, true},
	"options":         {"catalog_options", "name", "id", "", adminaccess.ProductsRead, adminaccess.ProductsWrite, false},
	"values":          {"catalog_option_values", "name", "id", "", adminaccess.ProductsRead, adminaccess.ProductsWrite, false},
	"groups":          {"catalog_attribute_groups", "name", "id", "", adminaccess.ProductsRead, adminaccess.ProductsWrite, false},
	"attributes":      {"catalog_attributes", "name", "id", "", adminaccess.ProductsRead, adminaccess.ProductsWrite, false},
	"specifications":  {"catalog_product_attributes", "value", "product_id", "attribute_id", adminaccess.ProductsRead, adminaccess.ProductsWrite, false},
}

type EntrySelection struct {
	Kind   string `json:"kind"`
	Locale string `json:"locale"`
	Search string `json:"search"`
	Page   int    `json:"page"`
}
type LocalizedEntry struct {
	Subject        string `json:"subject"`
	Rich           bool   `json:"rich"`
	SEOTitle       string `json:"seoTitle" db:"seo_title"`
	SEODescription string `json:"seoDescription" db:"seo_description"`
	ID             int64  `json:"id"`
	Secondary      int64  `json:"secondary"`
	Version        string `json:"version"`
	Name           string `json:"name"`
	Description    string `json:"description"`
}
type entryRow struct {
	LocalizedEntry
	Source   string `json:"source"`
	Original string `json:"original"`
}
type entryInput struct {
	EntrySelection
	LocalizedEntry
}

const entriesPath = "/admin/settings/translations/entries"

func (s EntrySelection) valid(l shoplocale.Languages) bool {
	return l.Available(s.Locale) && s.Locale != "it" && s.Locale != "en" && s.Page >= 0 && s.Page <= 100000 && len(s.Search) <= 200
}
func (Entries) Index(r *web.Request) *web.Response {
	s, err := r.Query[EntrySelection]()
	if err != nil {
		return web.Fail(err)
	}
	l, err := shoplocale.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	role := adminaccess.Current(r)
	kinds := map[string]bool{}
	for k, d := range directories {
		if role.Has(d.read) {
			kinds[k] = role.Has(d.write) && role.Has(adminaccess.SettingsWrite)
		}
	}
	d, ok := directories[s.Kind]
	if !ok || !s.valid(l) || !role.Has(d.read) {
		return web.Abort(404)
	}
	secondary, original := "0", "''"
	if d.secondary != "" {
		secondary = d.secondary
	}
	if d.description {
		original = "description"
	}
	switch s.Kind {
	case "statuses":
		original = "concat_ws(chr(10),subject_it,body_it)"
	case "home":
		original = "introduction"
	case "shipping", "payments":
		original = "instructions"
	case "pages", "popups":
		original = "body"
	case "banners":
		original = "href"
	}
	q := db.Table(d.table).SelectRaw(d.id+" AS id,"+secondary+" AS secondary,xmin::text AS version,"+d.source+" AS source,"+original+" AS original,COALESCE(localized_text->?->>'name','') AS name,COALESCE(localized_text->?->>'description','') AS description", s.Locale, s.Locale)
	if s.Kind == "statuses" {
		q = q.SelectRaw("COALESCE(localized_text->?->>'subject','') AS subject", s.Locale)
	} else {
		q = q.SelectRaw("'' AS subject")
	}
	if s.Kind == "pages" || s.Kind == "home" {
		q = q.SelectRaw("COALESCE((localized_text->?->>'rich')::boolean,false) AS rich,COALESCE(localized_text->?->>'seoTitle','') AS seo_title,COALESCE(localized_text->?->>'seoDescription','') AS seo_description", s.Locale, s.Locale, s.Locale)
	}
	q = scopeMethods(q, s.Kind)
	if s.Search != "" {
		q = q.WhereRaw("(strpos(lower("+d.source+"),lower(?))>0 OR "+d.id+"::text=?)", s.Search, s.Search)
	}
	q = q.OrderBy(d.id)
	if d.secondary != "" {
		q = q.OrderBy(d.secondary)
	}
	rows, err := q.Limit(21).Offset(20 * s.Page).Get[entryRow](r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Settings/EntryTranslations", inertia.Props{"filters": s, "kinds": kinds, "rows": rows[:min(20, len(rows))], "more": len(rows) > 20, "languageNames": l.Names(true, false)})
}
func (Entries) Update(r *web.Request) *web.Response {
	in, err := r.Bind[entryInput]()
	if err != nil {
		return web.Fail(err)
	}
	l, err := shoplocale.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	d, ok := directories[in.Kind]
	if !ok || !in.EntrySelection.valid(l) || !adminaccess.Current(r).Has(d.read) || !adminaccess.Current(r).Has(d.write) {
		return web.Abort(403)
	}
	maxName, maxBody := 500, 4000
	if in.Kind != "statuses" && in.Subject != "" {
		return web.Abort(422)
	}
	switch in.Kind {
	case "statuses":
		maxName, maxBody = 120, 3000
		if utf8.RuneCountInString(in.Subject) > 160 || strings.ContainsAny(in.Name+in.Subject, "\r\n") {
			return web.Invalid("name", lang.Get(r, "Check the notification name and subject."))
		}
	case "home":
		maxName, maxBody = 120, 500
	case "pages":
		maxName, maxBody = 120, 60000
	case "banners":
		maxName, maxBody = 250, 2048
		if len(in.Description) > 2048 || !storecontent.ValidBannerLink(in.Description) {
			return web.Invalid("description", lang.Get(r, "Invalid link."))
		}
	case "popups":
		maxName, maxBody = 160, 5000
	}
	if in.Kind != "pages" && (in.Rich || in.Kind != "home" && (in.SEOTitle != "" || in.SEODescription != "")) {
		return web.Invalid("name", lang.Get(r, "Fields unavailable."))
	}
	if utf8.RuneCountInString(in.SEOTitle) > 120 || utf8.RuneCountInString(in.SEODescription) > 320 || utf8.RuneCountInString(in.Name) > maxName || utf8.RuneCountInString(in.Description) > maxBody || !d.description && in.Description != "" || in.ID <= 0 || in.Version == "" {
		return web.Invalid("name", lang.Get(r, "Check the text and version."))
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		role, err := adminaccess.LockActor(ctx, models.CurrentUser(r), d.write)
		if err != nil {
			return err
		}
		if !role.Has(adminaccess.SettingsWrite) || !role.Has(d.read) {
			return catalog.Invalid("name", lang.Get(r, "Insufficient permissions."))
		}
		q := scopeMethods(db.Table(d.table), in.Kind).WhereEq(d.id, in.ID).WhereRaw("xmin::text=?", in.Version)
		if d.secondary != "" {
			q = q.WhereEq(d.secondary, in.Secondary)
		}
		data := db.Values{"localized_text": db.Raw("localized_text - ?::text", in.Locale)}
		var images []storecontent.PageImage
		if in.Kind == "pages" {
			page := storecontent.Page{Body: in.Description, Rich: in.Rich}
			images, err = page.PrepareBodies(r)
			if err != nil {
				return catalog.Invalid("description", lang.Get(r, "Check the HTML and images."))
			}
			for i := range images {
				images[i].Locale = in.Locale
			}
			in.Description = page.Body
			if err := storecontent.LockPages(ctx); err != nil {
				return err
			}
			current, err := storecontent.Pages.Find[storecontent.Page](ctx, in.ID)
			if err != nil {
				return err
			}
			topics, err := current.Topics(ctx)
			if err != nil {
				return err
			}
			if current.IsTerms(topics) && page.HasImages() {
				return storecontent.InvalidTermsImages(ctx, "description")
			}
			if len(topics) != 0 || current.TemplateKind != "" {
				if current.Published && (!storecontent.Usable(in.Name, in.Description, in.Rich) || storecontent.Pending(in.SEOTitle) || storecontent.Pending(in.SEODescription)) {
					return catalog.Invalid("description", lang.Get(ctx, "Complete the primary text and replace all placeholders before publishing."))
				}
			}
			data["revision"] = db.Raw("revision + 1")
		}
		if in.Kind == "statuses" && (in.Name != "" || in.Description != "" || in.Subject != "") {
			raw, err := json.Marshal(map[string]string{"name": in.Name, "description": in.Description, "subject": in.Subject})
			if err != nil {
				return err
			}
			data["localized_text"] = db.Raw("localized_text || jsonb_build_object(?::text,?::jsonb)", in.Locale, string(raw))
		} else if in.Name != "" || in.Description != "" || in.SEOTitle != "" || in.SEODescription != "" {
			raw, err := json.Marshal(storecontent.PageText{Name: in.Name, Body: in.Description, Rich: in.Rich, SEOTitle: in.SEOTitle, SEODescription: in.SEODescription})
			if err != nil {
				return err
			}
			data["localized_text"] = db.Raw("localized_text || jsonb_build_object(?::text,?::jsonb)", in.Locale, string(raw))
		}
		n, err := q.Update(ctx, data)
		if err == nil && n != 1 {
			return catalog.Invalid("name", lang.Get(r, "The entry has changed. Reload the page."))
		}
		if err == nil && in.Kind == "pages" {
			if err := storecontent.CheckPageImages(ctx, in.ID, images, role.Has(adminaccess.MediaRead)); err != nil {
				return err
			}
			return storecontent.ReplaceLocalizedImages(ctx, in.ID, images, []string{in.Locale})
		}
		return err
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(entriesPath + "?" + url.Values{"locale": {in.Locale}, "kind": {in.Kind}, "page": {strconv.Itoa(in.Page)}, "search": {in.Search}}.Encode())
}

func scopeMethods(q *db.Query, kind string) *db.Query {
	if kind == "shipping" {
		return q.WhereIn("kind", []string{"courier", "pickup", "free_shipping"})
	}
	if kind == "payments" {
		return q.WhereIn("kind", []string{"bank_transfer", "cash_on_delivery", "online_checkout"})
	}
	return q
}
