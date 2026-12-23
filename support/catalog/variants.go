package catalog

import (
	"context"
	"slices"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/support/media"
)

func CheckVariantValues(ctx context.Context, optionIDs, valueIDs []int64) error {
	if len(optionIDs) == 0 || len(optionIDs) != len(valueIDs) {
		return Invalid("value_ids", lang.Get(ctx, "Choose a value for each product option."))
	}
	const invalidValue = "The combination contains a value that does not belong to one of the options."
	owners := make(map[int64]int64, len(valueIDs))
	for i, id := range valueIDs {
		if _, seen := owners[id]; id <= 0 || seen || optionIDs[i] <= 0 {
			return Invalid("value_ids", lang.Get(ctx, invalidValue))
		}
		owners[id] = optionIDs[i]
	}
	values, err := db.Table("catalog_option_values").WhereIn("id", valueIDs).SharedLock().Get[OptionValue](ctx)
	if err != nil {
		return err
	}
	if len(values) != len(owners) {
		return Invalid("value_ids", lang.Get(ctx, invalidValue))
	}
	for _, value := range values {
		if owners[value.ID] != value.OptionID {
			return Invalid("value_ids", lang.Get(ctx, invalidValue))
		}
	}
	return nil
}

func SaveVariantValues(ctx context.Context, variantID int64, valueIDs []int64) error {
	pivot := db.Table("catalog_variant_values")
	if _, err := pivot.WhereEq("variant_id", variantID).Delete(ctx); err != nil {
		return err
	}
	rows := make([]db.Values, len(valueIDs))
	for i, valueID := range valueIDs {
		rows[i] = db.Values{"variant_id": variantID, "value_id": valueID}
	}
	return pivot.Insert(ctx, rows...)
}

type VariantFields struct {
	SpecialPrice validation.Sometimes[*string] `json:"special_price"`
	SKU          string                        `json:"sku" transform:"uppercase"`
	Price        string                        `json:"price"`
	ImageKey     validation.Sometimes[*string] `json:"image_key"`
	ValueIDs     []int64                       `json:"value_ids"`
	Revision     *int64                        `json:"revision"`
}

// SaveVariant runs inside the caller's transaction with the parent product locked.
func (form *VariantFields) SaveVariant(ctx context.Context, productID, variantID int64, optionIDs []int64, manageStock bool, quantity int, active, canReadMedia bool) error {
	variants := db.Table("catalog_variants")
	owned := variants.WhereEq("product_id", productID)
	var existing models.CatalogVariant
	var err error
	if variantID != 0 {
		existing, err = owned.LockForUpdate().Find[models.CatalogVariant](ctx, variantID)
		if err != nil {
			return err
		}
		if form.Revision == nil || *form.Revision != existing.Revision {
			return Invalid("revision", lang.Get(ctx, "The variant changed. Reload the page before trying again."))
		}
	}
	stock := existing.Stock
	if manageStock {
		stock = quantity
	}
	price, err := form.validated(ctx, optionIDs, stock)
	if err != nil {
		return err
	}
	image := media.Reference{ImageKey: existing.ImageKey, MediaID: existing.MediaID}
	if form.ImageKey.Present {
		var valid bool
		image, valid = media.ParseReference(form.ImageKey.Value, ValidImage)
		if !valid {
			return Invalid("image_key", lang.Get(ctx, "Choose a valid image from the library."))
		}
	}
	if image.MediaID != nil && (existing.MediaID == nil || *image.MediaID != *existing.MediaID) && !canReadMedia {
		return auth.Allow(false)
	}
	if err := media.CheckReferences(ctx, map[string]media.Reference{"image_key": image}); err != nil {
		return err
	}
	values := db.Values{
		"sku": form.SKU, "price_cents": price, "stock": stock, "active": active,
		"image_key": image.ImageKey, "media_id": image.MediaID, "value_ids": db.NewJSON(form.ValueIDs), "updated_at": date.Now(ctx),
	}
	if form.SpecialPrice.Present {
		values["special_cents"] = nil
		if raw := form.SpecialPrice.Value; raw != nil && *raw != "" {
			n, valid := PriceCents(*raw)
			if !valid || n <= 0 || n >= price {
				return Invalid("special_price", lang.Get(ctx, "Enter a positive special price lower than the regular price."))
			}
			values["special_cents"] = n
		}
	}
	if variantID == 0 {
		values["product_id"] = productID
		values["created_at"] = values["updated_at"]
		variantID, err = variants.InsertGetID(ctx, values)
	} else {
		values["revision"] = existing.Revision + 1
		if stock != existing.Stock {
			values["stock_revision"] = existing.StockRevision + 1
		}
		_, err = owned.WhereEq("id", variantID).Update(ctx, values)
	}
	switch Constraint(err) {
	case "catalog_variants_sku_unique":
		err = Invalid("sku", lang.Get(ctx, "This SKU is already assigned to a variant."))
	case "catalog_variants_unique_values":
		err = Invalid("value_ids", lang.Get(ctx, "This combination of options already exists."))
	}
	if err != nil {
		return err
	}
	if slices.Equal(existing.ValueIDs.V, form.ValueIDs) {
		return nil
	}
	return SaveVariantValues(ctx, variantID, form.ValueIDs)
}

func (f *VariantFields) validated(ctx context.Context, optionIDs []int64, stock int) (int64, error) {
	var invalid validation.Errors
	if !ValidCode(f.SKU) {
		invalid.Add("sku", lang.Get(ctx, "Enter a valid SKU of up to 64 characters."))
	}
	price, valid := PriceCents(f.Price)
	if !valid {
		invalid.Add("price", lang.Get(ctx, "Enter a price of 0 or more with up to two decimals."))
	}
	if stock < 0 || stock > MaxQuantity {
		invalid.Add("stock", lang.Get(ctx, "Enter a stock quantity from 0 to 999999."))
	}
	if len(optionIDs) == 0 || len(optionIDs) != len(f.ValueIDs) {
		invalid.Add("value_ids", lang.Get(ctx, "Choose a value for each product option."))
	}
	if len(invalid) != 0 {
		return 0, &web.InputError{Fields: invalid}
	}
	if err := CheckVariantValues(ctx, optionIDs, f.ValueIDs); err != nil {
		return 0, err
	}
	return price, nil
}
