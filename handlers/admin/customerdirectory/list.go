package customerdirectory

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/cookie"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/pagination"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/customergroups"
)

const directoryPath = "/admin/catalog/customers"
const directoryPageSizeCookie = "retepromo_admin_customer_page_size"
const customerName = "coalesce(nullif(trim(c.first_name || ' ' || c.last_name), ''), c.email)"

var directoryPageSizes = []int{10, 20, 50, 100}

type directoryFilters struct {
	Search    string `json:"q"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	Group     string `json:"group"`
	Kind      string `json:"kind"`
	State     string `json:"state"`
	Sort      string `json:"sort"`
	Direction string `json:"dir"`
	PerPage   string `json:"per_page"`
	groupID   int64
	pageSize  int
}

type directoryEntry struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Group  string `json:"group"`
	Kind   string `json:"kind"`
	Active bool   `json:"active"`
}

type groupChoice struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func Index(r *web.Request) *web.Response {
	filters, err := r.Query[directoryFilters]()
	if err != nil {
		return web.Fail(err)
	}
	savedSize := r.CookieValue(directoryPageSizeCookie)
	issues := filters.validate(r, savedSize)
	props, err := readDirectory(r, filters, len(issues) == 0)
	if err != nil {
		return web.Fail(err)
	}
	props["filters"], props["filterIssues"], props["pageSizes"] = filters, issues, directoryPageSizes
	response := inertia.Render("Admin/Customers/Index", props).
		WithHeader("Referrer-Policy", "no-referrer")
	if len(issues) > 0 {
		return response.WithStatus(http.StatusUnprocessableEntity)
	}
	if filters.PerPage != savedSize && r.URL.Query().Get("per_page") != "" {
		preference := cookie.New(directoryPageSizeCookie, filters.PerPage, 180*24*time.Hour)
		preference.Path = directoryPath
		response.WithCookie(preference)
	}
	return response
}

func readDirectory(r *web.Request, filters directoryFilters, valid bool) (inertia.Props, error) {
	groupName := "name_it"
	if adminaccess.Locale(r) == "en" {
		groupName = "name_en"
	}
	page := r.Page(filters.pageSize)
	nested := db.From(r).InTransaction()
	return db.TransactionValue(r, func(ctx context.Context) (inertia.Props, error) {
		if !nested {
			if _, err := db.Exec(ctx, "SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY"); err != nil {
				return nil, err
			}
		}
		groups, err := customergroups.Groups.Select("id").SelectRaw(groupName + " AS name").
			OrderByRaw("lower(" + groupName + ")").OrderBy("id").Get[groupChoice](ctx)
		if err != nil {
			return nil, err
		}
		rows, total := []directoryEntry{}, 0
		if valid {
			query := filters.customers()
			total, err = query.Count(ctx)
			if err != nil {
				return nil, err
			}
			page.Number = min(max(1, page.Number), max(1, (total+page.Size-1)/page.Size))
			rows, err = filters.pageRows(ctx, query, page, "g."+groupName)
			if err != nil {
				return nil, err
			}
		}
		return inertia.Props{
			"customers": pagination.New(rows, total, page).Appends(filters.query()),
			"groups":    groups,
		}, nil
	})
}

func (f *directoryFilters) validate(ctx context.Context, savedSize string) validation.Errors {
	issues := validation.Errors{}
	for _, field := range []struct {
		key, value string
		max        int
	}{{"q", f.Search, 254}, {"name", f.Name, 120}, {"email", f.Email, 120}} {
		var invalid validation.Errors
		catalog.CheckText(&invalid, field.key, field.value, field.max, false, false)
		if len(invalid) != 0 {
			issues.Add(field.key, adminaccess.Text(ctx, invalid.Messages(field.key)[0],
				fmt.Sprintf("Use up to %d characters without control characters.", field.max)))
		}
	}
	f.Search, f.Name, f.Email = strings.TrimSpace(f.Search), strings.TrimSpace(f.Name), strings.TrimSpace(f.Email)
	text := func(it, en string) string { return adminaccess.Text(ctx, it, en) }
	if f.Group != "" {
		id, err := strconv.ParseInt(f.Group, 10, 64)
		if err != nil || id < 1 {
			issues.Add("group", text("Scegli un gruppo cliente valido.", "Choose a valid customer group."))
		} else {
			f.groupID = id
		}
	}
	if f.Kind != "" && f.Kind != "private" && f.Kind != "business" {
		issues.Add("kind", text("Scegli Privato o Azienda.", "Choose Individual or Business."))
	}
	if f.State != "" && f.State != "active" && f.State != "inactive" {
		issues.Add("state", text("Scegli uno stato cliente valido.", "Choose a valid customer status."))
	}
	switch f.Sort {
	case "", "name":
		f.Sort = "name"
	case "email", "group", "kind", "state":
	default:
		issues.Add("sort", text("Scegli una colonna valida per l’ordinamento.", "Choose a valid sort column."))
		f.Sort = "name"
	}
	if f.Direction == "" {
		f.Direction = "asc"
	}
	if f.Direction != "asc" && f.Direction != "desc" {
		issues.Add("dir", text("Scegli un verso di ordinamento valido.", "Choose a valid sort direction."))
		f.Direction = "asc"
	}
	f.pageSize, _ = strconv.Atoi(savedSize)
	if !slices.Contains(directoryPageSizes, f.pageSize) {
		f.pageSize = 20
	}
	if f.PerPage != "" {
		size, err := strconv.Atoi(f.PerPage)
		if err != nil || !slices.Contains(directoryPageSizes, size) {
			issues.Add("per_page", text("Scegli un numero di clienti per pagina disponibile.", "Choose an available number of customers per page."))
		} else {
			f.pageSize = size
		}
	}
	f.PerPage = strconv.Itoa(f.pageSize)
	return issues
}

func (f directoryFilters) query() url.Values {
	params := url.Values{"sort": {f.Sort}, "dir": {f.Direction}, "per_page": {f.PerPage}}
	for key, value := range map[string]string{
		"q": f.Search, "name": f.Name, "email": f.Email, "group": f.Group, "kind": f.Kind, "state": f.State,
	} {
		if value != "" {
			params.Set(key, value)
		}
	}
	return params
}

func (f directoryFilters) customers() *db.Query {
	query := db.Table("customers AS c").Join("customer_groups AS g", "g.id", "=", "c.group_id")
	if f.Search != "" {
		query = query.WhereRaw("strpos(lower(c.first_name || ' ' || c.last_name || ' ' || c.email), lower(?)) > 0", f.Search)
	}
	if f.Name != "" {
		query = query.WhereRaw("strpos(lower("+customerName+"), lower(?)) > 0", f.Name)
	}
	if f.Email != "" {
		query = query.WhereRaw("strpos(lower(c.email), lower(?)) > 0", f.Email)
	}
	if f.groupID != 0 {
		query = query.WhereEq("c.group_id", f.groupID)
	}
	if f.Kind != "" {
		query = query.WhereEq("c.customer_type", f.Kind)
	}
	if f.State != "" {
		query = query.WhereEq("c.active", f.State == "active")
	}
	return query
}

func (f directoryFilters) pageRows(ctx context.Context, query *db.Query, page pagination.Page, groupName string) ([]directoryEntry, error) {
	order := "lower(" + customerName + ")"
	switch f.Sort {
	case "email":
		order = "lower(c.email)"
	case "group":
		order = "lower(" + groupName + ")"
	case "kind":
		order = "c.customer_type"
	case "state":
		order = "c.active"
	}
	query = query.Select("c.id", "c.email", "c.active").SelectRaw("c.customer_type AS kind").
		SelectRaw(customerName + " AS name").SelectRaw(groupName + ` AS "group"`)
	if f.Direction == "desc" {
		query = query.OrderByRaw(order + " DESC").OrderByDesc("c.id")
	} else {
		query = query.OrderByRaw(order).OrderBy("c.id")
	}
	return query.Offset((page.Number - 1) * page.Size).Limit(page.Size).Get[directoryEntry](ctx)
}
