package products

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/pagination"
	"go.laravel.com/web"

	"app/internal/shopmodules"
	"app/models"
	"app/services"
	"app/support/adminaccess"
)

type Remo struct{}
type Interpretation struct{}
type RemoSettings struct {
	Enabled bool   `json:"enabled"`
	Model   string `json:"model"`
}

var remoTools = []string{"search_products", "help"}

func RequireRemo(r *web.Request, next web.Next) *web.Response {
	svc := services.From(r)
	if _, support := adminaccess.CurrentSupport(r); support || !(svc.Network != nil || svc.AISearch) {
		return web.Abort(404)
	}
	return next(r)
}

func preferences(r *web.Request) (RemoSettings, error) {
	return db.SelectOne[RemoSettings](r, "SELECT enabled,model FROM admin_remo_settings WHERE singleton")
}

func (RemoSettings) Update(r *web.Request) *web.Response {
	f, err := r.Bind[RemoSettings]()
	if err != nil {
		return web.Fail(err)
	}
	if f.Model != "" && !(shopmodules.AIInput{Model: f.Model}).Valid() {
		return web.Abort(422)
	}
	if _, err = db.Exec(r, "UPDATE admin_remo_settings SET enabled=?, model=? WHERE singleton", f.Enabled, f.Model); err != nil {
		return web.Fail(err)
	}
	return web.JSON(f)
}

type message struct {
	Thread   string `json:"thread"`
	Question string `json:"question"`
	Answer   string `json:"answer"`
	Filters  string `json:"filters"`
}

func (Remo) Index(r *web.Request) *web.Response {
	s, err := preferences(r)
	if err != nil {
		return web.Fail(err)
	}
	rows := []message{}
	if s.Enabled {
		rows, err = db.Select[message](r, "SELECT thread,question,answer,filters FROM admin_remo_messages WHERE user_id=? ORDER BY id DESC LIMIT 100", models.CurrentUser(r).ID)
		if err != nil {
			return web.Fail(err)
		}
	} else if !adminaccess.Current(r).Owner() {
		return web.Abort(404)
	}
	return web.JSON(map[string]any{"settings": s, "messages": rows, "tools": remoTools, "models": shopmodules.AIModels()})
}

func (Interpretation) Store(r *web.Request) *web.Response {
	s, err := preferences(r)
	if err != nil {
		return web.Fail(err)
	}
	if !s.Enabled {
		return web.Abort(403)
	}
	f, err := r.Bind[shopmodules.AdminPrompt]()
	if err != nil {
		return web.Fail(err)
	}
	f.Model = s.Model
	if !f.Valid() {
		return web.Abort(422)
	}
	return web.JSON(f)
}

type requestPlan struct {
	Thread   string                  `json:"thread"`
	Question string                  `json:"question"`
	Plan     shopmodules.ProductPlan `json:"plan"`
}

func (Remo) Store(r *web.Request) *web.Response {
	s, err := preferences(r)
	if err != nil {
		return web.Fail(err)
	}
	if !s.Enabled {
		return web.Abort(403)
	}
	in, err := r.Bind[requestPlan]()
	if err != nil {
		return web.Fail(err)
	}
	if !slices.Contains(remoTools, in.Plan.Tool) || !(shopmodules.AdminPrompt{Question: in.Question}).Valid() {
		return web.Abort(422)
	}
	user := models.CurrentUser(r).ID
	if in.Thread == "" {
		in.Thread = rand.Text()
	} else {
		ok, err := db.Table("admin_remo_messages").WhereEq("user_id", user).WhereEq("thread", in.Thread).Exists(r)
		if err != nil {
			return web.Fail(err)
		}
		if !ok {
			return web.Abort(404)
		}
	}
	m := message{Thread: in.Thread, Question: in.Question}
	switch in.Plan.Tool {
	case "help":
		m.Answer = "Posso cercare e contare prodotti per nome, codice, marca, categoria, stato, prezzo e scorte. Posso anche trovare schede incomplete. Non modifico il catalogo."
	case "search_products":
		f, err := r.Query[filters]()
		if err != nil {
			return web.Fail(err)
		}
		if err = f.applyPlan(r, in.Plan); err != nil {
			if errors.Is(err, errFilter) {
				return web.Abort(422)
			}
			return web.Fail(err)
		}
		if !f.parseComparisons() || f.PrintCodeID != 0 && !services.From(r).ConfiguratorReady(r) {
			return web.Abort(422)
		}
		page, err := readProductPage(r, f, pagination.Page{Number: 1, Size: 3})
		if err != nil {
			return web.Fail(err)
		}
		m.Answer = fmt.Sprintf("Prodotti trovati · %d", page.Total())
		for _, row := range page.Items() {
			m.Answer += "\n" + row.Model + " · " + row.Name
		}
		m.Filters = f.link()
	default:
		return web.Abort(422)
	}
	_, err = db.Exec(r, "INSERT INTO admin_remo_messages(user_id,thread,question,answer,filters) VALUES(?,?,?,?,?)", user, m.Thread, m.Question, m.Answer, m.Filters)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(m)
}

