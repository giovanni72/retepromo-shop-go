package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/validation"
)

const OptionValuesPerPage = 50

type OptionValueFilter struct {
	Search string `json:"q"`
	Page   int    `json:"page"`
}

func (filter *OptionValueFilter) Valid() bool {
	filter.Search = strings.TrimSpace(filter.Search)
	var invalid validation.Errors
	CheckText(&invalid, "q", filter.Search, 80, false, false)
	return len(invalid) == 0
}

func CheckOptionPosition(invalid *validation.Errors, field string, order int) {
	if order < 0 || order > 9999 {
		invalid.Add(field, "Inserisci una posizione da 0 a 9999.")
	}
}

const optionValueSearch = "(? = '' OR strpos(lower(name), lower(?)) > 0 OR strpos(lower(name_en), lower(?)) > 0)"

func OptionValues(option int64, search string) *db.Query {
	return db.Table("catalog_option_values").WhereEq("option_id", option).
		WhereRaw(optionValueSearch, search, search, search).
		OrderBy("sort_order").OrderByRaw("lower(name)").OrderBy("id")
}

func OptionValuePage(ctx context.Context, option, id int64, search string) (int, error) {
	const rank = `SELECT value_page FROM (
		SELECT id, 1 + (row_number() OVER (ORDER BY sort_order, lower(name), id) - 1) / ? AS value_page
		FROM catalog_option_values WHERE option_id = ? AND ` + optionValueSearch + `
	) AS ranked WHERE id = ?`
	page, err := db.SelectOne[int](ctx, rank, OptionValuesPerPage, option, search, search, search, id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return page, err
}

func OptionEditURL(option int64, search string, page int) string {
	path := fmt.Sprintf("/admin/catalog/options/%d", option)
	params := url.Values{}
	if search != "" {
		params.Set("q", search)
	}
	if page > 1 {
		params.Set("page", strconv.Itoa(page))
	}
	if len(params) > 0 {
		return path + "?" + params.Encode()
	}
	return path
}
