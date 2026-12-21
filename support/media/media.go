package media

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/support/adminlocale"
)

const Disk = "catalog_media"
const RootFolder = 1

var allFiles = db.Table("media_files")
var allFolders = db.Table("media_folders")
var Folders = allFolders.WhereNull("owner_id")
var Files = allFiles.WhereIn("folder_id", Folders.Select("id"))
var Images = Files.WhereGt("width", 0).WhereGt("height", 0)
var PageImages = db.Table("store_page_media")

type File struct {
	ID               int64      `json:"id"`
	FolderID         int64      `json:"folder_id"`
	Name             string     `json:"name"`
	StorageKey       string     `json:"-"`
	ContentType      string     `json:"content_type"`
	ResponsiveFormat string     `json:"-"`
	Width            int        `json:"width"`
	Height           int        `json:"height"`
	ByteSize         int64      `json:"byte_size"`
	CreatedAt        time.Time  `json:"created_at"`
	TrashedAt        *time.Time `json:"trashed_at"`
	Purging          bool       `json:"purging"`
}

func (f File) IsImage() bool {
	return f.Width > 0 && f.Height > 0
}

type Folder struct {
	ID       int64  `json:"id"`
	ParentID *int64 `json:"parent_id"`
	Name     string `json:"name"`
}

type Reference struct {
	ImageKey *string
	MediaID  *int64
}

func (ref Reference) Value() string {
	if ref.MediaID != nil {
		return "media:" + strconv.FormatInt(*ref.MediaID, 10)
	}
	if ref.ImageKey != nil {
		return *ref.ImageKey
	}
	return ""
}

func (ref Reference) Columns() db.Values {
	return db.Values{"media_id": ref.MediaID, "image_key": ref.ImageKey}
}

func ParseReference(value *string, validURL func(string) bool) (Reference, bool) {
	if value == nil || *value == "" {
		return Reference{}, true
	}
	if raw, isMedia := strings.CutPrefix(*value, "media:"); isMedia {
		id, err := strconv.ParseInt(raw, 10, 64)
		return Reference{MediaID: &id}, err == nil && id > 0 && raw == strconv.FormatInt(id, 10)
	}
	return Reference{ImageKey: value}, validURL(*value)
}

