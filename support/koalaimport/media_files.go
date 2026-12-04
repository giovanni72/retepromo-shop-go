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

func prepareMedia(ctx context.Context, claim mediaClaim) (map[string]int64, string, error) {
	images := map[string]int64{}
	missing := 0
	missingPaths := make([]string, 0, 3)
	for _, sourcePath := range imagePaths(claim.item.SourceImages.V) {
		id, err := transferImage(ctx, claim, sourcePath)
		if errors.Is(err, koalasource.ErrFTPFileMissing) {
			missing++
			if len(missingPaths) < cap(missingPaths) {
				missingPaths = append(missingPaths, sourcePath)
			}
			continue
		}
		if errors.Is(err, koalasource.ErrFTPImageInvalid) {
			return nil, "", fmt.Errorf("%w · %s", err, sourcePath)
		}
		if err != nil {
			return nil, "", err
		}
		images[sourcePath] = id
	}
	warning := ""
	if missing > 0 {
		warning = fmt.Sprintf("Immagini assenti nella sorgente FTP (%d) · %s", missing, strings.Join(missingPaths, " · "))
	}
	return images, warning, nil
}

func transferImage(ctx context.Context, claim mediaClaim, sourcePath string) (int64, error) {
	key := *claim.request.FTPKey
	brandID := claim.request.TargetBrandID
	var ftp koalasource.FTP
	var id int64
	err := claim.with(ctx, func(ctx context.Context, _ catalogimport.Job) error {
		var err error
		id, err = reusableImage(ctx, key, brandID, sourcePath)
		if err != nil || id != 0 {
			return err
		}
		ftp, _, err = jobFTP(ctx, claim.request)
		return err
	})
	if err != nil || id != 0 {
		return id, err
	}
	raw, err := ftp.Download(ctx, sourcePath)
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if err != nil {
		return 0, err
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
		brand, err := db.Table("catalog_brands").WhereEq("id", brandID).WhereEq("active", true).SharedLock().Value[string](ctx, "slug")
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
