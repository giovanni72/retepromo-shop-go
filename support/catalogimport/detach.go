package catalogimport

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"path"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/internal/sharedcatalog"
	"app/models"
	"app/support/catalog"
	"app/support/media"
	"app/support/storecontent"
)

// EditLink restores a field or transfers ownership of a selected draft.
func EditLink(ctx context.Context, supplier string, version, original, productID, productVersion int64, field string) error {
	c := sharedcatalog.Reader(ctx)
	if c == nil || productID < 1 {
		return catalog.Invalid("supplier", "Collegamento non disponibile.")
	}
	var created []media.File
	err := db.Transaction(ctx, func(ctx context.Context) error {
		q := suppliers.WhereEq("supplier", supplier)
		s, err := q.LockForUpdate().First[Supplier](ctx)
		if err != nil {
			return err
		}
		ref := offers.WhereEq("supplier", supplier).WhereEq("original_id", original).WhereEq("product_id", productID)
		link, err := ref.First[Offer](ctx)
		if err != nil {
			return err
		}
		p, err := catalog.ProductForUpdate(ctx, productID)
		if err != nil {
			return err
		}
		if s.Version != version || p.Revision != productVersion {
			return catalog.Invalid("supplier", "La scheda è cambiata. Ricarica il catalogo.")
		}
		values := db.Values{"revision": p.Revision + 1, "updated_at": date.Now(ctx)}
		switch field {
		case "name":
			values["name"] = link.InheritedName
		case "description":
			values["description"] = ""
			values["description_rich"] = false
		case "seo_title", "seo_description":
			values[field] = ""
		case "category_id":
			values[field] = link.InheritedCategory
		case "brand_id":
			values[field] = link.InheritedBrand
		case "image":
			values["media_id"] = nil
			values["image_key"] = nil
		case "detach":
			batch, err := c.Batch(ctx, link.Revision, []int64{original})
			if err != nil {
				return err
			}
			item, ok := batch[original]
			if !ok {
				return errors.New("scheda sorgente mancante")
			}
			if err := transfer(ctx, c, link, p, item, values, &created); err != nil {
				return err
			}
			if _, err = ref.Delete(ctx); err != nil {
				return err
			}
			if err = offers.Insert(ctx, db.Values{"supplier": supplier, "original_id": original, "enabled": false, "revision": link.Revision}); err != nil {
				return err
			}
		default:
			return catalog.Invalid("supplier", "Campo non ripristinabile.")
		}
		if _, err = products.WhereEq("id", productID).Update(ctx, values); err != nil {
			return err
		}
		_, err = q.Update(ctx, db.Values{"version": version + 1})
		return err
	})
	if err != nil {
		for _, file := range created {
			err = errors.Join(err, file.RemoveUnregistered(context.WithoutCancel(ctx)))
		}
	}
	return err
}

func transfer(ctx context.Context, c *sharedcatalog.Catalog, link Offer, p models.CatalogProduct, item sharedcatalog.Item, values db.Values, created *[]media.File) error {
	item.HidePictures(link.Hidden.V)
	values["manage_stock"] = true
	values["status"] = models.CatalogDraft
	code := rand.Text()[:10]
	values["model"] = "LOCAL-" + strings.ToUpper(code)
	if p.Slug == strings.ToLower(p.Model) {
		values["slug"] = "local-" + strings.ToLower(code)
	}
	if item.Editorial != nil {
		if p.SEOTitle == "" {
			values["seo_title"] = item.Editorial.SEOTitle
		}
		if p.SEODescription == "" {
			values["seo_description"] = item.Editorial.SEODescription
		}
	}
	if p.Description == "" {
		text := item.Product.Italian.Description
		if text == "" {
			text = item.Product.English.Description
		}
		clean, err := storecontent.SanitizeHTML(text)
		if err != nil {
			return err
		}
		values["description"] = clean
		values["description_rich"] = true
	}
	english := item.Product.English
	if english.Name != "" || english.Description != "" {
		clean, err := storecontent.SanitizeHTML(english.Description)
		if err != nil {
			return err
		}
		if _, err = db.Table("catalog_products_translations").InsertOrIgnore(ctx, db.Values{"entity_id": p.ID, "locale": "en", "name": english.Name, "description": clean, "description_rich": true}); err != nil {
			return err
		}
	}
	copied := map[string]int64{}
	acquire := func(name string) (int64, error) {
		a := item.Assets[name]
		if id := copied[a.Digest]; id != 0 {
			return id, nil
		}
		data, _, err := c.Image(ctx, link.Revision, link.OriginalID, a.Digest)
		if err != nil {
			return 0, err
		}
		f, thumbs, err := media.InspectImage(ctx, bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return 0, err
		}
		f.Name = fmt.Sprintf("local-%s-%d%s", code, len(copied)+1, path.Ext(name))
		f.FolderID = media.RootFolder
		f.StorageKey = rand.Text()
		f.CreatedAt = date.Now(ctx)
		*created = append(*created, f)
		if err = f.Register(ctx, bytes.NewReader(data), thumbs); err != nil {
			return 0, err
		}
		copied[a.Digest] = f.ID
		return f.ID, nil
	}
	if p.MediaID == nil && p.ImageKey == nil && item.Product.Image != "" {
		id, err := acquire(item.Product.Image)
		if err != nil {
			return err
		}
		values["media_id"] = id
	}
	gallery := db.Table("catalog_product_images")
	hasGallery, err := gallery.WhereEq("product_id", p.ID).Exists(ctx)
	if err != nil {
		return err
	}
	if !hasGallery {
		for i, name := range item.Product.Gallery {
			id, err := acquire(name)
			if err != nil {
				return err
			}
			if err = gallery.Insert(ctx, db.Values{"product_id": p.ID, "position": i + 1, "media_id": id}); err != nil {
				return err
			}
		}
	}
	for _, v := range item.Product.Variants {
		q := variants.WhereIn("id", links.WhereEq("product_id", p.ID).WhereEq("original_id", v.ID).Select("variant_id"))
		update := db.Values{"sku": fmt.Sprintf("LOCAL-%s-%d", strings.ToUpper(code), v.ID)}
		if v.Image != "" {
			id, err := acquire(v.Image)
			if err != nil {
				return err
			}
			if _, err = q.WhereNull("media_id").WhereNull("image_key").Update(ctx, db.Values{"media_id": id}); err != nil {
				return err
			}
		}
		if _, err = q.Update(ctx, update); err != nil {
			return err
		}
	}
	return nil
}
