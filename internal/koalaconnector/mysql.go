package koalaconnector

import (
	"context"
	"database/sql"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-sql-driver/mysql"

	"app/internal/koalaprotocol"
)

type Connector struct {
	mutex sync.Mutex
	key   koalaprotocol.Database
	pool  *sql.DB
}

type languages struct {
	italian, english int64
}

func (c *Connector) BrandRows(ctx context.Context, s koalaprotocol.Database, withLogos bool) ([]koalaprotocol.Brand, error) {
	return readOnly(ctx, c, s, func(ctx context.Context, tx *sql.Tx) ([]koalaprotocol.Brand, error) {
		if _, err := sourceLanguages(ctx, tx, s.LanguageID); err != nil {
			return nil, err
		}
		logo := "''"
		if withLogos {
			logo = "LEFT(COALESCE(image,''),513)"
		}
		rows, err := tx.QueryContext(ctx, `SELECT manufacturer_id, LEFT(COALESCE(name,''),121), `+logo+`
			FROM ko_manufacturer ORDER BY manufacturer_id LIMIT 1001`)
		if err != nil {
			return nil, koalaprotocol.ErrUnavailable
		}
		defer rows.Close()
		brands := []koalaprotocol.Brand{}
		for rows.Next() {
			var brand koalaprotocol.Brand
			if err := rows.Scan(&brand.ID, &brand.Name, &brand.Logo); err != nil {
				return nil, koalaprotocol.ErrUnavailable
			}
			brands = append(brands, brand)
		}
		if rows.Err() != nil {
			return nil, koalaprotocol.ErrUnavailable
		}
		if len(brands) > 1000 {
			return nil, koalaprotocol.ErrBrandLimit
		}
		return brands, nil
	})
}

func (c *Connector) Page(ctx context.Context, s koalaprotocol.Database, brand, cursor int64, withImages bool) (koalaprotocol.ProductPage, error) {
	return readOnly(ctx, c, s, func(ctx context.Context, tx *sql.Tx) (koalaprotocol.ProductPage, error) {
		page := koalaprotocol.ProductPage{NextCursor: cursor}
		lang, err := sourceLanguages(ctx, tx, s.LanguageID)
		if err != nil {
			return page, err
		}
		items, err := productRows(ctx, tx, lang, brand, cursor, withImages)
		if err != nil {
			return page, err
		}
		page.HasMore = len(items) > koalaprotocol.PageSize
		page.Rows = items[:min(len(items), koalaprotocol.PageSize)]
		if len(page.Rows) == 0 {
			return page, nil
		}
		page.NextCursor = page.Rows[len(page.Rows)-1].ID
		if err := loadVariants(ctx, tx, page.Rows, withImages); err != nil {
			return page, err
		}
		if withImages {
			return page, loadGalleries(ctx, tx, page.Rows)
		}
		return page, nil
	})
}

func sourceLanguages(ctx context.Context, tx *sql.Tx, selected int64) (languages, error) {
	rows, err := tx.QueryContext(ctx, `SELECT language_id, code FROM ko_language ORDER BY language_id LIMIT 101`)
	if err != nil {
		return languages{}, koalaprotocol.ErrUnavailable
	}
	defer rows.Close()
	var found languages
	count := 0
	for rows.Next() {
		var id int64
		var code string
		if err := rows.Scan(&id, &code); err != nil {
			return languages{}, koalaprotocol.ErrUnavailable
		}
		count++
		prefix, _, _ := strings.Cut(strings.ToLower(strings.ReplaceAll(strings.TrimSpace(code), "_", "-")), "-")
		switch prefix {
		case "it":
			if found.italian != 0 || id <= 0 {
				return languages{}, koalaprotocol.ErrLanguages
			}
			found.italian = id
		case "en":
			if found.english != 0 || id <= 0 {
				return languages{}, koalaprotocol.ErrLanguages
			}
			found.english = id
		}
	}
	if rows.Err() != nil {
		return languages{}, koalaprotocol.ErrUnavailable
	}
	if count > 100 || (selected != found.italian && selected != found.english) {
		return languages{}, koalaprotocol.ErrLanguages
	}
	return found, nil
}

