package suppliers

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	sc "app/internal/supplierconnectors"
	"app/models"
	"app/services"
	"app/support/operationlog"
	s "app/support/suppliers"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/web"
)

type change struct {
	ID       string            `json:"id"`
	Revision int64             `json:"revision"`
	Active   bool              `json:"active"`
	Name     string            `json:"name"`
	Settings settings          `json:"settings"`
	Config   sc.Config         `json:"config"`
	Secrets  map[string]string `json:"secrets"`
	Remove   []string          `json:"remove"`
	Channel  string            `json:"channel"`
	Action   string            `json:"action"`
}
type result struct {
	Status string    `json:"status"`
	At     time.Time `json:"at"`
}

type card struct {
	ID       string                     `json:"id"`
	Revision int64                      `json:"revision"`
	Name     string                     `json:"name"`
	Active   bool                       `json:"active"`
	Settings db.JSON[settings]          `json:"settings"`
	Config   db.JSON[sc.Config]         `json:"config"`
	Present  db.JSON[[]string]          `json:"present"`
	Checks   db.JSON[map[string]result] `json:"checks"`
}

func connectionCards(ctx context.Context) ([]card, error) {
	return db.Select[card](ctx, `SELECT id,revision,name,active,settings,connections AS config,checks,
 to_jsonb(ARRAY(SELECT jsonb_object_keys(vault) UNION SELECT 'catalog' WHERE catalog_secret<>'' UNION SELECT 'stock' WHERE stock_secret<>'')) AS present
 FROM suppliers ORDER BY id='camac' DESC,name,id`)
}

var invalid = errors.New("supplier connection")
var channels = []string{"api", "stock", "prices", "portal", "transfer"}

func Connections(r *web.Request) *web.Response {
	var i change
	redirect := web.Redirect(root + "?tab=settings")
	fail := func() *web.Response {
		return redirect.WithError("action", lang.Get(r, "Check the supplier data and mappings."))
	}
	if r.BindInto(&i) != nil || !sc.Code.MatchString(i.ID) || i.Revision < 0 {
		return fail()
	}
	actor := models.CurrentUser(r).ID
	write := func(fn func(context.Context) error) error {
		return operationlog.Transaction(operationlog.WithActor(r, actor), func(ctx context.Context) error {
			if err := s.Authorize(ctx, actor); err != nil {
				return err
			}
			return fn(ctx)
		})
	}
	switch i.Action {
	case "save":
		if write(i.save) != nil {
			return fail()
		}
	case "check":
		if i.Revision == 0 || len(sc.Fields(i.ID, i.Channel)) == 0 || s.Authorize(r, actor) != nil {
			return fail()
		}
		status, e := i.probe(r)
		if e != nil {
			return fail()
		}
		if write(func(ctx context.Context) error {
			return i.update(ctx, db.Values{"checks": db.Raw("checks || ?::jsonb", db.NewJSON(map[string]result{i.Channel: {status, time.Now().UTC()}}))})
		}) != nil {
			return fail()
		}
	default:
		return fail()
	}
	return redirect
}

func (i change) update(ctx context.Context, v db.Values) error {
	n, e := s.Sources.WhereEq("id", i.ID).WhereEq("revision", i.Revision).Update(ctx, v)
	if e != nil || n != 1 {
		return invalid
	}
	return nil
}

type credentials struct {
	Config  db.JSON[sc.Config]
	Vault   db.JSON[map[string]string]
	Catalog string
	Stock   string
}

func (i change) current(ctx context.Context) (credentials, error) {
	if i.Revision == 0 {
		return credentials{Vault: db.NewJSON(map[string]string{})}, nil
	}
	return db.SelectOne[credentials](db.Writer(ctx), `SELECT connections AS config,vault,catalog_secret AS catalog,stock_secret AS stock FROM suppliers WHERE id=? AND revision=?`, i.ID, i.Revision)
}

