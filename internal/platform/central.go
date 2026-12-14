package platform

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"app/internal/sharedcatalog"
)

type catalogRequest struct {
	View                string
	Filters             sharedcatalog.Filters
	ProductID, Revision int64
	Digest              string
	Edit                *sharedcatalog.Correction
}

type catalogView struct {
	Directory      []sharedcatalog.BrandLink
	Tree           []sharedcatalog.Term
	Preview        *sharedcatalog.Preview
	Feeds          []string
	Imports        []sharedcatalog.ImportRequest
	Vocabulary     map[string][]string
	Filters        sharedcatalog.Filters
	Publications   []sharedcatalog.Publication
	Brands         []sharedcatalog.Choice
	Categories     []string
	Products       []centralProduct
	Unavailable    []string
	Revision       int64
	Total          int
	More, Editable bool
}

type centralProduct struct {
	Status                                                        string
	ID                                                            int64
	Model, Name, Brand, Category, Currency, Cost, List, Thumbnail string
	Modified                                                      string
	Stock, VariantCount                                           int
	Shops                                                         []association
	Detail                                                        *sharedcatalog.Item
}
type association struct {
	Domain, State, Status string
	Revision              int64
}

func (op operator) central(ctx context.Context, a action) (report, error) {
	r := op.registry
	q := a.Catalog
	if r.catalog == nil {
		return report{Message: "Catalogo centrale non configurato.", Failed: true}, nil
	}
	if q.Digest != "" {
		if !identity.MatchString(q.Digest) || q.Revision <= 0 || q.ProductID <= 0 {
			return report{}, errors.New("immagine non valida")
		}
		data, mime, err := r.catalog.Image(ctx, q.Revision, q.ProductID, q.Digest)
		if err != nil || len(data) > 12<<20 {
			return report{}, errors.New("immagine non disponibile")
		}
		return report{Image: data, MIME: mime}, nil
	}
	if q.Edit != nil {
		if r.editor == nil || !actionID.MatchString(a.ID) {
			return report{Failed: true}, nil
		}
		if q.Edit.Import {
			if q.Edit.Selection == nil || !slices.Contains(r.feeds, q.Edit.Supplier) || r.editor.EnqueueImport(ctx, q.Edit.Supplier, a.Actor, a.ID, *q.Edit.Selection) != nil {
				return report{Failed: true}, nil
			}
			return report{Message: "Importazione in coda"}, nil
		}
		rev, err := r.editor.Correct(ctx, *q.Edit, a.Actor, a.ID)
		if err != nil {
			return report{Failed: true}, nil
		}
		return report{Message: fmt.Sprintf("Revisione %d pubblicata. I negozi la riceveranno alla sincronizzazione.", rev)}, nil
	}
	view := &catalogView{Filters: q.Filters, Editable: r.editor != nil, Products: []centralProduct{}, Unavailable: []string{}}
	var err error
	view.Publications, err = r.catalog.Publications(ctx, q.View == "history")
	if err != nil {
		return report{}, err
	}
	if q.View == "imports" {
		view.Feeds = r.feeds
		if r.editor != nil && len(r.feeds) > 0 {
			if view.Filters.Supplier == "" {
				view.Filters.Supplier = r.feeds[0]
			}
			if !slices.Contains(r.feeds, view.Filters.Supplier) {
				return report{Failed: true}, nil
			}
			view.Imports, err = r.editor.Imports(ctx, view.Filters.Supplier)
			if err == nil {
				view.Preview, err = r.editor.Preview(ctx, view.Filters, q.ProductID)
			}
		}
		return report{Catalog: view}, err
	}
	if q.View == "history" {
		return report{Catalog: view}, nil
	}
	result, err := r.catalog.Browse(ctx, &view.Filters)
	if err != nil {
		return report{}, err
	}
	view.Directory = result.Directory
	view.Revision, view.Brands, view.Categories, view.More = result.Revision, result.Brands, result.Categories, result.More
	if q.View == "categories" {
		view.Tree, err = r.catalog.Terms(ctx, view.Filters.Supplier, "categories", 0)
		if err != nil {
			return report{}, err
		}
		for i := range view.Tree {
			if view.Tree[i].Category == nil {
				return report{}, sharedcatalog.ErrCorrection
			}
			view.Tree[i].Category.Italian.Description = ""
			view.Tree[i].Category.English.Description = ""
		}
	}
	if q.View == "categories" || q.View == "brands" {
		return report{Catalog: view}, nil
	}
	if q.ProductID > 0 || q.View == "new" || q.View == "options" {
		view.Vocabulary, err = r.catalog.Vocabulary(ctx, result.Revision)
		if err != nil {
			return report{}, err
		}
		if q.View == "options" || q.View == "new" {
			return report{Catalog: view}, nil
		}
	}
	view.Total = result.Total
	ids := make([]int64, 0, len(result.Items))
	if q.ProductID > 0 {
		ids = append(ids, q.ProductID)
	} else {
		for _, item := range result.Items {
			ids = append(ids, item.ID)
		}
	}
	if len(ids) == 0 {
		return report{Catalog: view}, nil
	}
	items, err := r.catalog.AdminBatch(ctx, result.Revision, ids)
	if err != nil {
		return report{}, err
	}
	for _, id := range ids {
		item, ok := items[id]
		if !ok {
			continue
		}
		p := item.Product
		name := p.Italian.Name
		if name == "" {
			name = p.English.Name
		}
		asset := item.Assets[p.Image]
		thumb := asset.Thumbnail
		if thumb == "" {
			thumb = asset.Digest
		}
		row := centralProduct{Status: item.Status, Modified: result.Modified[id], ID: id, Name: name, Brand: item.Brand.Name, Model: p.Model, Category: item.Category, Cost: p.Price, List: item.List, Currency: item.Currency, Stock: p.Stock, VariantCount: len(p.Variants), Thumbnail: thumb, Shops: []association{}}
		if len(p.Variants) > 0 {
			row.Stock = 0
			for _, v := range p.Variants {
				if v.Active {
					row.Stock += v.Stock
				}
			}
		}
		if q.ProductID > 0 {
			row.Detail = &item
		}
		view.Products = append(view.Products, row)
	}
	if q.View == "images" && q.ProductID == 0 {
		return report{Catalog: view}, nil
	}
	if err := r.associations(ctx, view, ids); err != nil {
		return report{}, err
	}
	return report{Catalog: view}, nil
}

