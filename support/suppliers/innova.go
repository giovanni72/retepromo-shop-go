package suppliers

import (
	"app/internal/supplierconnectors/camac"
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	sc "app/internal/supplierconnectors"
	"app/internal/supplierconnectors/innova"
	"app/internal/supplierconnectors/koala"
	"app/services"
	"go.laravel.com/db"
)

type innovaClient interface {
	Innova(context.Context, sc.InnovaRequest) ([]byte, error)
}

func InnovaFile(ctx context.Context, resource, path string) ([]byte, error) {
	svc := services.From(ctx)
	client, ok := svc.Suppliers.(innovaClient)
	bad := errors.New("Verifica connessione e credenziali Innova")
	if !ok || !Enabled(ctx) || svc.SupplierKey == nil {
		return nil, bad
	}
	card, e := Sources.WhereEq("id", "innova").WhereEq("active", true).SelectRaw("connections, vault").First[struct {
		Connections db.JSON[sc.Config]
		Vault       db.JSON[map[string]string]
	}](ctx)
	if e != nil {
		return nil, bad
	}
	channel, endpoint := "transfer", sc.InnovaFTP
	if resource == "image" {
		channel, endpoint = "portal", sc.InnovaPortal
	}
	if card.Connections.V.Endpoint(channel) != endpoint {
		return nil, bad
	}
	p := sc.Probe{Supplier: "innova", Channel: channel, Endpoint: endpoint, Credentials: map[string]string{}}
	for _, k := range []string{channel + "_user", channel + "_password"} {
		v, e := svc.SupplierKey.DecryptString(card.Vault.V[k])
		if e != nil || v == "" {
			return nil, bad
		}
		p.Credentials[k] = v
	}
	return client.Innova(ctx, sc.InnovaRequest{Access: p, Resource: resource, Path: path})
}

func (r Run) innovaCatalog(ctx context.Context) error {
	src, e := r.input(ctx)
	if e != nil {
		return e
	}
	c, e := innova.List(src)
	if e != nil {
		return e
	}
	note := ""
	hasExcel, e := Snapshots.WhereEq("run_id", r.ID).WhereEq("part", "innova.xlsx").Exists(ctx)
	if e != nil {
		return e
	}
	if hasExcel {
		book, e := File(ctx, r.ID, "innova.xlsx")
		if e != nil {
			return e
		}
		ftp, e := InnovaFile(ctx, "stock", "")
		if e != nil {
			return e
		}
		added, missing, e := c.CompleteGildan(book, ftp)
		if e != nil {
			return e
		}
		note = fmt.Sprintf(" · %d varianti verificate con Excel · %d senza prezzo", added, missing)
	}
	descriptions, e := InnovaFile(ctx, "descriptions", "")
	if e != nil {
		return e
	}
	colors, e := InnovaFile(ctx, "colors", "")
	if e != nil {
		return e
	}
	if e = c.Enrich(bytes.NewReader(descriptions), bytes.NewReader(colors)); e != nil {
		return e
	}
	return r.storeCatalog(ctx, "Innova", c.Brands, c.Products, note)
}
func (r Run) storeCatalog(ctx context.Context, title string, productBrands map[string]string, products map[string]*camac.Product, note string) error {
	brands := map[string]bool{}
	byBrand := map[string][]string{}
	for code, name := range productBrands {
		brands[name] = true
		if r.Options.V.Brand == "" || r.Options.V.Brand == name {
			byBrand[name] = append(byBrand[name], code)
		}
	}
	if len(byBrand) == 0 {
		return errors.New("Marchio assente dal listino")
	}
	return db.Transaction(ctx, func(tx context.Context) error {
		if _, e := Sources.WhereEq("id", r.Supplier).LockForUpdate().Value[string](tx, "id"); e != nil {
			return e
		}
		rows := []db.Values{}
		for _, name := range slices.Sorted(maps.Keys(brands)) {
			rows = append(rows, db.Values{"supplier": r.Supplier, "code": name, "name": name})
		}
		if _, e := Brands.Upsert(tx, rows, []string{"supplier", "code"}, []string{"name"}); e != nil {
			return e
		}
		total, variants := 0, 0
		for _, brand := range slices.Sorted(maps.Keys(byBrand)) {
			q := Items.WhereEq("supplier", r.Supplier).WhereEq("brand", brand)
			newer, e := q.WhereRaw("run_id>?", r.ID).Exists(tx)
			if e != nil {
				return e
			}
			if newer {
				return errors.New("Listino superato")
			}
			// A portal export may cover just one page or category of a brand.
			if !koala.Supported(r.Supplier) {
				if _, e := Items.WhereEq("supplier", r.Supplier).WhereEq("brand", brand).Update(tx, db.Values{"missing": true}); e != nil {
					return e
				}
			}
			codes := byBrand[brand]
			slices.Sort(codes)
			for batch := range slices.Chunk(codes, 50) {
				models := []string{}
				rows = nil
				for _, code := range batch {
					p := products[code]
					models = append(models, p.Model)
					rows = append(rows, db.Values{"supplier": r.Supplier, "brand": brand, "model": p.Model, "name": p.Name, "data": db.NewJSON(p), "problem": p.Problem, "run_id": r.ID, "missing": false, "updated_at": time.Now()})
					total++
					variants += len(p.Variants)
				}
				conflict, e := Items.WhereEq("supplier", r.Supplier).WhereIn("model", models).WhereRaw("brand<>?", brand).Exists(tx)
				if e != nil {
					return e
				}
				if conflict {
					return errors.New("Modello associato a un altro marchio")
				}
				if _, e = Items.Upsert(tx, rows, []string{"supplier", "model"}, []string{"name", "data", "problem", "run_id", "missing", "updated_at"}); e != nil {
					return e
				}
			}
		}
		return r.progress(tx, "completed", total, total, fmt.Sprintf("%s · %d marchi · %d modelli · %d varianti", title, len(brands), total, variants)+note)
	})
}

func SaveWorkbook(ctx context.Context, id int64, data []byte) error {
	return saveFile(ctx, id, "innova.xlsx", data)
}
