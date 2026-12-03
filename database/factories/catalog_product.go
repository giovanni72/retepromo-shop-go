package factories

import (
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/models"
)

var CatalogProduct = factory.New(func(fake *factory.Faker) models.CatalogProduct {
	return models.CatalogProduct{
		Name: fake.Words(3), Model: strings.ToUpper(fake.Unique().Alphanumeric(12)), Slug: fake.Unique().Slug(),
		PriceCents: 500, Stock: 10, ManageStock: true, Status: models.CatalogDraft, MinimumQuantity: 1, Packs: 1,
	}
})

// CatalogVariant needs the owning product and its option values supplied as fixture state.
var CatalogVariant = factory.New(func(fake *factory.Faker) models.CatalogVariant {
	return models.CatalogVariant{
		SKU: strings.ToUpper(fake.Unique().Alphanumeric(12)), PriceCents: 500, Active: true,
		ValueIDs: db.NewJSON([]int64{}),
	}
})
