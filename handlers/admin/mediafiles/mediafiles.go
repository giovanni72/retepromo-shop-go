package mediafiles

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"app/support/catalog"
	"app/support/media"
)

func Index(r *web.Request) *web.Response {
	return inertia.Render("Admin/Media/Index", inertia.Props{})
}

func List(r *web.Request) *web.Response {
	var filter struct {
		Folder int64  `json:"folder"`
		Search string `json:"q"`
		Trash  bool   `json:"trash"`
	}
	if err := r.QueryInto(&filter); err != nil {
		return web.Fail(err)
	}
	if filter.Folder == 0 {
		filter.Folder = media.RootFolder
	}
	folders, err := media.Folders.OrderBy("name").OrderBy("id").Get[media.Folder](r)
	if err != nil {
		return web.Fail(err)
	}
	search := strings.ToLower(strings.TrimSpace(filter.Search))
	query := media.Files
	switch {
	case filter.Trash:
		query = query.WhereNotNull("trashed_at")
	case search != "":
		query = query.WhereNull("trashed_at")
	default:
		query = query.WhereNull("trashed_at").WhereEq("folder_id", filter.Folder)
	}
	if search != "" {
		query = query.WhereRaw("strpos(lower(name), ?) > 0", search)
	}
	files, err := query.OrderByDesc("id").Paginate[media.File](r, r.Page(36))
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"files": files, "folders": folders})
}

func Show(r *web.Request) *web.Response {
	file, err := findFile(r)
	if err != nil {
		return web.Fail(err)
	}
	uses, err := media.Usages(r, file.ID)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"file": file, "uses": uses})
}

