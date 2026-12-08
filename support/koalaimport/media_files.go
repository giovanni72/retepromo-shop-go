package koalaimport

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"path"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/storage"

	"app/support/catalogimport"
	"app/support/koalasource"
	"app/support/media"
)

var importedMedia = db.Table("koala_media_receipts")
var errMediaBrand = errors.New("Il marchio locale del lotto non è più attivo.")

func prepareMedia(ctx context.Context, claim mediaClaim, paths catalogimport.SourceImages) (map[string]int64, string, error) {
	images := map[string]int64{}
	var problems []string
	failed := 0
	finish := func(err error) (map[string]int64, string, error) {
		warning := imageWarning(failed, problems)
		if paths.TruncatedGallery {
			warning = strings.TrimSpace(warning + " La galleria è limitata alle prime 12 immagini.")
		}
		return images, warning, err
	}
	for _, sourcePath := range imagePaths(paths) {
		id, err := transferImage(ctx, claim, sourcePath)
		if errors.Is(err, koalasource.ErrFTPFileMissing) || errors.Is(err, koalasource.ErrFTPImageInvalid) {
			failed++
			if len(problems) < 3 {
				problems = append(problems, sourcePath)
			}
			continue
		}
		if err != nil {
			return finish(err)
		}
		images[sourcePath] = id
	}
	return finish(nil)
}

func imageWarning(failed int, paths []string) string {
	if failed == 0 {
		return ""
	}
	return fmt.Sprintf("Immagini assenti o non valide nella sorgente Koala (%d) · %s", failed, strings.Join(paths, " · "))
}

func transferImage(ctx context.Context, claim mediaClaim, sourcePath string) (int64, error) {
	key := *claim.request.FTPKey
	brandID := claim.request.TargetBrandID
	current, err := catalogimport.MediaWork.WhereEq("item_id", claim.item.ID).WhereEq("lease_token", claim.token).
		WhereExists(catalogimport.Jobs.WhereEq("id", claim.job.ID).WhereEq("generation", claim.job.Generation).
			WhereIn("state", []string{"queued", "running"})).Exists(db.Writer(ctx))
	if err != nil {
		return 0, err
	}
	if !current {
		return 0, errMediaLease
	}
	id, err := reusableImage(db.Writer(ctx), key, brandID, sourcePath)
	if err != nil || id != 0 {
		return id, err
	}
	raw, err := claim.ftp.Download(ctx, sourcePath)
	if ctx.Err() != nil || err != nil {
		return 0, ctxError(ctx, err)
	}
	file, copies, err := media.InspectImage(ctx, bytes.NewReader(raw), int64(len(raw)))
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if err != nil {
		return 0, koalasource.ErrFTPImageInvalid
	}
	return registerImage(ctx, claim, sourcePath, file, raw, copies)
}

func reusableImage(ctx context.Context, key string, brandID int64, sourcePath string) (int64, error) {
	file, err := db.Table("media_files AS f").Join("koala_media_receipts AS k", "k.media_id", "=", "f.id").Select("f.*").
		WhereIn("f.id", media.Files.Select("id")).
		WhereEq("k.ftp_key", key).WhereEq("k.brand_id", brandID).WhereEq("k.source_path", sourcePath).
		WhereNull("f.trashed_at").First[media.File](ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	disk := storage.Use(media.Disk)
	for _, object := range []string{file.Original(), file.Thumbnail()} {
		ok, err := disk.Exists(ctx, object)
		if err != nil || !ok {
			return 0, err
		}
	}
	return file.ID, nil
}

func registerImage(ctx context.Context, claim mediaClaim, sourcePath string, file media.File, raw []byte, copies media.Copies) (int64, error) {
	key := *claim.request.FTPKey
	brandID := claim.request.TargetBrandID
	var id int64
	err := claim.with(ctx, func(ctx context.Context, _ catalogimport.Job) error {
		var err error
		id, err = reusableImage(ctx, key, brandID, sourcePath)
		if err != nil || id != 0 {
			return err
		}
		query := db.Table("catalog_brands").WhereEq("id", brandID)
		if claim.job.Kind == catalogimport.Products {
			query = query.WhereEq("active", true)
		}
		brand, err := query.SharedLock().Value[string](ctx, "slug")
		if errors.Is(err, sql.ErrNoRows) {
			return errMediaBrand
		}
		if err != nil {
			return err
		}
		file.FolderID, err = imageFolder(ctx, brand, brandID, sourcePath)
		if err != nil {
			return err
		}
		file.Name, file.StorageKey, file.CreatedAt = path.Base(sourcePath), rand.Text(), date.Now(ctx)
		if err := file.Register(ctx, bytes.NewReader(raw), copies); err != nil {
			return err
		}
		id = file.ID
		return saveImageReceipt(ctx, key, brandID, sourcePath, id)
	})
	if err != nil {
		err = errors.Join(err, file.RemoveUnregistered(ctx))
	}
	return id, err
}

func saveImageReceipt(ctx context.Context, key string, brandID int64, sourcePath string, mediaID int64) error {
	_, err := importedMedia.Upsert(ctx, []db.Values{{"ftp_key": key, "brand_id": brandID, "source_path": sourcePath, "media_id": mediaID}},
		[]string{"ftp_key", "brand_id", "source_path"}, []string{"media_id"})
	return err
}

func imageFolder(ctx context.Context, brand string, brandID int64, sourcePath string) (int64, error) {
	segments := strings.Split(sourcePath, "/")
	segments = segments[:len(segments)-1]
	if len(segments) > 0 && strings.EqualFold(segments[0], "catalog") {
		segments = segments[min(len(segments), 2):]
	}
	if len(brand) > 120 {
		brand = strings.TrimSuffix(brand[:96], "-") + "-" + strconv.FormatInt(brandID, 10)
	}
	folder := int64(media.RootFolder)
	for _, name := range append([]string{"Koala", brand}, segments...) {
		if _, err := media.Folders.InsertOrIgnore(ctx, db.Values{"parent_id": folder, "name": name}); err != nil {
			return 0, err
		}
		id, err := media.Folders.WhereEq("parent_id", folder).WhereRaw("lower(name) = lower(?)", name).SharedLock().Value[int64](ctx, "id")
		if err != nil {
			return 0, err
		}
		folder = id
	}
	return folder, nil
}
