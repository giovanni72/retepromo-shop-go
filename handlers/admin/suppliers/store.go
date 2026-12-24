package suppliers

import (
	"context"
	"errors"
	"fmt"
	"go.laravel.com/lang"
	"io"
	"strings"
	"time"

	"app/jobs"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	s "app/support/suppliers"
	"go.laravel.com/db"
	"go.laravel.com/web"
)

const root = "/admin/suppliers"

type input struct {
	Action     string      `json:"action"`
	Name       string      `json:"name"`
	ID         int64       `json:"id"`
	Active     bool        `json:"active"`
	Token      string      `json:"token"`
	StockToken string      `json:"stock_token"`
	Settings   settings    `json:"settings"`
	Brand      string      `json:"brand"`
	Local      *int64      `json:"local"`
	Category   *int64      `json:"category"`
	Excluded   bool        `json:"excluded"`
	Fields     []string    `json:"fields"`
	Frequency  int         `json:"frequency"`
	Automatic  bool        `json:"automatic"`
	Operation  string      `json:"operation"`
	Options    s.Options   `json:"options"`
	File       *web.Upload `json:"file"`
}

func Store(r *web.Request) *web.Response {
	var i input
	if err := r.BindInto(&i); err != nil {
		return web.Fail(err)
	}
	var data []byte
	if i.File != nil {
		if i.Action != "start" || i.Operation != "stock" && i.Operation != "prices" || i.File.Size <= 0 || i.File.Size > 192<<20 {
			return web.Invalid("action", lang.Get(r, "Invalid or oversized supplier file."))
		}
		f, err := i.File.Open()
		if err != nil {
			return web.Fail(err)
		}
		defer f.Close()
		data, err = io.ReadAll(io.LimitReader(f, 192<<20+1))
		if err != nil || int64(len(data)) != i.File.Size {
			return web.Invalid("action", lang.Get(r, "Incomplete upload."))
		}
	}
	actor := models.CurrentUser(r).ID
	var id int64
	tab := "overview"
	err := db.Transaction(r, func(ctx context.Context) error {
		role, err := adminaccess.CheckActor(ctx, adminaccess.IntegrationsWrite)
		if err != nil {
			return err
		}
		if !role.Has(adminaccess.ProductsImport) || !role.Has(adminaccess.ProductsWrite) || !role.Has(adminaccess.MediaWrite) {
			return errors.New("permessi insufficienti")
		}
		switch i.Action {
		case "settings":
			tab = "settings"
			key := services.From(ctx).SupplierKey
			if strings.TrimSpace(i.Name) == "" || len(i.Name) > 150 || len(i.Token) > 4096 || len(i.StockToken) > 4096 {
				return errors.New("verifica nome e credenziali")
			}
			row := db.Values{"id": "camac", "name": strings.TrimSpace(i.Name), "active": i.Active, "settings": db.NewJSON(i.Settings), "updated_at": db.Raw("now()")}
			columns := []string{"name", "active", "settings", "updated_at"}
			for col, value := range map[string]string{"catalog_secret": i.Token, "stock_secret": i.StockToken} {
				if value == "" {
					continue
				}
				if key == nil {
					return errors.New("chiave applicazione non configurata")
				}
				row[col] = key.EncryptString(strings.TrimSpace(value))
				columns = append(columns, col)
			}
			_, err = s.Sources.Upsert(ctx, []db.Values{row}, []string{"id"}, columns)
		case "brand":
			tab = "brands"
			if !role.Has(adminaccess.BrandsWrite) {
				return errors.New("permesso marchi richiesto")
			}
			_, err = s.Brands.WhereEq("supplier", "camac").WhereEq("code", i.Brand).Update(ctx, db.Values{"brand_id": i.Local, "category_id": i.Category, "excluded": i.Excluded, "rules": db.NewJSON(i.Fields)})
		case "protect":
			tab = "catalog"
			_, err = s.Links.WhereEq("item_id", i.ID).Update(ctx, db.Values{"protected": db.NewJSON(i.Fields)})
		case "exclude":
			tab = "catalog"
			_, err = s.Items.WhereEq("id", i.ID).Update(ctx, db.Values{"excluded": i.Excluded})
		case "profile":
			tab = "schedule"
			if i.Name == "" || len(i.Name) > 100 || i.Frequency < 0 || i.Frequency > 525600 || i.Frequency > 0 && i.Frequency < 15 || i.Options.Force || i.Operation == "restore" || i.Operation == "prices" || i.Operation == "reconcile" {
				return errors.New("profilo o frequenza non validi")
			}
			if e := s.Validate(i.Operation, i.Options, false, i.Automatic); e != nil {
				return e
			}
			_, err = s.Profiles.Upsert(ctx, []db.Values{{"name": i.Name, "supplier": "camac", "actor": actor, "operation": i.Operation, "options": db.NewJSON(i.Options), "frequency": i.Frequency, "next_at": time.Now().Add(time.Duration(i.Frequency) * time.Minute), "automatic": i.Automatic}}, []string{"supplier", "name"}, []string{"actor", "operation", "options", "frequency", "automatic", "next_at"})
		case "delete":
			tab = "schedule"
			_, err = s.Profiles.WhereEq("id", i.ID).Delete(ctx)
		case "start":
			id, err = s.Start(ctx, actor, i.Operation, i.Options, data, false)
		case "pause", "resume", "cancel", "confirm":
			id = i.ID
			err = s.Control(ctx, id, i.Action)
		default:
			return errors.New("azione sconosciuta")
		}
		return err
	})
	if err != nil {
		var sqlErr interface{ SQLState() string }
		if errors.As(err, &sqlErr) {
			return web.Invalid("action", lang.Get(r, "Check the supplier data and mappings."))
		}
		return web.Invalid("action", err.Error())
	}
	if id > 0 {
		if i.Action != "pause" && i.Action != "cancel" {
			if err := jobs.WakeSupplier(r, id); err != nil {
				return web.Invalid("action", lang.Get(r, "The batch was saved. The scheduler will resume the queue."))
			}
		}
		return web.Redirect(fmt.Sprintf("%s?tab=history&run=%d", root, id))
	}
	return web.Redirect(root + "?tab=" + tab)
}