func (r *Registry) associations(ctx context.Context, view *catalogView, ids []int64) error {
	stores, err := r.stores(ctx)
	if err != nil {
		return err
	}
	scan, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	for _, s := range stores {
		if s.State == "preparing" {
			continue
		}
		found, err := r.associatedOffers(scan, s, view.Filters.Supplier, ids)
		if err != nil {
			view.Unavailable = append(view.Unavailable, s.Domain)
			continue
		}
		for i, p := range view.Products {
			if link, ok := found[p.ID]; ok {
				view.Products[i].Shops = append(p.Shops, link)
			}
		}
	}
	return nil
}

func (r *Registry) associatedOffers(parent context.Context, s Store, supplier string, ids []int64) (map[int64]association, error) {
	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()
	lock, err := r.lease(ctx, s, false)
	if err != nil {
		return nil, err
	}
	defer releaseLease(lock)
	values, err := r.settings(s)
	if err != nil {
		return nil, err
	}
	conn, err := pgx.Connect(ctx, values["DATABASE_URL"])
	if err != nil {
		return nil, err
	}
	defer conn.Close(context.Background())
	rows, err := conn.Query(ctx, `SELECT o.original_id,o.revision,p.status FROM shop_offers o JOIN catalog_products p ON p.id=o.product_id WHERE o.supplier=$1 AND o.original_id=ANY($2::bigint[]) AND o.enabled AND NOT o.retired`, supplier, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[int64]association{}
	for rows.Next() {
		var id int64
		link := association{Domain: s.Domain, State: s.State}
		if s.Expired {
			link.State = "expired"
		}
		if err = rows.Scan(&id, &link.Revision, &link.Status); err != nil {
			return nil, err
		}
		found[id] = link
	}
	return found, rows.Err()
}
