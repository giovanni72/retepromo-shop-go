package koalaconnector

import (
	"context"
	"database/sql"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"app/internal/koalaprotocol"
)

type Connector struct{}

type languages struct {
	italian, english int64
}

func (Connector) BrandRows(ctx context.Context, s koalaprotocol.Database, withLogos bool) ([]koalaprotocol.Brand, error) {
	return readOnly(ctx, s, func(ctx context.Context, tx *sql.Tx) ([]koalaprotocol.Brand, error) {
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

func (Connector) Page(ctx context.Context, s koalaprotocol.Database, brand, cursor int64, withImages bool) ([]koalaprotocol.Product, error) {
	return readOnly(ctx, s, func(ctx context.Context, tx *sql.Tx) ([]koalaprotocol.Product, error) {
		lang, err := sourceLanguages(ctx, tx, s.LanguageID)
		if err != nil {
			return nil, err
		}
		items, err := productRows(ctx, tx, lang, brand, cursor, withImages)
		if err != nil {
			return nil, err
		}
		for i := range items {
			if withImages {
				items[i].Gallery, err = galleryRows(ctx, tx, items[i].ID)
				if err != nil {
					return nil, err
				}
			}
			if items[i].Kind == "configurable" {
				items[i].Variants, err = variantRows(ctx, tx, items[i].ID, withImages)
				if err != nil {
					return nil, err
				}
			}
		}
		return items, nil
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
		ORDER BY p.product_id LIMIT ?`, langs.italian, langs.english, brand, cursor, koalaprotocol.PageSize)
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

func variantRows(ctx context.Context, tx *sql.Tx, product int64, withImages bool) ([]koalaprotocol.Variant, error) {
	image := "''"
	if withImages {
		image = "LEFT(COALESCE(image,''),513)"
	}
	rows, err := tx.QueryContext(ctx, `SELECT LEFT(COALESCE(sku,''),65), LEFT(COALESCE(color,''),81), LEFT(COALESCE(size,''),81),
		COALESCE(CAST(price AS CHAR),''), COALESCE(quantity,0), COALESCE(status,0) <> 0, `+image+`
		FROM ko_product_configurable WHERE product_id = ? ORDER BY product_configurable_id LIMIT ?`, product, koalaprotocol.VariantLimit+1)
	if err != nil {
		return nil, koalaprotocol.ErrUnavailable
	}
	defer rows.Close()
	var variants []koalaprotocol.Variant
	for rows.Next() {
		var variant koalaprotocol.Variant
		if err := rows.Scan(&variant.SKU, &variant.Color, &variant.Size, &variant.Price, &variant.Stock, &variant.Active, &variant.Image); err != nil {
			return nil, koalaprotocol.ErrUnavailable
		}
		variants = append(variants, variant)
	}
	if rows.Err() != nil {
		return nil, koalaprotocol.ErrUnavailable
	}
	return variants, nil
}

func galleryRows(ctx context.Context, tx *sql.Tx, product int64) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT LEFT(image,513) FROM ko_product_image
		WHERE product_id = ? AND image IS NOT NULL AND image <> '' ORDER BY sort_order, product_image_id LIMIT 13`, product)
	if err != nil {
		return nil, koalaprotocol.ErrUnavailable
	}
	defer rows.Close()
	var gallery []string
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			return nil, koalaprotocol.ErrUnavailable
		}
		gallery = append(gallery, path)
	}
	if rows.Err() != nil {
		return nil, koalaprotocol.ErrUnavailable
	}
	return gallery, nil
}

func readOnly[T any](ctx context.Context, source koalaprotocol.Database, read func(context.Context, *sql.Tx) (T, error)) (T, error) {
	var zero T
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cfg := mysql.NewConfig()
	cfg.User, cfg.Passwd, cfg.DBName = source.Username, source.Password, source.Database
	cfg.Net, cfg.Addr = "tcp", net.JoinHostPort(source.Host, strconv.Itoa(source.Port))
	cfg.Timeout, cfg.ReadTimeout, cfg.WriteTimeout = 5*time.Second, 8*time.Second, 8*time.Second
	if err := cfg.Apply(mysql.Charset("utf8mb4", "")); err != nil {
		return zero, koalaprotocol.ErrUnavailable
	}
	switch source.TLSMode {
	case "verify_identity":
		cfg.TLSConfig = "true"
	case "required":
		cfg.TLSConfig = "skip-verify"
	case "disabled":
		cfg.TLSConfig = "false"
	default:
		return zero, koalaprotocol.ErrNotConfigured
	}
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return zero, koalaprotocol.ErrUnavailable
	}
	connection := sql.OpenDB(connector)
	defer connection.Close()
	connection.SetMaxOpenConns(1)
	tx, err := connection.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return zero, koalaprotocol.ErrUnavailable
	}
	defer tx.Rollback()
	return read(ctx, tx)
}

func (Connector) Categories(ctx context.Context, s koalaprotocol.Database) ([]koalaprotocol.Category, error) {
	return readOnly(ctx, s, func(ctx context.Context, tx *sql.Tx) ([]koalaprotocol.Category, error) {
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
