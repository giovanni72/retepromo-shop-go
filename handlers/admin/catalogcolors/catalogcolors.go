package catalogcolors

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/media"
	"app/support/operationlog"
)

const perPage = 50

var hexCode = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// filter picks the palette: Brand 0 is the general palette shown when a brand has no colour of its own.
type filter struct {
	Brand   int64  `json:"brand"`
	Search  string `json:"q"`
	Missing bool   `json:"missing"`
	Page    int    `json:"page"`
}

func (f *filter) valid() bool {
	f.Search = strings.TrimSpace(f.Search)
	var invalid validation.Errors
	catalog.CheckText(&invalid, "q", f.Search, 80, false, false)
	return len(invalid) == 0 && f.Brand >= 0 && f.Page >= 0
}

func (f filter) url() string {
	params := url.Values{}
	if f.Brand != 0 {
		params.Set("brand", strconv.FormatInt(f.Brand, 10))
	}
	if f.Search != "" {
		params.Set("q", f.Search)
	}
	if f.Missing {
		params.Set("missing", "1")
	}
	if f.Page > 1 {
		params.Set("page", strconv.Itoa(f.Page))
	}
	if len(params) == 0 {
		return "/admin/catalog/colors"
	}
	return "/admin/catalog/colors?" + params.Encode()
}

type color struct {
	ID       int64             `json:"id"`
	BrandID  *int64            `json:"-" db:"brand_id"`
	ValueID  int64             `json:"-" db:"value_id"`
	Code     string            `json:"code"`
	HexCodes db.JSON[[]string] `json:"hex_codes" db:"hex_codes"`
	Image    string            `json:"image"`
	Media    string            `json:"media"`
	Active   bool              `json:"active"`
	Imported bool              `json:"imported"`
	Edited   bool              `json:"edited"`
}

type row struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	NameEN  string `json:"name_en" db:"name_en"`
	InUse   bool   `json:"in_use" db:"in_use"`
	Color   *color `json:"color" db:"-"`
	General *color `json:"general" db:"-"`
}

func Index(r *web.Request) *web.Response {
	f, err := r.Query[filter]()
	if err != nil {
		return web.Fail(err)
	}
	if !f.valid() {
		return web.Abort(400)
	}
	// Koala's "Generico" manufacturer is the general palette, so it is not offered as a brand.
	brands, err := db.Table("catalog_brands").WhereRaw("lower(name) <> 'generico'").Select("id", "name").OrderByRaw("lower(name)").OrderBy("id").Get[struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}](r)
	if err != nil {
		return web.Fail(err)
	}
	values, err := listing(f).Paginate[row](r, r.Page(perPage))
	if err != nil {
		return web.Fail(err)
	}
	if values.CurrentPage() > values.LastPage() {
		f.Page = values.LastPage()
		return web.Redirect(f.url())
	}
	if err := attachColors(r, f.Brand, values.Items()); err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Catalog/Colors", inertia.Props{
		"values": values.WithQueryString(), "brands": brands,
		"filter": map[string]any{"brand": f.Brand, "q": f.Search, "missing": f.Missing},
	})
}

