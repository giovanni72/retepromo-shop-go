package suppliers

import (
	"app/internal/supplierconnectors/camac"
	"app/internal/supplierconnectors/gor"
	"app/internal/supplierconnectors/koala"
	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
	s "app/support/suppliers"
	"context"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
	"io"
	"net/http"
	"time"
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
	Supplier string `json:"supplier"`
	Brand    string `json:"brand"`
	Query    string `json:"q"`
	Filter   string `json:"filter"`
	Page     int    `json:"page"`
	Run      int64  `json:"run"`
	Item     int64  `json:"item"`
	Tab      string `json:"tab"`
}
type settings struct {
	Website string `json:"website"`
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
	if f.Supplier == "" {
		f.Supplier = "camac"
	}
	if f.Supplier != "camac" && f.Supplier != "innova" && !gor.Supported(f.Supplier) && !koala.Supported(f.Supplier) {
		return web.Abort(404)
	}
	f.Page = max(1, min(100000, f.Page))
	if f.Tab == "" {
		f.Tab = "overview"
	}
	sources, err := db.Select[source](r, "SELECT name,active,settings,catalog_secret<>'' AS catalog,stock_secret<>'' AS stock FROM suppliers WHERE id=?", f.Supplier)
	if err != nil {
		return web.Fail(err)
	}
	refs, err := catalog.Choices(r)
	if err != nil {
		return web.Fail(err)
	}
	brands, err := s.BrandsWithCategories.WhereEq("supplier", f.Supplier).OrderBy("name").Get[s.Brand](r)
	if err != nil {
		return web.Fail(err)
	}
	runs, err := s.Runs.WhereEq("supplier", f.Supplier).OrderByDesc("id").Limit(50).Get[s.Run](r)
	if err != nil {
		return web.Fail(err)
	}
	type profileStatus struct {
		s.Profile
		LastSuccess *time.Time `json:"last_success" db:"last_success"`
		LastAttempt *time.Time `json:"last_attempt" db:"last_attempt"`
	}
	profiles, err := s.Profiles.WhereEq("supplier", f.Supplier).SelectRaw(`supplier_profiles.*,
 (SELECT max(updated_at) FROM supplier_runs WHERE profile_id=supplier_profiles.id AND operation=supplier_profiles.operation AND state='completed') AS last_success,
 (SELECT max(created_at) FROM supplier_runs WHERE profile_id=supplier_profiles.id AND operation=supplier_profiles.operation) AS last_attempt`).OrderBy("name").Get[profileStatus](r)
	if err != nil {
		return web.Fail(err)
	}
	type countsData struct{ Products, Variants, Linked, Issues, Missing int64 }
	counts := inertia.Lazy(func(ctx context.Context) (countsData, error) {
		return db.SelectOne[countsData](ctx, `SELECT count(*) products,coalesce(sum(jsonb_array_length(nullif(data->'Variants','null'::jsonb))),0) variants,count(l.item_id) linked,count(*) FILTER (WHERE problem<>'') issues,count(*) FILTER (WHERE missing) missing FROM supplier_products p LEFT JOIN supplier_links l ON l.item_id=p.id WHERE p.supplier=?`, f.Supplier)
	})
	props := inertia.Props{"basicBrands": koala.BasicBrands, "onlineCatalogs": koala.OnlineCatalogs, "remoteSources": koala.Remotes, "fileSources": koala.Sources, "catalogFiles": koala.CatalogFiles(), "sources": sources, "references": refs, "brands": brands, "runs": runs, "profiles": profiles, "counts": counts, "filters": f}
	if f.Tab == "settings" {
		cards, e := connectionCards(r)
		if e != nil {
			return web.Fail(e)
		}
		props["connections"] = cards
	}
	if f.Tab == "catalog" {
		q := s.Selection(f.Supplier, s.Options{Brand: f.Brand, Query: f.Query, Filter: f.Filter})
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
		rows, err := q.SelectRaw(`id,name,model,brand,problem,missing,excluded,data->>'Excluded' AS reason,coalesce(jsonb_array_length(nullif(data->'Variants','null'::jsonb)),0) AS variants,(SELECT product_id FROM supplier_links WHERE item_id=supplier_products.id) AS linked`).OrderBy("model").Offset((f.Page - 1) * 25).Limit(25).Get[listing](r)
		if err != nil {
			return web.Fail(err)
		}
		props["items"], props["total"] = rows, total
	}
	if f.Item > 0 {
		item, err := s.Items.WhereEq("supplier", f.Supplier).Find[s.Item](r, f.Item)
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
			PriceRun int64     `db:"price_run" json:"-"`
			Source   string    `json:"source"`
			Acquired time.Time `json:"acquired"`
			SKU      string    `json:"sku"`
			Net      *int64    `json:"net"`
			Stock    *int      `json:"stock"`
		}
		skus := []string{}
		for _, v := range item.Data.V.Variants {
			skus = append(skus, v.SKU)
		}
		offers := map[string]offer{}
		catalogTime, e := s.Runs.WhereEq("id", item.RunID).Value[time.Time](r, "created_at")
		if e != nil {
			return web.Fail(e)
		}
		if len(skus) > 0 {
			rows, e := db.Table("supplier_values").SelectRaw("sku,net,stock,coalesce(price_run,0) AS price_run,coalesce((SELECT created_at FROM supplier_runs WHERE id=price_run),now()) AS acquired").WhereEq("supplier", f.Supplier).WhereIn("sku", skus).Get[offer](r)
			if e != nil {
				return web.Fail(e)
			}
			for _, x := range rows {
				offers[x.SKU] = x
			}
		}
		for _, v := range item.Data.V.Variants {
			x := offers[v.SKU]
			x.SKU = v.SKU
			x.Source = "CSV"
			if !s.UseListPrice(v.Net, x.Net, x.PriceRun, item.RunID) {
				x.Net = &v.Net
				x.Source = "Catalogo"
				x.Acquired = catalogTime
			}
			offers[v.SKU] = x
		}
		props["offers"] = offers
		props["item"], props["local"], props["links"] = item, local, links
	}
	if f.Run > 0 {
		run, err := s.Runs.WhereEq("supplier", f.Supplier).Find[s.Run](r, f.Run)
		if err != nil {
			return web.Abort(404)
		}
		q := s.Changes.WhereEq("run_id", run.ID)
		if f.Filter == "error" {
			q = q.WhereRaw("(state IN ('error','warning') OR (state='unchanged' AND message='Nessuno SKU aggiornabile') OR jsonb_exists_any(after_data->'StockCheck',ARRAY['Missing','Limited','Expired']) OR (state='applied' AND message<>'' AND message NOT IN ('Nuova bozza','Aggiornamento')))")
		} else if f.Filter != "" {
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
		restorable, e := s.Changes.WhereEq("run_id", run.ID).WhereEq("state", "applied").WhereRaw("(before_data->>'ID')::bigint>0").Exists(r)
		if e != nil {
			return web.Fail(e)
		}
		props["restorable"] = restorable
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
	if e != nil || !(koala.Supported(item.Supplier) || gor.Supported(item.Supplier) || item.Supplier == "camac" || item.Supplier == "innova") || f.Position >= len(item.Data.V.Images) {
		return web.Abort(404)
	}
	var b []byte
	if koala.Supported(item.Supplier) {
		b, e = s.SupplierImage(r, item.Supplier, item.Data.V.Images[f.Position])
	} else if gor.Supported(item.Supplier) {
		b, e = s.GorFile(r, item.Supplier, item.Data.V.Images[f.Position])
	} else if item.Supplier == "innova" {
		b, e = s.InnovaFile(r, "image", item.Data.V.Images[f.Position])
	} else {
		b, e = services.From(r).Suppliers.Fetch(r, camac.Request{Operation: "image", Path: item.Data.V.Images[f.Position]})
	}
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

func TopTex(r *web.Request) *web.Response {
	f, e := r.Query[struct {
		Brand string `json:"brand"`
		Page  int    `json:"page"`
	}]()
	if e != nil || !koala.ValidTopPage(f.Brand, f.Page) {
		return web.Abort(422)
	}
	data, e := s.TopTexPage(r, f.Brand, f.Page)
	if e != nil {
		return web.Abort(502)
	}
	return web.Stream(func(w io.Writer) error { _, err := w.Write(data); return err }).WithHeader("Content-Disposition", "attachment; filename=toptex.json").WithHeader("Content-Type", "application/json").WithHeader("Cache-Control", "private, no-store").WithHeader("X-Content-Type-Options", "nosniff")
}
func Siggi(r *web.Request) *web.Response {
	data, e := s.SiggiCSV(r)
	if e != nil {
		return web.Abort(502)
	}
	return web.Stream(func(w io.Writer) error { _, err := w.Write(data); return err }).WithHeader("Content-Disposition", "attachment; filename=dispo.csv").WithHeader("Content-Type", "text/csv").WithHeader("Cache-Control", "private, no-store").WithHeader("X-Content-Type-Options", "nosniff")
}