// CheckReferences locks the same media rows used by trash and restore until the catalog write commits.
func CheckReferences(ctx context.Context, fields map[string]Reference) error {
	ids := []int64{}
	for _, ref := range fields {
		if ref.MediaID != nil {
			ids = append(ids, *ref.MediaID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	available, err := LockAvailable(ctx, ids)
	if err != nil {
		return err
	}
	var invalid validation.Errors
	for field, ref := range fields {
		if ref.MediaID != nil && !slices.Contains(available, *ref.MediaID) {
			invalid.Add(field, "L’immagine non è più disponibile. Scegline un’altra dalla libreria.")
		}
	}
	if len(invalid) != 0 {
		return &web.InputError{Fields: invalid}
	}
	return nil
}

func LockAvailable(ctx context.Context, ids []int64) ([]int64, error) {
	return Images.WhereIn("id", ids).WhereNull("trashed_at").WhereEq("purging", false).
		OrderBy("id").SharedLock().Pluck[int64](ctx, "id")
}

type Usage struct {
	AdminURL   *string `json:"admin_url"`
	ProductID  int64   `json:"product_id"`
	Name       string  `json:"name"`
	VariantSKU *string `json:"variant_sku"`
	Role       string  `json:"role"`
}

func Usages(ctx context.Context, id int64) ([]Usage, error) {
	uses, err := db.TableSub(useQuery(), "uses").WhereEq("media_id", id).OrderBy("product_id").OrderBy("role").Get[Usage](ctx)
	for i := range uses {
		use := &uses[i]
		switch use.Role {
		case "main":
			use.Role = adminlocale.Text(ctx, "Principale", "Main image")
		case "gallery":
			use.Role = adminlocale.Text(ctx, "Galleria", "Gallery")
		case "variant":
			use.Role = adminlocale.Text(ctx, "Variante", "Variant") + " " + *use.VariantSKU
		case "banner":
			use.Role = adminlocale.Text(ctx, "Banner home", "Home banner")
		case "swatch":
			use.Role = adminlocale.Text(ctx, "Pallino colore", "Colour swatch")
		case "logo-brand":
			use.Role = adminlocale.Text(ctx, "Logo marchio", "Brand logo")
		case "page-en":
			use.Role = adminlocale.Text(ctx, "Pagina informativa (inglese)", "Information page (English)")
		case "page-it":
			use.Role = adminlocale.Text(ctx, "Pagina informativa (italiano)", "Information page (Italian)")
		case "logo":
			use.Name = adminlocale.Text(ctx, "Identità del negozio", "Store identity")
			use.Role = "Logo"
		case "email-logo":
			use.Name = adminlocale.Text(ctx, "Template email", "Email template")
			use.Role = "Logo"
		case "favicon":
			use.Name = adminlocale.Text(ctx, "Identità del negozio", "Store identity")
			use.Role = "Favicon"
		}
	}
	return uses, err
}

func useQuery() *db.Query {
	return db.Table("catalog_products").Select("media_id", "id AS product_id", "name").SelectRaw("'main' AS role, NULL::text AS variant_sku, NULL::text AS admin_url").
		UnionAll(db.Table("catalog_product_images AS g").Join("catalog_products AS p", "p.id", "=", "g.product_id").
			Select("g.media_id", "g.product_id", "p.name").SelectRaw("'gallery' AS role, NULL::text AS variant_sku, NULL::text AS admin_url")).
		UnionAll(db.Table("catalog_variants AS v").Join("catalog_products AS p", "p.id", "=", "v.product_id").
			Select("v.media_id", "v.product_id", "p.name").SelectRaw("'variant' AS role, v.sku AS variant_sku, NULL::text AS admin_url")).
		UnionAll(db.Table("store_home_banners").Select("media_id").
			SelectRaw("0::bigint AS product_id, label AS name, 'banner' AS role, NULL::text AS variant_sku, '/admin/content/banners'::text AS admin_url")).
		UnionAll(db.Table("store_popups").Select("media_id").
			SelectRaw("0::bigint AS product_id, title AS name, 'popup' AS role, NULL::text AS variant_sku, '/admin/content/popups'::text AS admin_url")).
		UnionAll(db.Table("catalog_brand_colors AS c").Join("catalog_option_values AS v", "v.id", "=", "c.value_id").Select("c.media_id").
			SelectRaw("0::bigint AS product_id, v.name, 'swatch' AS role, NULL::text AS variant_sku, '/admin/catalog/colors'::text AS admin_url")).
		UnionAll(db.Table("catalog_brands").Select("logo_media_id AS media_id").
			SelectRaw("0::bigint AS product_id, name, 'logo-brand' AS role, NULL::text AS variant_sku, '/admin/catalog/references'::text AS admin_url")).
		UnionAll(PageImages.Join("store_pages AS page", "page.id", "=", "store_page_media.page_id").Select("store_page_media.media_id").
			SelectRaw(`0::bigint AS product_id, page.name, 'page-' || store_page_media.locale AS role,
				NULL::text AS variant_sku, '/admin/content/pages/' || page.id AS admin_url`)).
		UnionAll(db.Table("store_email_template").Select("logo_media_id AS media_id").
			SelectRaw("0::bigint AS product_id, '' AS name, 'email-logo' AS role, NULL::text AS variant_sku, '/admin/settings/email?view=template'::text AS admin_url")).
		UnionAll(db.Table("store_identity").Select("logo_media_id AS media_id").
			SelectRaw("0::bigint AS product_id, '' AS name, 'logo' AS role, NULL::text AS variant_sku, '/admin/content/identity'::text AS admin_url")).
		UnionAll(db.Table("store_identity").Select("favicon_media_id AS media_id").
			SelectRaw("0::bigint AS product_id, '' AS name, 'favicon' AS role, NULL::text AS variant_sku, '/admin/content/identity'::text AS admin_url"))
}

func Used(ctx context.Context, id int64) (bool, error) {
	return db.TableSub(useQuery(), "uses").WhereEq("media_id", id).Exists(ctx)
}

func WithUsage(files *db.Query, used bool) *db.Query {
	references := db.TableSub(useQuery(), "uses").WhereColumn("uses.media_id", "=", "media_files.id")
	if used {
		return files.WhereExists(references)
	}
	return files.WhereNotExists(references)
}