// listing shows every colour value for the general palette and, for a brand, the values its
// products use or it has a colour for; "missing" keeps the used values that show no swatch yet.
// "Used" means an active variant has the colour, as catalog_product_colors records.
func listing(f filter) *db.Query {
	const used = `EXISTS (SELECT 1 FROM catalog_product_colors pc JOIN catalog_products p ON p.id = pc.product_id
		WHERE pc.value_id = v.id AND (? = 0 OR p.brand_id = ?))`
	query := db.Table("catalog_option_values AS v").Join("catalog_options AS o", "o.id", "=", "v.option_id").
		WhereEq("o.kind", catalog.OptionColor).
		WhereRaw("(? = '' OR strpos(lower(v.name), lower(?)) > 0 OR strpos(lower(v.name_en), lower(?)) > 0)", f.Search, f.Search, f.Search).
		Select("v.id", "v.name", "v.name_en").SelectRaw(used+" AS in_use", f.Brand, f.Brand)
	if f.Brand != 0 {
		query = query.WhereRaw("("+used+" OR EXISTS (SELECT 1 FROM catalog_brand_colors c WHERE c.value_id = v.id AND c.brand_id = ?))",
			f.Brand, f.Brand, f.Brand)
	}
	if f.Missing {
		query = query.WhereRaw(used, f.Brand, f.Brand).WhereRaw(`NOT EXISTS (SELECT 1 FROM catalog_brand_colors c
			WHERE c.value_id = v.id AND c.active AND (c.brand_id IS NULL OR c.brand_id = ?))`, f.Brand)
	}
	// Koala creates every colour it knows ahead of the products, so the used ones come first.
	return query.OrderByRaw(used+" DESC", f.Brand, f.Brand).OrderByRaw("lower(v.name)").OrderBy("v.id")
}