func Store(r *web.Request) *web.Response {
	var input struct {
		FolderID int64       `json:"folder_id"`
		Image    *web.Upload `json:"image"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if input.Image == nil || input.Image.Size == 0 || input.Image.Size > media.MaxBytes {
		return web.Invalid("image", "Seleziona un’immagine fino a 8 MB.")
	}
	name := strings.TrimSpace(input.Image.Name)
	if err := checkName(name); err != nil {
		return web.Fail(err)
	}
	if input.FolderID == 0 {
		input.FolderID = media.RootFolder
	}
	file, thumbnail, err := media.Inspect(r, input.Image)
	if err != nil {
		return web.Invalid("image", "Usa un file JPEG, PNG o WebP valido, fino a 16 megapixel.")
	}
	file.FolderID, file.Name, file.StorageKey, file.CreatedAt = input.FolderID, name, rand.Text(), date.Now(r)
	disk := storage.Use(media.Disk)
	err = db.Transaction(r, func(ctx context.Context) error {
		if err := checkFolder(ctx, file.FolderID); err != nil {
			return err
		}
		if err := disk.Put(ctx, file.Thumbnail(), thumbnail); err != nil {
			return err
		}
		source, err := input.Image.Open()
		if err != nil {
			return err
		}
		defer source.Close()
		if err := disk.WriteStream(ctx, file.Original(), source); err != nil {
			return err
		}
		file.ID, err = media.Files.InsertGetID(ctx, db.Values{
			"folder_id": file.FolderID, "name": file.Name, "storage_key": file.StorageKey,
			"width": file.Width, "height": file.Height, "byte_size": file.ByteSize,
			"content_type": file.ContentType, "created_at": file.CreatedAt,
		})
		return err
	})
	if err != nil {
		cleanup := context.WithoutCancel(r)
		exists, checkErr := media.Files.WhereEq("storage_key", file.StorageKey).Exists(cleanup)
		if checkErr == nil && !exists {
			if cleanupErr := file.DeleteContent(cleanup); cleanupErr != nil {
				r.Report(cleanupErr)
			}
		}
		return web.Fail(err)
	}
	return web.Created(file)
}

func Update(r *web.Request) *web.Response {
	var input struct {
		Name     string `json:"name"`
		FolderID int64  `json:"folder_id"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if err := checkName(input.Name); err != nil {
		return web.Fail(err)
	}
	return change(r, func(ctx context.Context, file media.File) error {
		if file.TrashedAt != nil {
			return catalog.Invalid("name", "Ripristina l’immagine prima di modificarla.")
		}
		if err := checkFolder(ctx, input.FolderID); err != nil {
			return err
		}
		_, err := media.Files.WhereEq("id", file.ID).Update(ctx, db.Values{"name": input.Name, "folder_id": input.FolderID})
		return err
	})
}

func Destroy(r *web.Request) *web.Response {
	return change(r, func(ctx context.Context, file media.File) error {
		if file.TrashedAt != nil {
			return nil
		}
		if err := requireUnused(ctx, file.ID); err != nil {
			return err
		}
		_, err := media.Files.WhereEq("id", file.ID).Update(ctx, db.Values{"trashed_at": date.Now(ctx)})
		return err
	})
}

func Restore(r *web.Request) *web.Response {
	return change(r, func(ctx context.Context, file media.File) error {
		if file.Purging {
			return catalog.Invalid("file", "Completa l’eliminazione definitiva già avviata.")
		}
		_, err := media.Files.WhereEq("id", file.ID).Update(ctx, db.Values{"trashed_at": nil})
		return err
	})
}

func Purge(r *web.Request) *web.Response {
	var confirmation struct {
		Confirm bool `json:"confirm"`
	}
	if err := r.BindInto(&confirmation); err != nil {
		return web.Fail(err)
	}
	if !confirmation.Confirm {
		return web.Invalid("confirm", "Conferma l’eliminazione definitiva.")
	}
	var target media.File
	err := withLockedFile(r, func(ctx context.Context, file media.File) error {
		if file.TrashedAt == nil {
			return catalog.Invalid("file", "Sposta prima l’immagine nel cestino.")
		}
		if err := requireUnused(ctx, file.ID); err != nil {
			return err
		}
		_, err := media.Files.WhereEq("id", file.ID).Update(ctx, db.Values{"purging": true})
		if err == nil {
			target = file
		}
		return err
	})
	if err != nil {
		return web.Fail(err)
	}
	// A failed disk removal can be retried from the trash without offering a broken restore.
	if err := target.DeleteContent(r); err != nil {
		r.Report(err)
		return web.Invalid("file", "Eliminazione incompleta. Riprova dal cestino.")
	}
	if _, err := media.Files.WhereEq("id", target.ID).WhereEq("purging", true).Delete(r); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}

func Preview(r *web.Request) *web.Response {
	file, err := findFile(r)
	if err != nil {
		return web.Fail(err)
	}
	if file.Purging {
		return web.Abort(404)
	}
	var input struct {
		Original bool `json:"original"`
	}
	if err := r.QueryInto(&input); err != nil {
		return web.Fail(err)
	}
	path, contentType := file.Thumbnail(), "image/png"
	if input.Original {
		path, contentType = file.Original(), file.ContentType
	}
	return web.DiskFile(storage.Use(media.Disk), path).WithHeader("Content-Type", contentType).
		WithHeader("X-Content-Type-Options", "nosniff")
}

func Download(r *web.Request) *web.Response {
	file, err := findFile(r)
	if err != nil {
		return web.Fail(err)
	}
	if file.Purging {
		return web.Abort(404)
	}
	return web.DiskDownload(storage.Use(media.Disk), file.Original(), file.Name).WithHeader("Content-Type", file.ContentType).
		WithHeader("X-Content-Type-Options", "nosniff")
}

func findFile(r *web.Request) (media.File, error) {
	id, err := r.PathInt("file")
	if err != nil {
		return media.File{}, err
	}
	return media.Files.Find[media.File](r, id)
}

func change(r *web.Request, update func(context.Context, media.File) error) *web.Response {
	if err := withLockedFile(r, update); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}

func withLockedFile(r *web.Request, update func(context.Context, media.File) error) error {
	id, err := r.PathInt("file")
	if err != nil {
		return err
	}
	return db.Transaction(r, func(ctx context.Context) error {
		file, err := media.Files.LockForUpdate().Find[media.File](ctx, id)
		if err != nil {
			return err
		}
		return update(ctx, file)
	})
}

func requireUnused(ctx context.Context, id int64) error {
	used, err := media.Used(ctx, id)
	if err != nil {
		return err
	}
	if used {
		return catalog.Invalid("file", "L’immagine è in uso. Rimuovi prima le assegnazioni indicate nel dettaglio.")
	}
	return nil
}

func checkName(name string) error {
	if name == "" || strings.ContainsAny(name, "/\\") || name == "." || name == ".." {
		return catalog.Invalid("name", "Inserisci un nome valido.")
	}
	if len([]rune(name)) > 180 || strings.ContainsFunc(name, func(r rune) bool { return r < ' ' || r == 127 }) {
		return catalog.Invalid("name", "Usa fino a 180 caratteri senza caratteri di controllo.")
	}
	return nil
}

func checkFolder(ctx context.Context, id int64) error {
	_, err := media.Folders.SharedLock().Find[media.Folder](ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return catalog.Invalid("folder_id", "Seleziona una cartella esistente.")
	}
	return err
}