func (i change) save(ctx context.Context) error {
	i.Name = strings.TrimSpace(i.Name)
	a := i.Settings
	if i.Name == "" || len(i.Name) > 150 || len(a.Email) > 254 || len(a.Contact) > 160 || len(a.Phone) > 80 || len(a.Notes) > 4096 || a.Website != "" && !sc.HTTPS(a.Website) || !i.Config.Valid(i.ID) {
		return invalid
	}
	old, e := i.current(ctx)
	if e != nil {
		return e
	}
	vault := old.Vault.V
	if vault == nil {
		vault = map[string]string{}
	}
	vault["catalog"], vault["stock"] = old.Catalog, old.Stock
	key := services.From(ctx).SupplierKey
	allowed := []string{}
	for _, ch := range channels {
		for _, k := range sc.Fields(i.ID, ch) {
			allowed = append(allowed, k)
			v := i.Secrets[k]
			switch {
			case slices.Contains(i.Remove, k):
				if v != "" {
					return invalid
				}
				delete(vault, k)
			case v != "":
				if key == nil || len(v) > 4096 && k != "private_key" || len(v) > 32768 || strings.TrimSpace(v) == "" || strings.ContainsRune(v, 0) {
					return invalid
				}
				if k == "stock" || k == "catalog" || k == "prices" {
					v = strings.TrimSpace(v)
				}
				vault[k] = key.EncryptString(v)
			case vault[k] != "" && old.Config.V.Endpoint(ch) != i.Config.Endpoint(ch):
				return invalid
			}
			if vault[k] != "" && i.Config.Endpoint(ch) == "" && !(i.ID == "camac" && (ch == "api" || ch == "stock")) {
				return invalid
			}
		}
	}
	for k := range i.Secrets {
		if !slices.Contains(allowed, k) {
			return invalid
		}
	}
	for _, k := range i.Remove {
		if !slices.Contains(allowed, k) {
			return invalid
		}
	}
	if (vault["private_key"] != "" || vault["passphrase"] != "") && i.Config.Protocol != "sftp" {
		return invalid
	}
	row := db.Values{"name": i.Name, "active": i.Active, "settings": db.NewJSON(a), "connections": db.NewJSON(i.Config), "updated_at": db.Raw("now()"), "catalog_secret": vault["catalog"], "stock_secret": vault["stock"]}
	delete(vault, "catalog")
	delete(vault, "stock")
	row["vault"] = db.NewJSON(vault)
	if i.Revision == 0 {
		if i.ID == "camac" && i.Config.Portal == "" {
			i.Config.Portal = sc.CamacPortal
			row["connections"] = db.NewJSON(i.Config)
		}
		row["id"] = i.ID
		return s.Sources.Insert(ctx, row)
	}
	return i.update(ctx, row)
}

type checker interface {
	Check(context.Context, sc.Probe) string
}

func (i change) probe(ctx context.Context) (string, error) {
	old, e := i.current(ctx)
	if e != nil {
		return "", e
	}
	svc := services.From(ctx)
	c, ok := svc.Suppliers.(checker)
	if !ok || svc.SupplierKey == nil {
		return sc.Unavailable, nil
	}
	p := sc.Probe{Supplier: i.ID, Channel: i.Channel, Endpoint: old.Config.V.Endpoint(i.Channel), Credentials: map[string]string{}}
	for _, k := range sc.Fields(i.ID, i.Channel) {
		enc := old.Vault.V[k]
		switch k {
		case "catalog":
			enc = old.Catalog
		case "stock":
			enc = old.Stock
			if enc == "" && i.ID == "camac" {
				enc = old.Catalog
			}
		}
		if enc == "" {
			continue
		}
		v, e := svc.SupplierKey.DecryptString(enc)
		if e != nil {
			return "failed", nil
		}
		p.Credentials[k] = v
	}
	status := c.Check(ctx, p)
	if status != "ok" && status != "failed" {
		return sc.Unavailable, nil
	}
	return status, nil
}