func productRows(ctx context.Context, tx *sql.Tx, langs languages, brand, cursor int64, withImages bool) ([]koalaprotocol.Product, error) {
	image := "''"
	if withImages {
		image = "LEFT(COALESCE(p.image,''),513)"
	}
	rows, err := tx.QueryContext(ctx, `SELECT p.product_id,
		LEFT(COALESCE(NULLIF(TRIM(p.model),''),NULLIF(TRIM(p.sku),''),CONCAT('EXT-',p.product_id)), 65),
		COALESCE(p.product_type,''), COALESCE(CAST(p.price AS CHAR),''),
		COALESCE(p.quantity,0), COALESCE(p.minimum,1), COALESCE(p.packs,1),
		LEFT(COALESCE(it.name,''),121), LEFT(COALESCE(it.description,''),16001),
		LEFT(COALESCE(en.name,''),121), LEFT(COALESCE(en.description,''),16001), `+image+`
		FROM ko_product p
		LEFT JOIN ko_product_description it ON it.product_id = p.product_id AND it.language_id = ?
		LEFT JOIN ko_product_description en ON en.product_id = p.product_id AND en.language_id = ?
		WHERE p.manufacturer_id = ? AND p.product_id > ?
		ORDER BY p.product_id LIMIT ?`, langs.italian, langs.english, brand, cursor, koalaprotocol.PageSize+1)
	if err != nil {
		return nil, koalaprotocol.ErrUnavailable
	}
	defer rows.Close()
	items := []koalaprotocol.Product{}
	for rows.Next() {
		var product koalaprotocol.Product
		if err := rows.Scan(&product.ID, &product.Model, &product.Kind, &product.Price, &product.Stock, &product.Minimum, &product.Packs,
			&product.Italian.Name, &product.Italian.Description, &product.English.Name, &product.English.Description, &product.Image); err != nil || product.ID <= cursor {
			return nil, koalaprotocol.ErrUnavailable
		}
		cursor = product.ID
		items = append(items, product)
	}
	if rows.Err() != nil {
		return nil, koalaprotocol.ErrUnavailable
	}
	return items, nil
}

func loadVariants(ctx context.Context, tx *sql.Tx, products []koalaprotocol.Product, withImages bool) error {
	ids := []any{}
	byID := make(map[int64]*koalaprotocol.Product, len(products))
	for i := range products {
		product := &products[i]
		if product.Kind == "configurable" {
			ids = append(ids, product.ID)
			byID[product.ID] = product
		}
	}
	if len(ids) == 0 {
		return nil
	}
	image := "''"
	if withImages {
		image = "LEFT(COALESCE(image,''),513)"
	}
	query := `(SELECT product_id, LEFT(COALESCE(sku,''),65) AS sku, LEFT(COALESCE(color,''),81) AS color,
		LEFT(COALESCE(size,''),81) AS size, COALESCE(CAST(price AS CHAR),'') AS price, COALESCE(quantity,0) AS quantity,
		COALESCE(status,0) <> 0 AS active, ` + image + ` AS image, product_configurable_id
		FROM ko_product_configurable WHERE product_id = ? ORDER BY product_configurable_id LIMIT ` + strconv.Itoa(koalaprotocol.VariantLimit+1) + `)`
	rows, err := tx.QueryContext(ctx, `SELECT product_id, sku, color, size, price, quantity, active, image FROM (`+
		unionRows(query, len(ids))+`) AS variants ORDER BY product_id, product_configurable_id`, ids...)
	if err != nil {
		return koalaprotocol.ErrUnavailable
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var variant koalaprotocol.Variant
		if err := rows.Scan(&id, &variant.SKU, &variant.Color, &variant.Size, &variant.Price, &variant.Stock, &variant.Active, &variant.Image); err != nil || byID[id] == nil {
			return koalaprotocol.ErrUnavailable
		}
		byID[id].Variants = append(byID[id].Variants, variant)
	}
	if rows.Err() != nil {
		return koalaprotocol.ErrUnavailable
	}
	return nil
}

