package suppliers

import (
	"app/internal/supplierconnectors/camac"
	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
	s "app/support/suppliers"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
	"io"
	"net/http"
)

func Guard(r *web.Request, next web.Next) *web.Response {
	if !s.Enabled(r) {
		return web.Abort(404)
	}
	role := adminaccess.Current(r)
	if !role.Has(adminaccess.IntegrationsWrite) || !role.Has(adminaccess.ProductsImport) || !role.Has(adminaccess.ProductsWrite) || !role.Has(adminaccess.MediaWrite) {
		return web.Abort(403)
	}
	return next(r)
}

type filters struct {
	Brand  string `json:"brand"`
	Query  string `json:"q"`
	Filter string `json:"filter"`
	Page   int    `json:"page"`
	Run    int64  `json:"run"`
	Item   int64  `json:"item"`
	Tab    string `json:"tab"`
}
type settings struct {
	Contact string `json:"contact"`
	Email   string `json:"email"`
	Notes   string `json:"notes"`
	Phone   string `json:"phone"`
}
type source struct {
	Name     string            `json:"name"`
	Active   bool              `json:"active"`
	Settings db.JSON[settings] `json:"settings"`
	Catalog  bool              `json:"catalog"`
	Stock    bool              `json:"stock"`
}

func Index(r *web.Request) *web.Response {
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}
	f.Page = max(1, min(100000, f.Page))
	if f.Tab == "" {
		f.Tab = "overview"
	}
	sources, err := db.Select[source](r, "SELECT name,active,settings,catalog_secret<>'' AS catalog,stock_secret<>'' AS stock FROM suppliers WHERE id='camac'")
	if err != nil {
		return web.Fail(err)
	}
	refs, err := catalog.Choices(r)
	if err != nil {
		return web.Fail(err)
	}
	brands, err := s.Brands.OrderBy("name").Get[s.Brand](r)
	if err != nil {
		return web.Fail(err)
	}
	runs, err := s.Runs.OrderByDesc("id").Limit(50).Get[s.Run](r)
	if err != nil {
		return web.Fail(err)
	}
	profiles, err := s.Profiles.OrderBy("name").Get[s.Profile](r)
	if err != nil {
		return web.Fail(err)
	}
	counts, err := db.SelectOne[struct{ Products, Variants, Linked, Issues, Missing int64 }](r, `SELECT count(*) products,coalesce(sum(jsonb_array_length(data->'Variants')),0) variants,count(l.item_id) linked,count(*) FILTER (WHERE problem<>'') issues,count(*) FILTER (WHERE missing) missing FROM supplier_products p LEFT JOIN supplier_links l ON l.item_id=p.id`)
	if err != nil {
		return web.Fail(err)
	}
	props := inertia.Props{"sources": sources, "references": refs, "brands": brands, "runs": runs, "profiles": profiles, "counts": counts, "filters": f}
	if f.Tab == "catalog" {
		q := s.Selection(s.Options{Brand: f.Brand, Query: f.Query, Filter: f.Filter})
		total, err := q.Count(r)
		if err != nil {
			return web.Fail(err)
		}
		type listing struct {
			ID       int64  `json:"id"`
			Name     string `json:"name"`
			Model    string `json:"model"`
			Brand    string `json:"brand"`
			Problem  string `json:"problem"`
			Missing  bool   `json:"missing"`
			Excluded bool   `json:"excluded"`
			Reason   string `json:"reason"`
			Variants int    `json:"variants"`
			Linked   *int64 `json:"linked"`
		}
		rows, err := q.SelectRaw(`id,name,model,brand,problem,missing,excluded,data->>'Excluded' AS reason,jsonb_array_length(data->'Variants') AS variants,(SELECT product_id FROM supplier_links WHERE item_id=supplier_products.id) AS linked`).OrderBy("model").Offset((f.Page - 1) * 25).Limit(25).Get[listing](r)
		if err != nil {
			return web.Fail(err)
		}
		props["items"], props["total"] = rows, total
	}
	if f.Item > 0 {
		item, err := s.Items.Find[s.Item](r, f.Item)
		if err != nil {
			return web.Abort(404)
		}
		local, err := s.Current(r, item, false)
		if err != nil {
			return web.Fail(err)
		}
		links, err := s.Links.WhereEq("item_id", item.ID).Get[s.Link](r)
		if err != nil {
			return web.Fail(err)
		}
		type offer struct {
			SKU   string `json:"sku"`
			Net   *int64 `json:"net"`
			Stock *int   `json:"stock"`
		}
		skus := []string{}
		for _, v := range item.Data.V.Variants {
			skus = append(skus, v.SKU)
		}
		offers := map[string]offer{}
		if len(skus) > 0 {
			rows, e := db.Table("supplier_values").WhereEq("supplier", "camac").WhereIn("sku", skus).Get[offer](r)
			if e != nil {
				return web.Fail(e)
			}
			for _, x := range rows {
				offers[x.SKU] = x
			}
		}
		props["offers"] = offers
		props["item"], props["local"], props["links"] = item, local, links
	}
	if f.Run > 0 {
		run, err := s.Runs.Find[s.Run](r, f.Run)
		if err != nil {
			return web.Abort(404)
		}
		q := s.Changes.WhereEq("run_id", run.ID)
		if f.Filter != "" {
			q = q.WhereEq("state", f.Filter)
		}
		total, err := q.Count(r)
		if err != nil {
			return web.Fail(err)
		}
		rows, err := q.OrderBy("item_id").Offset((f.Page - 1) * 20).Limit(20).Get[s.Change](r)
		if err != nil {
			return web.Fail(err)
		}
		props["run"], props["changes"], props["total"] = run, rows, total
	}
	return inertia.Render("Admin/Suppliers/Index", props).WithHeader("Cache-Control", "no-store")
}

func Image(r *web.Request) *web.Response {
	f, e := r.Query[struct {
		Item     int64 `json:"item"`
		Position int   `json:"position"`
	}]()
	if e != nil || f.Item < 1 || f.Position < 0 {
		return web.Abort(404)
	}
	item, e := s.Items.Find[s.Item](r, f.Item)
	if e != nil || f.Position >= len(item.Data.V.Images) {
		return web.Abort(404)
	}
	b, e := services.From(r).Suppliers.Fetch(r, camac.Request{Operation: "image", Path: item.Data.V.Images[f.Position]})
	if e != nil {
		return web.Abort(502)
	}
	mime := http.DetectContentType(b)
	switch mime {
	case "image/jpeg", "image/png", "image/webp", "image/gif":
	default:
		return web.Abort(415)
	}
	return web.Stream(func(w io.Writer) error { _, err := w.Write(b); return err }).WithHeader("Content-Type", mime).WithHeader("X-Content-Type-Options", "nosniff").WithHeader("Cache-Control", "private, max-age=900")
}