var errFilter = errors.New("invalid filter")

func (f *filters) applyPlan(r *web.Request, p shopmodules.ProductPlan) error {
	for _, v := range []string{p.Query, p.Model, p.Brand, p.Category, p.Status, p.Type, p.Price, p.PriceOp, p.Stock, p.StockOp} {
		if v != "" && (len([]rune(v)) > 120 || strings.ContainsRune(v, 0)) {
			return errFilter
		}
	}
	if p.Status != "" {
		f.Status = p.Status
	}
	if p.Type != "" {
		f.Type = p.Type
	}
	if p.Query != "" {
		f.Search = p.Query
	}
	if p.Model != "" {
		f.Model = p.Model
	}
	if p.Price != "" {
		f.Price, f.PriceOp = p.Price, p.PriceOp
	}
	if p.Price != "" && p.PriceOp == "eq" {
		f.PriceOp = ""
	}
	if p.Stock != "" {
		f.Stock, f.StockOp = p.Stock, p.StockOp
	}
	if p.Stock != "" && p.StockOp == "eq" {
		f.StockOp = ""
	}
	if p.MissingCategory {
		f.MissingCategory = true
	}
	if p.MissingImage {
		f.MissingImage = true
	}
	if p.MissingPrint {
		f.PrintCodeID = -1
	}
	for _, ref := range []struct {
		name, table string
		target      *int64
	}{{p.Brand, "catalog_brands", &f.BrandID}, {p.Category, "catalog_categories", &f.CategoryID}} {
		if ref.name == "" {
			continue
		}
		ids, err := db.Table(ref.table).WhereRaw("lower(name)=lower(?)", ref.name).Limit(2).Pluck[int64](r, "id")
		if err != nil {
			return err
		}
		if len(ids) != 1 {
			return errFilter
		}
		*ref.target = ids[0]
	}
	if f.CategoryID > 0 && f.MissingCategory || (f.Status != "" && f.Status != "draft" && f.Status != "published") || (f.Type != "" && f.Type != "simple" && f.Type != "variable") {
		return errFilter
	}
	if f.Sort == "" {
		f.Sort = "name"
	}
	if _, ok := sortColumns[f.Sort]; !ok {
		return errFilter
	}
	if f.Direction != "" && f.Direction != "asc" && f.Direction != "desc" {
		return errFilter
	}
	if f.Direction == "" {
		f.Direction = "asc"
	}
	return nil
}

func (f filters) link() string {
	v := url.Values{}
	for k, s := range map[string]string{"selection": f.Selection, "q": f.Search, "status": f.Status, "type": f.Type, "model": f.Model, "price": f.Price, "stock": f.Stock, "price_op": f.PriceOp, "stock_op": f.StockOp, "modified_date": f.Modified} {
		if s != "" {
			v.Set(k, s)
		}
	}
	for k, n := range map[string]int64{"id": f.ID, "category_id": f.CategoryID, "brand_id": f.BrandID, "print_code_id": f.PrintCodeID} {
		if n != 0 {
			v.Set(k, strconv.FormatInt(n, 10))
		}
	}
	if f.MissingCategory {
		v.Set("missing_category", "true")
	}
	if f.MissingImage {
		v.Set("missing_image", "true")
	}
	return "/admin/catalog/products?" + v.Encode()
}