func loadGalleries(ctx context.Context, tx *sql.Tx, products []koalaprotocol.Product) error {
	ids := make([]any, 0, len(products))
	byID := make(map[int64]*koalaprotocol.Product, len(products))
	for i := range products {
		product := &products[i]
		ids = append(ids, product.ID)
		byID[product.ID] = product
	}
	query := `(SELECT product_id, LEFT(image,513) AS image, sort_order, product_image_id
		FROM ko_product_image WHERE product_id = ? AND image IS NOT NULL AND image <> ''
		ORDER BY sort_order, product_image_id LIMIT 13)`
	rows, err := tx.QueryContext(ctx, `SELECT product_id, image FROM (`+unionRows(query, len(ids))+
		`) AS gallery ORDER BY product_id, sort_order, product_image_id`, ids...)
	if err != nil {
		return koalaprotocol.ErrUnavailable
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var path string
		if err := rows.Scan(&id, &path); err != nil || byID[id] == nil {
			return koalaprotocol.ErrUnavailable
		}
		byID[id].Gallery = append(byID[id].Gallery, path)
	}
	if rows.Err() != nil {
		return koalaprotocol.ErrUnavailable
	}
	return nil
}

// Each SELECT applies its own limit and can use the existing product index, including on MySQL 5.7.
func unionRows(query string, count int) string {
	return query + strings.Repeat(" UNION ALL "+query, count-1)
}

func readOnly[T any](ctx context.Context, c *Connector, source koalaprotocol.Database, read func(context.Context, *sql.Tx) (T, error)) (T, error) {
	var zero T
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	pool, err := c.connection(source)
	if err != nil {
		return zero, err
	}
	tx, err := pool.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return zero, koalaprotocol.ErrUnavailable
	}
	defer tx.Rollback()
	return read(ctx, tx)
}

func (c *Connector) connection(source koalaprotocol.Database) (*sql.DB, error) {
	source.LanguageID = 0
	c.mutex.Lock()
	defer c.mutex.Unlock()
	if c.pool != nil && c.key == source {
		return c.pool, nil
	}
	cfg := mysql.NewConfig()
	cfg.User, cfg.Passwd, cfg.DBName = source.Username, source.Password, source.Database
	cfg.Net, cfg.Addr = "tcp", net.JoinHostPort(source.Host, strconv.Itoa(source.Port))
	cfg.Timeout, cfg.ReadTimeout, cfg.WriteTimeout = 5*time.Second, 8*time.Second, 8*time.Second
	if err := cfg.Apply(mysql.Charset("utf8mb4", "")); err != nil {
		return nil, koalaprotocol.ErrUnavailable
	}
	switch source.TLSMode {
	case "verify_identity":
		cfg.TLSConfig = "true"
	case "required":
		cfg.TLSConfig = "skip-verify"
	case "disabled":
		cfg.TLSConfig = "false"
	default:
		return nil, koalaprotocol.ErrNotConfigured
	}
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return nil, koalaprotocol.ErrUnavailable
	}
	previous := c.pool
	pool := sql.OpenDB(connector)
	pool.SetMaxOpenConns(2)
	pool.SetMaxIdleConns(2)
	pool.SetConnMaxIdleTime(time.Minute)
	pool.SetConnMaxLifetime(5 * time.Minute)
	c.key, c.pool = source, pool
	if previous != nil {
		_ = previous.Close()
	}
	return pool, nil
}

func (c *Connector) Close() error {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	if c.pool == nil {
		return nil
	}
	err := c.pool.Close()
	c.pool = nil
	c.key = koalaprotocol.Database{}
	return err
}

func (c *Connector) Categories(ctx context.Context, s koalaprotocol.Database) ([]koalaprotocol.Category, error) {
	return readOnly(ctx, c, s, func(ctx context.Context, tx *sql.Tx) ([]koalaprotocol.Category, error) {
		langs, err := sourceLanguages(ctx, tx, s.LanguageID)
		if err != nil {
			return nil, err
		}
		rows, err := tx.QueryContext(ctx, `SELECT c.category_id, NULLIF(c.parent_id,0), COALESCE(c.sort_order,0), COALESCE(c.status,0) <> 0,
			LEFT(COALESCE(it.name,''),121), LEFT(COALESCE(it.description,''),16001),
			LEFT(COALESCE(en.name,''),121), LEFT(COALESCE(en.description,''),16001)
			FROM ko_category c
			LEFT JOIN ko_category_description it ON it.category_id = c.category_id AND it.language_id = ?
			LEFT JOIN ko_category_description en ON en.category_id = c.category_id AND en.language_id = ?
			ORDER BY c.category_id LIMIT 1001`, langs.italian, langs.english)
		if err != nil {
			return nil, koalaprotocol.ErrUnavailable
		}
		defer rows.Close()
		result := []koalaprotocol.Category{}
		for rows.Next() {
			var item koalaprotocol.Category
			if err := rows.Scan(&item.ID, &item.ParentID, &item.SortOrder, &item.Active,
				&item.Italian.Name, &item.Italian.Description, &item.English.Name, &item.English.Description); err != nil {
				return nil, koalaprotocol.ErrUnavailable
			}
			item.SelectedName = item.Italian.Name
			if s.LanguageID == langs.english {
				item.SelectedName = item.English.Name
			}
			result = append(result, item)
		}
		if rows.Err() != nil {
			return nil, koalaprotocol.ErrUnavailable
		}
		if len(result) > 1000 {
			return nil, koalaprotocol.ErrCategoryLimit
		}
		return result, nil
	})
}

