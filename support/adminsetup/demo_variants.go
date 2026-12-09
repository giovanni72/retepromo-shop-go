package adminsetup

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/support/catalog"
	"app/support/media"
)

func installDemoVariants(ctx context.Context, product int64, photos map[string]int64) error {
	color, colors, err := addDemoOption(ctx, "Colore", []string{"Rosso", "Blu", "Salvia"})
	if err != nil {
		return err
	}
	now := date.Now(ctx)
	for name, hex := range map[string]string{"Rosso": "#b91c1c", "Blu": "#1e3a8a", "Salvia": "#9caf88"} {
		if err := db.Table("catalog_brand_colors").Insert(ctx, db.Values{
			"value_id": colors[name], "hex_codes": db.NewJSON([]string{hex}), "created_at": now, "updated_at": now,
		}); err != nil {
			return err
		}
	}
	size, sizes, err := addDemoOption(ctx, "Taglia", []string{"S", "M", "L"})
	if err != nil {
		return err
	}
	if err := catalog.SaveProductOptions(ctx, product, []int64{color, size}); err != nil {
		return err
	}
	red, blue := photos["shirt-red"], photos["shirt-blue"]
	gallery := []string{"red", "blue"}
	if err := catalog.SaveProductContent(ctx, product, nil, &gallery, map[string]media.Reference{
		"gallery.0": {MediaID: &red},
		"gallery.1": {MediaID: &blue},
	}); err != nil {
		return err
	}
	variants := []struct {
		sku, color, size, photo string
		price                   int64
		stock                   int
		active                  bool
	}{
		{"DEMO-SHIRT-RED-S", "Rosso", "S", "shirt-red", 2490, 8, true},
		{"DEMO-SHIRT-BLUE-M", "Blu", "M", "shirt-blue", 2690, 6, true},
		{"DEMO-SHIRT-SAGE-L", "Salvia", "L", "shirt-sage", 2690, 0, true},
		{"DEMO-SHIRT-RED-L", "Rosso", "L", "shirt-red", 2690, 3, false},
	}
	for _, variant := range variants {
		values := []int64{colors[variant.color], sizes[variant.size]}
		id, err := db.Table("catalog_variants").InsertGetID(ctx, db.Values{
			"product_id": product, "value_ids": db.NewJSON(values), "sku": variant.sku, "price_cents": variant.price,
			"stock": variant.stock, "active": variant.active, "media_id": photos[variant.photo], "created_at": now, "updated_at": now,
		})
		if err != nil {
			return err
		}
		if err := catalog.SaveVariantValues(ctx, id, values); err != nil {
			return err
		}
	}
	return nil
}

func addDemoOption(ctx context.Context, name string, labels []string) (int64, map[string]int64, error) {
	option, err := db.Table("catalog_options").InsertGetID(ctx, db.Values{"name": name, "kind": catalog.OptionKind(name)})
	if err != nil {
		return 0, nil, err
	}
	values := make(map[string]int64, len(labels))
	for index, label := range labels {
		id, err := db.Table("catalog_option_values").InsertGetID(ctx, db.Values{"option_id": option, "name": label, "sort_order": index})
		if err != nil {
			return 0, nil, err
		}
		values[label] = id
	}
	return option, values, nil
}
