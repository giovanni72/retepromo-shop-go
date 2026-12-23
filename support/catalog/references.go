package catalog

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/validation"
	"go.laravel.com/web"
)

type ReferenceText struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (text ReferenceText) Valid() bool {
	return ValidText(text.Name, 120, true, false) && ValidText(text.Description, 4000, false, true)
}

func (text ReferenceText) Validate(ctx context.Context, prefix string) error {
	var invalid validation.Errors
	CheckText(ctx, &invalid, prefix+"name", text.Name, 120, true, false)
	CheckText(ctx, &invalid, prefix+"description", text.Description, 4000, false, true)
	if len(invalid) > 0 {
		return &web.InputError{Fields: invalid}
	}
	return nil
}

func LockCategoryTree(ctx context.Context) error {
	_, err := db.Exec(ctx, "LOCK TABLE catalog_categories IN SHARE ROW EXCLUSIVE MODE")
	return err
}

func SaveReferenceEnglish(ctx context.Context, table string, id int64, text *ReferenceText) error {
	translations := db.Table(table + "_translations")
	if text == nil || (text.Name == "" && text.Description == "") {
		_, err := translations.WhereEq("entity_id", id).WhereEq("locale", "en").Delete(ctx)
		return err
	}
	if err := text.Validate(ctx, "english."); err != nil {
		return err
	}
	_, err := translations.Upsert(ctx, []db.Values{{"entity_id": id, "locale": "en", "name": text.Name,
		"description": text.Description}}, []string{"entity_id", "locale"}, []string{"name", "description"})
	return err
}
