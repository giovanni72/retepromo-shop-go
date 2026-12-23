package media

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"
)

type ImageChoice struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func ImageChoices(ctx context.Context, term string) ([]ImageChoice, error) {
	query, err := SearchImages(ctx, term)
	if err != nil {
		return nil, err
	}
	return query.Select("id", "name").OrderByDesc("id").Limit(24).Get[ImageChoice](ctx)
}

func SearchImages(ctx context.Context, term string) (*db.Query, error) {
	term = strings.TrimSpace(term)
	if len([]rune(term)) > 120 || strings.ContainsRune(term, 0) {
		var invalid validation.Errors
		invalid.Add("image_key", lang.Get(ctx, "Enter a valid file name."))
		return nil, &web.InputError{Fields: invalid}
	}
	query := Images.WhereNull("trashed_at").WhereEq("purging", false)
	if term != "" {
		query = query.WhereRaw("strpos(lower(name), lower(?)) > 0", term)
	}
	return query, nil
}
