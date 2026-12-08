package koalaimport

import (
	"context"
	"database/sql"
	"errors"
	"slices"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/models"
	"app/support/catalogimport"
)

var importedProducts = db.Table("catalog_products")
var importedVariants = db.Table("catalog_variants")
var importedGallery = db.Table("catalog_product_images")

func (claim mediaClaim) missingImages(ctx context.Context) (catalogimport.SourceImages, error) {
	paths := claim.work.Paths.V
	ctx = db.Writer(ctx)
	if claim.job.Kind == catalogimport.Brands {
		brand, err := brands.Find[brandResult](ctx, *claim.item.BrandID)
		if errors.Is(err, sql.ErrNoRows) || brand.hasLogo() {
			return catalogimport.SourceImages{}, nil
		}
		return paths, err
	}
	if claim.item.ProductID == nil {
		return catalogimport.SourceImages{}, nil
	}
	product, err := importedProducts.Find[models.CatalogProduct](ctx, *claim.item.ProductID)
	if errors.Is(err, sql.ErrNoRows) {
		return catalogimport.SourceImages{}, nil
	}
	if err != nil {
		return catalogimport.SourceImages{}, err
	}
	if product.BrandID == nil || *product.BrandID != claim.request.TargetBrandID {
		return catalogimport.SourceImages{}, nil
	}
	if product.MediaID != nil || product.ImageKey != nil {
		paths.Main = ""
	}
	if len(paths.Gallery) > 0 {
		hasGallery, err := importedGallery.WhereEq("product_id", product.ID).Exists(ctx)
		if err != nil {
			return catalogimport.SourceImages{}, err
		}
		if hasGallery {
			paths.Gallery = nil
			paths.TruncatedGallery = false
		}
	}
	if len(paths.VariantSKUs) > 0 {
		missing, err := importedVariants.WhereEq("product_id", product.ID).WhereIn("sku", paths.VariantSKUs).
			WhereNull("media_id").WhereNull("image_key").Pluck[string](ctx, "sku")
		if err != nil {
			return catalogimport.SourceImages{}, err
		}
		available := make(map[string]bool, len(missing))
		for _, sku := range missing {
			available[sku] = true
		}
		paths.Variants = slices.Clone(paths.Variants)
		for i, path := range paths.Variants {
			if i >= len(paths.VariantSKUs) || !available[paths.VariantSKUs[i]] || path == "" {
				paths.Variants[i] = ""
			}
		}
	}
	return paths, nil
}

func (claim mediaClaim) attach(ctx context.Context, paths catalogimport.SourceImages, images map[string]int64) (int, error) {
	if len(images) == 0 {
		return 0, nil
	}
	if claim.job.Kind == catalogimport.Brands {
		id := images[paths.Main]
		if id == 0 {
			return 0, nil
		}
		count, err := brands.WhereEq("id", *claim.item.BrandID).WhereNull("logo_media_id").WhereNull("logo_key").
			Update(ctx, db.Values{"logo_media_id": id})
		return int(count), err
	}
	product, err := importedProducts.LockForUpdate().Find[models.CatalogProduct](ctx, *claim.item.ProductID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (product.BrandID == nil || *product.BrandID != claim.request.TargetBrandID)) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	count := 0
	changes := db.Values{}
	if id := images[paths.Main]; id != 0 && product.MediaID == nil && product.ImageKey == nil {
		changes["media_id"] = id
		product.MediaID = &id
		count++
	}
	if len(paths.Gallery) > 0 {
		gallery, err := attachGallery(ctx, product, paths.Gallery, images)
		if err != nil {
			return 0, err
		}
		count += gallery
	}
	if count > 0 {
		changes["revision"], changes["updated_at"] = db.Raw("revision + 1"), date.Now(ctx)
		if _, err := importedProducts.WhereEq("id", product.ID).Update(ctx, changes); err != nil {
			return 0, err
		}
	}
	for i, sku := range paths.VariantSKUs {
		if i >= len(paths.Variants) || images[paths.Variants[i]] == 0 {
			continue
		}
		updated, err := importedVariants.WhereEq("product_id", product.ID).WhereEq("sku", sku).
			WhereNull("media_id").WhereNull("image_key").Update(ctx, db.Values{"media_id": images[paths.Variants[i]],
			"revision": db.Raw("revision + 1"), "updated_at": date.Now(ctx)})
		if err != nil {
			return 0, err
		}
		count += int(updated)
	}
	return count, nil
}

func attachGallery(ctx context.Context, product models.CatalogProduct, paths []string, images map[string]int64) (int, error) {
	hasGallery, err := importedGallery.WhereEq("product_id", product.ID).Exists(ctx)
	if err != nil || hasGallery {
		return 0, err
	}
	seen := map[int64]bool{0: true}
	if product.MediaID != nil {
		seen[*product.MediaID] = true
	}
	rows := make([]db.Values, 0, len(paths))
	for _, path := range paths {
		id := images[path]
		if !seen[id] {
			rows = append(rows, db.Values{"product_id": product.ID, "media_id": id, "position": len(rows) + 1})
			seen[id] = true
		}
	}
	if len(rows) > 0 {
		err = importedGallery.Insert(ctx, rows...)
	}
	return len(rows), err
}