func attachColors(ctx context.Context, brand int64, rows []row) error {
	if len(rows) == 0 {
		return nil
	}
	ids := make([]int64, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	colors, err := db.Table("catalog_brand_colors AS c").WhereIn("value_id", ids).
		WhereRaw("(brand_id IS NULL OR brand_id = ?)", brand).
		Select("id", "brand_id", "value_id", "code", "hex_codes", "active", "imported").
		SelectRaw(catalog.SwatchImage + " AS image").
		SelectRaw("COALESCE('media:' || media_id, image_key, '') AS media").SelectRaw("edited_at IS NOT NULL AS edited").Get[color](ctx)
	if err != nil {
		return err
	}
	for i := range rows {
		for j := range colors {
			if colors[j].ValueID != rows[i].ID {
				continue
			}
			if colors[j].BrandID == nil {
				rows[i].General = &colors[j]
			}
			if (colors[j].BrandID == nil) == (brand == 0) {
				rows[i].Color = &colors[j]
			}
		}
	}
	return nil
}

func Update(r *web.Request) *web.Response {
	value, f, response := target(r)
	if response != nil {
		return response
	}
	input, err := r.Bind[struct {
		Code     string   `json:"code"`
		HexCodes []string `json:"hex_codes"`
		Image    string   `json:"image"`
		Active   bool     `json:"active"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	input.Code = strings.TrimSpace(input.Code)
	var invalid validation.Errors
	catalog.CheckText(&invalid, "code", input.Code, 40, false, false)
	// An imported image may only be retained on the same swatch.
	image, validImage := media.ParseReference(&input.Image, catalog.ValidImage)
	if !validImage {
		invalid.Add("image", lang.Get(r, "Choose an image from the library."))
	}
	if len(input.HexCodes) > 3 || (len(input.HexCodes) == 0 && image.MediaID == nil && image.ImageKey == nil) {
		invalid.Add("hex_codes", lang.Get(r, "Indicates from one to three colors or choose an image."))
	}
	for i, hex := range input.HexCodes {
		input.HexCodes[i] = strings.ToLower(strings.TrimSpace(hex))
		if !hexCode.MatchString(input.HexCodes[i]) {
			invalid.Add("hex_codes", lang.Get(r, "Use colors in the #RRGGBB format."))
			break
		}
	}
	if image.MediaID != nil && len(invalid) == 0 {
		exists, err := db.Table("media_files").WhereEq("id", *image.MediaID).Exists(r)
		if err != nil {
			return web.Fail(err)
		}
		if !exists {
			invalid.Add("image", lang.Get(r, "Choose an image from the library."))
		}
	}
	if len(invalid) != 0 {
		return web.InvalidErrors(invalid)
	}
	var brand *int64
	if f.Brand != 0 {
		brand = &f.Brand
	}
	err = write(r, value, func(ctx context.Context) error {
		if brand != nil {
			if _, err := db.Table("catalog_brands").WhereEq("id", *brand).SharedLock().Value[int64](ctx, "id"); err != nil {
				return err
			}
		}
		if image.ImageKey != nil {
			now := date.Now(ctx)
			count, err := db.Table("catalog_brand_colors").WhereEq("value_id", value).
				WhereRaw("brand_id IS NOT DISTINCT FROM ?::bigint", brand).
				WhereEq("image_key", *image.ImageKey).WhereNull("media_id").
				Update(ctx, db.Values{"code": input.Code, "hex_codes": db.NewJSON(input.HexCodes), "active": input.Active, "edited_at": now, "updated_at": now})
			if err == nil && count == 0 {
				return catalog.Invalid("image", lang.Get(r, "The sample has changed. Reload the page and try again."))
			}
			return err
		}
		colorID, err := db.SelectOne[int64](ctx, fmt.Sprintf(`INSERT INTO catalog_brand_colors (value_id, brand_id, code, hex_codes, media_id, active, edited_at, created_at, updated_at)
			VALUES (?, ?::bigint, ?, ?::jsonb, ?::bigint, ?, now(), now(), now())
			ON CONFLICT %s DO UPDATE SET code = excluded.code, hex_codes = excluded.hex_codes, media_id = excluded.media_id,
				image_key = NULL, active = excluded.active, edited_at = now(), updated_at = now() RETURNING id`, conflict(brand)),
			value, brand, input.Code, db.NewJSON(input.HexCodes), image.MediaID, input.Active)
		if err != nil {
			return err
		}
		_, err = db.Table("catalog_image_grants").WhereEq("color_id", colorID).Delete(ctx)
		return err
	})
	if err != nil {
		return failure(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Saved color."))
	return web.Redirect(f.url())
}

func Destroy(r *web.Request) *web.Response {
	value, f, response := target(r)
	if response != nil {
		return response
	}
	err := write(r, value, func(ctx context.Context) error {
		query := db.Table("catalog_brand_colors").WhereEq("value_id", value)
		if f.Brand == 0 {
			query = query.WhereNull("brand_id")
		} else {
			query = query.WhereEq("brand_id", f.Brand)
		}
		// An imported colour stays as a switched-off row: deleting it would let the next import bring it back.
		count, err := query.WhereEq("imported", true).WhereEq("active", true).
			Update(ctx, db.Values{"active": false, "edited_at": date.Now(ctx), "updated_at": date.Now(ctx)})
		if err != nil || count != 0 {
			return err
		}
		count, err = query.WhereEq("imported", false).Delete(ctx)
		if err == nil && count == 0 {
			return sql.ErrNoRows
		}
		return err
	})
	if err != nil {
		return failure(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Color removed."))
	return web.Redirect(f.url())
}

func target(r *web.Request) (int64, filter, *web.Response) {
	value, err := r.PathInt("value")
	if err != nil || value < 1 {
		return 0, filter{}, web.Abort(404)
	}
	f, err := r.Query[filter]()
	if err != nil {
		return 0, filter{}, web.Fail(err)
	}
	if !f.valid() {
		return 0, filter{}, web.Abort(400)
	}
	return value, f, nil
}

func write(r *web.Request, value int64, change func(context.Context) error) error {
	return operationlog.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.CheckActor(ctx, adminaccess.ProductsWrite); err != nil {
			return err
		}
		if _, err := db.Table("catalog_option_values AS v").Join("catalog_options AS o", "o.id", "=", "v.option_id").
			WhereEq("v.id", value).WhereEq("o.kind", catalog.OptionColor).SharedLock().Value[int64](ctx, "v.id"); err != nil {
			return err
		}
		return change(ctx)
	})
}

func conflict(brand *int64) string {
	if brand == nil {
		return "(value_id) WHERE brand_id IS NULL"
	}
	return "(value_id, brand_id) WHERE brand_id IS NOT NULL"
}

func failure(err error) *web.Response {
	if errors.Is(err, sql.ErrNoRows) {
		return web.Abort(404)
	}
	return web.Fail(err)
}
