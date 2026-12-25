package catalog

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
)

const (
	MaxQuantity = 999999
	MaxPrice    = 999999999999
)

var (
	likeEscape   = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")
	codePattern  = regexp.MustCompile(`^[A-Z0-9][A-Z0-9._/+\-]{0,63}$`)
	slugPattern  = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	pricePattern = regexp.MustCompile(`^[0-9]{1,10}([.,][0-9]{1,2})?$`)
)

func ValidCode(code string) bool { return codePattern.MatchString(code) }
func ValidSlug(slug string) bool { return len(slug) <= 160 && slugPattern.MatchString(slug) }

// ContainsPattern matches literal text in a LIKE expression with ESCAPE '!'.
func ContainsPattern(text string) string {
	return "%" + likeEscape.Replace(text) + "%"
}

func PriceCents(value string) (int64, bool) {
	if !pricePattern.MatchString(value) {
		return 0, false
	}
	whole, fraction, _ := strings.Cut(strings.Replace(value, ",", ".", 1), ".")
	euros, _ := strconv.ParseInt(whole, 10, 64)
	cents, _ := strconv.ParseInt((fraction + "00")[:2], 10, 64)
	return euros*100 + cents, euros*100+cents <= MaxPrice
}

func ValidImage(value string) bool {
	if value == "" {
		return true
	}
	if len(value) > 2048 || strings.ContainsAny(value, "\\ \t\r\n") || strings.ContainsFunc(value, unicode.IsControl) {
		return false
	}
	u, err := url.Parse(value)
	if err != nil || u.User != nil {
		return false
	}
	if u.Scheme == "" {
		return strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "//") && u.Host == ""
	}
	return (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != ""
}

func CheckText(ctx context.Context, errors *validation.Errors, field, value string, max int, required, multiline bool) {
	if required && value == "" {
		errors.Add(field, lang.Get(ctx, "Fill in this field."))
	} else if utf8.RuneCountInString(value) > max {
		errors.Add(field, fmt.Sprintf(lang.Get(ctx, "Use at most %d characters."), max))
	} else if hasControls(value, multiline) {
		errors.Add(field, lang.Get(ctx, "Remove invalid characters."))
	}
}

// ValidText applies the CheckText limits when no message is needed.
func ValidText(value string, max int, required, multiline bool) bool {
	return !(required && value == "") && utf8.RuneCountInString(value) <= max && !hasControls(value, multiline)
}

func hasControls(value string, multiline bool) bool {
	return strings.ContainsFunc(value, func(r rune) bool {
		return unicode.IsControl(r) && !(multiline && (r == '\n' || r == '\r' || r == '\t'))
	})
}

func Invalid(field, message string) error {
	var invalid validation.Errors
	invalid.Add(field, message)
	return &web.InputError{Fields: invalid}
}

const ProductLimitMessage = "Plan product limit reached. Delete a product or request more catalog space."

func Constraint(err error) string {
	if failure, ok := errors.AsType[*pgconn.PgError](err); ok {
		return failure.ConstraintName
	}
	return ""
}

func ProductForUpdate(ctx context.Context, id int64) (models.CatalogProduct, error) {
	return db.Table("catalog_products").LockForUpdate().Find[models.CatalogProduct](ctx, id)
}

func OptionIDs(ctx context.Context, productID int64) ([]int64, error) {
	return db.Table("catalog_product_options").WhereEq("product_id", productID).OrderBy("position").Pluck[int64](ctx, "option_id")
}

const ProductBatchLimit = 500

type Choice struct {
	Path   string `json:"path,omitempty"`
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

func Choices(ctx context.Context) (map[string][]Choice, error) {
	choices := make(map[string][]Choice, 3)
	categories, err := db.Select[Choice](ctx, `WITH RECURSIVE tree AS (
 SELECT id,name,active,name::text AS path FROM catalog_categories WHERE parent_id IS NULL
 UNION ALL SELECT c.id,c.name,c.active,t.path || ' / ' || c.name FROM catalog_categories c JOIN tree t ON t.id=c.parent_id
 ) SELECT * FROM tree ORDER BY lower(path),id`)
	if err != nil {
		return nil, err
	}
	choices["categories"] = categories
	for key, table := range map[string]string{
		"brands": "catalog_brands", "taxClasses": "catalog_tax_classes",
	} {
		rows, err := db.Table(table).Select("id", "name", "active").OrderBy("name").OrderBy("id").Get[Choice](ctx)
		if err != nil {
			return nil, err
		}
		choices[key] = rows
	}
	return choices, nil
}

type Option struct {
	ID        int64         `json:"id"`
	Name      string        `json:"name"`
	NameEN    string        `json:"name_en"`
	Kind      string        `json:"kind"`
	SortOrder int           `json:"sort_order"`
	Values    []OptionValue `json:"values" db:"-"`
}

type OptionValue struct {
	ID        int64   `json:"id"`
	OptionID  int64   `json:"option_id"`
	Name      string  `json:"name"`
	NameEN    string  `json:"name_en"`
	SortOrder int     `json:"sort_order"`
	Swatch    *Swatch `json:"swatch,omitempty" db:"-"`
}

func Options(ctx context.Context, ids []int64, withValues bool) ([]Option, error) {
	query := db.Table("catalog_options")
	if ids != nil {
		query = query.WhereIn("id", ids)
	}
	options, err := query.OrderBy("sort_order").OrderBy("name").OrderBy("id").Get[Option](ctx)
	if err != nil || !withValues || len(options) == 0 {
		return options, err
	}
	ids = make([]int64, len(options))
	for i, option := range options {
		ids[i] = option.ID
	}
	values, err := db.Table("catalog_option_values").WhereIn("option_id", ids).
		OrderBy("sort_order").OrderBy("name").OrderBy("id").Get[OptionValue](ctx)
	if err != nil {
		return nil, err
	}
	byOption := make(map[int64][]OptionValue)
	for _, v := range values {
		byOption[v.OptionID] = append(byOption[v.OptionID], v)
	}
	for i := range options {
		options[i].Values = byOption[options[i].ID]
	}
	return options, nil
}

// FirstQuantity returns the smallest whole pack that meets the product minimum.
func FirstQuantity(minimum, packs int) int {
	return ((minimum + packs - 1) / packs) * packs
}

// QuantityLimit keeps whole packs after reserving stock for the other cart lines.
func QuantityLimit(stock, other, minimum, packs int) int {
	remaining := min(stock, MaxQuantity) - other
	if remaining < FirstQuantity(minimum, packs) {
		return 0
	}
	return remaining - remaining%packs
}
