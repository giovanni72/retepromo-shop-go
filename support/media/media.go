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
)

const Disk = "catalog_media"
const RootFolder = 1

var Files = db.Table("media_files")
var Folders = db.Table("media_folders")

type File struct {
	ID          int64      `json:"id"`
	FolderID    int64      `json:"folder_id"`
	Name        string     `json:"name"`
	StorageKey  string     `json:"-"`
	ContentType string     `json:"content_type"`
	Width       int        `json:"width"`
	Height      int        `json:"height"`
	ByteSize    int64      `json:"byte_size"`
	CreatedAt   time.Time  `json:"created_at"`
	TrashedAt   *time.Time `json:"trashed_at"`
	Purging     bool       `json:"purging"`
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
	available, err := Files.WhereIn("id", ids).WhereNull("trashed_at").OrderBy("id").SharedLock().Pluck[int64](ctx, "id")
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

type Usage struct {
	ProductID  int64   `json:"product_id"`
	Name       string  `json:"name"`
	VariantSKU *string `json:"variant_sku"`
	Role       string  `json:"role"`
}

func Usages(ctx context.Context, id int64) ([]Usage, error) {
	return db.TableSub(useQuery(), "uses").WhereEq("media_id", id).OrderBy("product_id").OrderBy("role").Get[Usage](ctx)
}

func useQuery() *db.Query {
	return db.Table("catalog_products").Select("media_id", "id AS product_id", "name").SelectRaw("'Principale' AS role, NULL::text AS variant_sku").
		UnionAll(db.Table("catalog_product_images AS g").Join("catalog_products AS p", "p.id", "=", "g.product_id").
			Select("g.media_id", "g.product_id", "p.name").SelectRaw("'Galleria' AS role, NULL::text AS variant_sku")).
		UnionAll(db.Table("catalog_variants AS v").Join("catalog_products AS p", "p.id", "=", "v.product_id").
			Select("v.media_id", "v.product_id", "p.name").SelectRaw("'Variante ' || v.sku AS role, v.sku AS variant_sku"))
}

func Used(ctx context.Context, id int64) (bool, error) {
	return db.TableSub(useQuery(), "uses").WhereEq("media_id", id).Exists(ctx)
}
