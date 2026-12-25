package adminsetup

import (
	"bytes"
	"context"
	"crypto/rand"
	"embed"
	"errors"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/models"
	"app/support/catalog"
	"app/support/media"
)

//go:embed demo/*.png
var demoImages embed.FS

var ErrDemoCatalog = errors.New("il catalogo dimostrativo richiede che prodotti, categorie, marchi e opzioni siano vuoti")

type demoMedia []media.File

func DemoAvailable(ctx context.Context) (bool, error) {
	for _, table := range []string{"catalog_products", "catalog_categories", "catalog_brands", "catalog_options"} {
		exists, err := db.Table(table).Exists(db.Writer(ctx))
		if err != nil || exists {
			return false, err
		}
	}
	return true, nil
}

func installDemo(ctx context.Context, assets *demoMedia) error {
	empty, err := DemoAvailable(ctx)
	if err != nil {
		return err
	}
	if !empty {
		return ErrDemoCatalog
	}
	taxClasses, err := db.Table("catalog_tax_classes").Select("id", "name", "active").WhereEq("active", true).
		WhereIn("name", []string{"IVA 22% · IT", "IVA 10% · IT", "IVA 0% · IT"}).Get[catalog.Choice](ctx)
	if err != nil {
		return err
	}
	taxes := make(map[string]int64, len(taxClasses))
	for _, class := range taxClasses {
		taxes[class.Name] = class.ID
	}
	if len(taxes) != 3 {
		return errors.New("classi IVA predefinite mancanti per il catalogo dimostrativo")
	}
	categories, err := installDemoCategories(ctx)
	if err != nil {
		return err
	}
	brands, err := installDemoBrands(ctx)
	if err != nil {
		return err
	}
	photos, err := assets.register(ctx)
	if err != nil {
		return err
	}
	for _, product := range demoProducts {
		now := date.Now(ctx)
		row := db.Values{
			"name": product.name, "model": product.model, "slug": product.slug, "description": product.description,
			"price_cents": product.price, "stock": product.stock, "status": product.status,
			"tax_class_id": taxes[product.tax],
			"created_at":   now, "updated_at": now,
		}
		if product.brand != "" {
			row["brand_id"] = brands[product.brand]
		}
		if product.image != "" {
			row["media_id"] = photos[product.image]
		}
		id, err := db.Table("catalog_products").InsertGetID(ctx, row)
		if err != nil {
			return err
		}
		if err := catalog.ReplaceCategoryIDs(ctx, id, []int64{categories[product.category]}); err != nil {
			return err
		}
		if err := catalog.SaveProductContent(ctx, id, &catalog.Translation{Name: product.english}, nil, nil); err != nil {
			return err
		}
		switch product.model {
		case "DEMO-SHIRT":
			if err := installDemoVariants(ctx, id, photos); err != nil {
				return err
			}
		case "DEMO-EMPTY":
			optionID, err := db.Table("catalog_options").WhereEq("name", "Taglia").Value[int64](ctx, "id")
			if err != nil {
				return err
			}
			if err := catalog.SaveProductOptions(ctx, id, []int64{optionID}); err != nil {
				return err
			}
		}
	}
	return nil
}

type demoProduct struct {
	name, english, model, slug, description, status string
	category, brand, tax, image                     string
	price                                           int64
	stock                                           int
}