func (c *Connector) BrandColors(ctx context.Context, s koalaprotocol.Database) ([]koalaprotocol.BrandColor, error) {
	return readOnly(ctx, c, s, func(ctx context.Context, tx *sql.Tx) ([]koalaprotocol.BrandColor, error) {
		var tables int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.tables
			WHERE table_schema = DATABASE() AND table_name = 'ko_manufacturer_color'`).Scan(&tables); err != nil {
			return nil, koalaprotocol.ErrUnavailable
		}
		result := []koalaprotocol.BrandColor{}
		if tables == 0 {
			return result, nil
		}
		rows, err := tx.QueryContext(ctx, `SELECT manufacturer_id, LEFT(COALESCE(name,''),121), LEFT(COALESCE(code,''),121), LEFT(COALESCE(hex_color,''),256)
			FROM ko_manufacturer_color ORDER BY manufacturer_color_id LIMIT `+strconv.Itoa(koalaprotocol.ColorLimit+1))
		if err != nil {
			return nil, koalaprotocol.ErrUnavailable
		}
		defer rows.Close()
		for rows.Next() {
			var color koalaprotocol.BrandColor
			if err := rows.Scan(&color.BrandID, &color.Name, &color.Code, &color.Hex); err != nil {
				return nil, koalaprotocol.ErrUnavailable
			}
			result = append(result, color)
		}
		if rows.Err() != nil {
			return nil, koalaprotocol.ErrUnavailable
		}
		if len(result) > koalaprotocol.ColorLimit {
			return nil, koalaprotocol.ErrColorLimit
		}
		return result, nil
	})
}

func (c *Connector) Languages(ctx context.Context, s koalaprotocol.Database) ([]koalaprotocol.Language, error) {
	return readOnly(ctx, c, s, func(ctx context.Context, tx *sql.Tx) ([]koalaprotocol.Language, error) {
		rows, err := tx.QueryContext(ctx, "SELECT language_id,code FROM ko_language ORDER BY language_id LIMIT 101")
		if err != nil {
			return nil, koalaprotocol.ErrUnavailable
		}
		defer rows.Close()
		list := []koalaprotocol.Language{}
		for rows.Next() {
			var l koalaprotocol.Language
			if rows.Scan(&l.ID, &l.Code) != nil || l.ID <= 0 || len(list) >= 100 {
				return nil, koalaprotocol.ErrLanguages
			}
			list = append(list, l)
		}
		return list, rows.Err()
	})
}
func (c *Connector) Texts(ctx context.Context, s koalaprotocol.Database, language, cursor int64) ([]koalaprotocol.ProductText, error) {
	return readOnly(ctx, c, s, func(ctx context.Context, tx *sql.Tx) ([]koalaprotocol.ProductText, error) {
		rows, err := tx.QueryContext(ctx, `SELECT product_id,LEFT(COALESCE(name,''),121),LEFT(COALESCE(description,''),16001) FROM ko_product_description WHERE language_id=? AND product_id>? ORDER BY product_id LIMIT ?`, language, cursor, koalaprotocol.PageSize)
		if err != nil {
			return nil, koalaprotocol.ErrUnavailable
		}
		defer rows.Close()
		list := []koalaprotocol.ProductText{}
		for rows.Next() {
			var v koalaprotocol.ProductText
			if rows.Scan(&v.ID, &v.Name, &v.Description) != nil || v.ID <= cursor {
				return nil, koalaprotocol.ErrUnavailable
			}
			list = append(list, v)
			cursor = v.ID
		}
		return list, rows.Err()
	})
}
