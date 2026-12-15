package catalogimport

import (
	"context"
	"errors"
	"strings"

	"go.laravel.com/db"

	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/media"
)

var (
	brandLinks         = db.Table("catalog_central_brands")
	ErrBrandPermission = errors.New("Per importare un nuovo marchio serve il permesso di scrittura sui marchi.")
	ErrBrandConflict   = errors.New("Controlla il marchio locale. Il nome è ambiguo o l’indirizzo è già in uso.")
)

type centralBrand struct {
	ID                      int64
	Name, Slug, Description string
	SortOrder               int                    `db:"sort_order"`
	LogoKey                 *string                `db:"logo_key"`
	LogoMediaID             *int64                 `db:"logo_media_id"`
	English                 *catalog.ReferenceText `db:"-"`
}

func exportBrand(ctx context.Context, id int64, publish func(media.Reference) (*string, error)) (*centralBrand, error) {
	b, err := catalog.ActiveBrands.Find[centralBrand](ctx, id)
	if err != nil {
		return nil, err
	}
	translations, err := db.Table("catalog_brands_translations").WhereEq("entity_id", id).WhereEq("locale", "en").Get[catalog.ReferenceText](ctx)
	if err != nil {
		return nil, err
	}
	if len(translations) > 0 {
		b.English = &translations[0]
	}
	if b.LogoMediaID != nil {
		b.LogoKey, err = publish(media.Reference{MediaID: b.LogoMediaID})
		if err != nil {
			return nil, err
		}
	} else if b.LogoKey != nil && (!strings.HasPrefix(*b.LogoKey, "https://") || !catalog.ValidImage(*b.LogoKey)) {
		b.LogoKey = nil
	}
	return &b, nil
}

func (b centralBrand) resolve(ctx context.Context) (int64, error) {
	// Serialize first imports with other catalog writers, including Koala.
	if _, err := db.Exec(ctx, "LOCK TABLE catalog_brands IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		return 0, err
	}
	linked, err := brandLinks.WhereEq("central_id", b.ID).Pluck[int64](ctx, "brand_id")
	if err != nil {
		return 0, err
	}
	if len(linked) > 0 {
		return linked[0], nil
	}
	brands := db.Table("catalog_brands")
	matches, err := brands.WhereRaw(`(lower(name)=lower(?) OR EXISTS (SELECT 1 FROM catalog_brands_translations t WHERE t.entity_id=catalog_brands.id AND lower(t.name)=lower(?)))`, b.Name, b.Name).Limit(2).Pluck[int64](ctx, "id")
	if err != nil {
		return 0, err
	}
	var id int64
	switch len(matches) {
	case 0:
		if _, err := adminaccess.CheckActor(ctx, adminaccess.BrandsWrite); err != nil {
			return 0, ErrBrandPermission
		}
		id, err = brands.InsertGetID(ctx, db.Values{"name": b.Name, "slug": b.Slug, "description": b.Description, "sort_order": b.SortOrder, "logo_key": b.LogoKey})
		if db.IsUniqueViolation(err) {
			return 0, ErrBrandConflict
		}
		if err != nil {
			return 0, err
		}
		if b.English != nil {
			if err = catalog.SaveReferenceEnglish(ctx, "catalog_brands", id, b.English); err != nil {
				return 0, err
			}
		}
	case 1:
		id = matches[0]
	default:
		return 0, ErrBrandConflict
	}
	if err = brandLinks.Insert(ctx, db.Values{"central_id": b.ID, "brand_id": id}); db.IsUniqueViolation(err) {
		return 0, ErrBrandConflict
	} else if err != nil {
		return 0, err
	}
	if len(matches) == 0 && b.LogoKey != nil {
		if hash := media.SharedHash(*b.LogoKey); hash != "" {
			err = grants.Insert(ctx, db.Values{"brand_id": id, "digest": hash})
		}
	}
	return id, err
}