var demoProducts = []demoProduct{
	{
		name: "Tazza Atelier", english: "Atelier mug", model: "DEMO-MUG", slug: "demo-tazza-atelier",
		description: "Tazza illustrata per provare immagini, prezzi e disponibilità.", status: models.CatalogPublished,
		category: "accessories", brand: "atelier", tax: "IVA 22% · IT", image: "mug", price: 1490, stock: 24,
	},
	{
		name: "Borsa in tela", english: "Canvas tote", model: "DEMO-TOTE", slug: "demo-borsa-tela",
		description: "Borsa illustrata con scorte disponibili.", status: models.CatalogPublished,
		category: "accessories", brand: "atelier", tax: "IVA 22% · IT", image: "tote", price: 1990, stock: 12,
	},
	{
		name: "Quaderno esaurito", english: "Out-of-stock notebook", model: "DEMO-NOTEBOOK", slug: "demo-quaderno-esaurito",
		description: "Prodotto pubblicato e consultabile con disponibilità esaurita.", status: models.CatalogPublished,
		category: "stationery", brand: "paper", tax: "IVA 10% · IT", image: "notebook", price: 850,
	},
	{
		name: "T-shirt Atelier", english: "Atelier T-shirt", model: "DEMO-SHIRT", slug: "demo-tshirt-atelier",
		description: "Scegli colore e taglia per provare prezzi, disponibilità e immagini delle varianti.", status: models.CatalogPublished,
		category: "clothing", brand: "atelier", tax: "IVA 22% · IT", image: "shirt-sage", price: 2490,
	},
	{
		name: "Prodotto in bozza", english: "Draft item", model: "DEMO-DRAFT", slug: "demo-prodotto-bozza",
		description: "Bozza consultabile dal pannello.", status: models.CatalogDraft,
		category: "accessories", tax: "IVA 0% · IT", price: 1200, stock: 5,
	},
	{
		name: "Categoria disattivata", english: "Inactive category item", model: "DEMO-HIDDEN", slug: "demo-categoria-disattivata",
		description: "Prodotto di esempio assegnato a una categoria inattiva.", status: models.CatalogPublished,
		category: "archive", tax: "IVA 22% · IT", price: 1000, stock: 8,
	},
	{
		name: "Varianti da completare", english: "Incomplete variants", model: "DEMO-EMPTY", slug: "demo-varianti-da-completare",
		description: "Prodotto con un’opzione e senza varianti attive.", status: models.CatalogPublished,
		category: "clothing", tax: "IVA 22% · IT", price: 1500,
	},
	{
		name: "Articolo senza foto", english: "Item without a photo", model: "DEMO-NO-PHOTO", slug: "demo-articolo-senza-foto",
		description: "Prodotto di esempio senza immagine.", status: models.CatalogPublished,
		category: "stationery", tax: "IVA 0% · IT", price: 400, stock: 3,
	},
}

func installDemoCategories(ctx context.Context) (map[string]int64, error) {
	categories := []struct{ key, name, english, slug, parent string }{
		{"clothing", "Abbigliamento", "Clothing", "demo-abbigliamento", ""},
		{"accessories", "Accessori", "Accessories", "demo-accessori", ""},
		{"stationery", "Cancelleria", "Stationery", "demo-cancelleria", "accessories"},
		{"archive", "Archivio inattivo", "Inactive archive", "demo-archivio", ""},
	}
	ids := make(map[string]int64, len(categories))
	for _, category := range categories {
		values := db.Values{"name": category.name, "slug": category.slug, "active": category.key != "archive"}
		if category.parent != "" {
			values["parent_id"] = ids[category.parent]
		}
		id, err := db.Table("catalog_categories").InsertGetID(ctx, values)
		if err != nil {
			return nil, err
		}
		if err := catalog.SaveReferenceEnglish(ctx, "catalog_categories", id, &catalog.ReferenceText{Name: category.english}); err != nil {
			return nil, err
		}
		ids[category.key] = id
	}
	return ids, nil
}

func installDemoBrands(ctx context.Context) (map[string]int64, error) {
	brands := []struct{ key, name, english, slug string }{
		{"atelier", "Atelier Demo", "Atelier Demo", "demo-atelier"},
		{"paper", "Carta e forme Demo", "Paper and shapes Demo", "demo-carta-e-forme"},
	}
	ids := make(map[string]int64, len(brands))
	for _, brand := range brands {
		id, err := db.Table("catalog_brands").InsertGetID(ctx, db.Values{"name": brand.name, "slug": brand.slug})
		if err != nil {
			return nil, err
		}
		if err := catalog.SaveReferenceEnglish(ctx, "catalog_brands", id, &catalog.ReferenceText{Name: brand.english}); err != nil {
			return nil, err
		}
		ids[brand.key] = id
	}
	return ids, nil
}

func (assets *demoMedia) register(ctx context.Context) (map[string]int64, error) {
	folder, err := media.Folders.InsertGetID(ctx, db.Values{"name": "Catalogo dimostrativo", "parent_id": media.RootFolder})
	if err != nil {
		return nil, err
	}
	photos := make(map[string]int64)
	for _, key := range []string{"mug", "tote", "notebook", "shirt-red", "shirt-blue", "shirt-sage"} {
		name := key + ".png"
		raw, err := demoImages.ReadFile("demo/" + name)
		if err != nil {
			return nil, err
		}
		file, copies, err := media.InspectImage(ctx, bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			return nil, err
		}
		file.FolderID, file.Name, file.StorageKey, file.CreatedAt = folder, name, rand.Text(), date.Now(ctx)
		*assets = append(*assets, file)
		if err := file.Register(ctx, bytes.NewReader(raw), copies); err != nil {
			return nil, err
		}
		photos[key] = file.ID
	}
	return photos, nil
}

func (assets demoMedia) removeUnregistered(ctx context.Context) error {
	var cleanup error
	for _, file := range assets {
		cleanup = errors.Join(cleanup, file.RemoveUnregistered(ctx))
	}
	return cleanup
}
