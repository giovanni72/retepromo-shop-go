package mediafiles

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"io"
	"path"
	"strings"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/pagination"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/media"
)

type libraryFilter struct {
	Folder     *int64 `json:"folder"`
	Search     string `json:"q"`
	Trash      bool   `json:"trash"`
	All        bool   `json:"all"`
	ImagesOnly bool   `json:"images_only"`
	Format     string `json:"format"`
	Usage      string `json:"usage"`
	Sort       string `json:"sort"`
}

type libraryListing struct {
	Files   *pagination.Paginator[media.File] `json:"files"`
	Folders []media.Folder                    `json:"folders"`
	RootID  int64                             `json:"root_id"`
}

func Index(r *web.Request) *web.Response {
	var filter libraryFilter
	if err := r.QueryInto(&filter); err != nil {
		return web.Fail(err)
	}
	filter.ImagesOnly = false
	filter.All = filter.Folder == nil || *filter.Folder == 0
	list, failure := loadListing(r, filter)
	if failure != nil {
		return failure
	}
	personal := media.LibraryOwner(r) != 0
	props := inertia.Props{"personal": personal, "listing": list, "filter": filter, "csrfToken": r.Session().Token()}
	if personal || adminaccess.Current(r).Has(adminaccess.MediaPurge) {
		maintenance, err := media.LatestMaintenance(r)
		if err != nil {
			return web.Fail(err)
		}
		props["maintenance"] = maintenance
	}
	return inertia.Render("Admin/Media/Index", props)
}

func List(r *web.Request) *web.Response {
	var filter libraryFilter
	if err := r.QueryInto(&filter); err != nil {
		return web.Fail(err)
	}
	list, failure := loadListing(r, filter)
	if failure != nil {
		return failure
	}
	return web.JSON(list)
}

func loadListing(r *web.Request, filter libraryFilter) (libraryListing, *web.Response) {
	search := strings.TrimSpace(filter.Search)
	if utf8.RuneCountInString(search) > 180 || strings.ContainsRune(search, 0) || (filter.Folder != nil && *filter.Folder < 0) {
		return libraryListing{}, web.Abort(400)
	}
	if filter.Folder != nil && *filter.Folder == 0 {
		filter.Folder = nil
	}
	root, err := media.LibraryRoot(r, false)
	if err != nil {
		return libraryListing{}, web.Fail(err)
	}
	query := media.LibraryFiles(r)
	if filter.ImagesOnly {
		query = query.WhereGt("width", 0).WhereGt("height", 0)
	}
	if filter.Trash {
		query = query.WhereNotNull("trashed_at")
	} else {
		query = query.WhereNull("trashed_at")
		if !filter.All {
			switch {
			case filter.Folder != nil:
				query = query.WhereEq("folder_id", *filter.Folder)
			case search == "":
				query = query.WhereEq("folder_id", root)
			}
		}
	}
	if search != "" {
		query = query.WhereRaw("strpos(lower(name), lower(?)) > 0", search)
	}
	switch filter.Format {
	case "":
	case "png", "jpeg", "webp":
		query = query.WhereEq("content_type", "image/"+filter.Format)
	case "document":
		query = query.WhereEq("width", 0).WhereEq("height", 0)
	default:
		return libraryListing{}, web.Abort(400)
	}
	switch filter.Usage {
	case "":
	case "used", "unused":
		query = media.WithUsage(query, filter.Usage == "used")
	default:
		return libraryListing{}, web.Abort(400)
	}
	switch filter.Sort {
	case "", "newest":
		query = query.OrderByDesc("id")
	case "name":
		query = query.OrderByRaw("lower(name)").OrderBy("id")
	case "size":
		query = query.OrderByDesc("byte_size").OrderBy("id")
	case "dimensions":
		query = query.OrderByRaw("width::bigint * height DESC").OrderBy("id")
	default:
		return libraryListing{}, web.Abort(400)
	}
	folders, err := media.LibraryFolders(r).OrderBy("name").OrderBy("id").Get[media.Folder](r)
	if err != nil {
		return libraryListing{}, web.Fail(err)
	}
	files, err := query.Paginate[media.File](r, r.Page(36))
	if err != nil {
		return libraryListing{}, web.Fail(err)
	}
	return libraryListing{Files: files.WithQueryString(), Folders: folders, RootID: root}, nil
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
	actor := adminaccess.Current(r)
	visible := make([]media.Usage, 0, len(uses))
	for _, use := range uses {
		switch {
		case use.ProductID > 0 && actor.Has(adminaccess.ProductsRead):
			visible = append(visible, use)
		case use.AdminURL != nil && (*use.AdminURL == "/admin/content/banners" || *use.AdminURL == "/admin/content/popups") && actor.Has(adminaccess.PagesRead):
			visible = append(visible, use)
		case use.AdminURL != nil && strings.HasPrefix(*use.AdminURL, "/admin/content/pages/") && actor.Has(adminaccess.PagesRead):
			visible = append(visible, use)
		case use.AdminURL != nil && *use.AdminURL == "/admin/content/identity" && actor.Has(adminaccess.SettingsRead):
			visible = append(visible, use)
		case use.AdminURL != nil && *use.AdminURL == "/admin/catalog/references" && actor.Has(adminaccess.BrandsRead):
			visible = append(visible, use)
		}
	}
	return web.JSON(map[string]any{"file": file, "uses": visible, "in_use": len(uses) != 0})
}

func Store(r *web.Request) *web.Response {
	var input struct {
		FolderID int64       `json:"folder_id"`
		Image    *web.Upload `json:"image"`
		File     *web.Upload `json:"file"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if input.Image != nil && input.File != nil {
		return web.Invalid("file", adminaccess.Text(r, "Carica un solo file per volta.", "Upload one file at a time."))
	}
	upload := input.File
	if input.Image != nil {
		upload = input.Image
	}
	if input.Image != nil && (input.Image.Size == 0 || input.Image.Size > media.MaxBytes) {
		return web.Invalid("image", adminaccess.Text(r, "Seleziona un’immagine fino a 8 MB.", "Choose an image up to 8 MB."))
	}
	if upload == nil || upload.Size == 0 || upload.Size > media.MaxDocumentBytes {
		return web.Invalid("file", adminaccess.Text(r, "Seleziona un file fino a 10 MB.", "Choose a file up to 10 MB."))
	}
	name := strings.TrimSpace(upload.Name)
	if err := media.CheckFileName(r, name); err != nil {
		return web.Fail(err)
	}
	source, err := upload.Open()
	if err != nil {
		return web.Fail(err)
	}
	defer source.Close()
	var file media.File
	var copies media.Copies
	if input.Image != nil {
		file, copies, err = media.InspectImage(r, source, upload.Size)
		if err != nil {
			return web.Invalid("image", adminaccess.Text(r, "Usa un file JPEG, PNG o WebP valido, fino a 16 megapixel.", "Choose a valid JPEG, PNG or WebP image up to 16 megapixels."))
		}
	} else {
		file, copies, err = media.InspectFile(r, name, source, upload.Size)
		if err != nil {
			return web.Invalid("file", adminaccess.Text(r, "Usa un’immagine JPEG, PNG o WebP valida fino a 8 MB e 16 megapixel, oppure un documento compatibile fino a 10 MB.", "Choose a valid JPEG, PNG or WebP image up to 8 MB and 16 megapixels, or a supported document up to 10 MB."))
		}
	}
	if _, err := source.Seek(0, io.SeekStart); err != nil {
		return web.Fail(err)
	}
	file.FolderID, file.Name, file.StorageKey, file.CreatedAt = input.FolderID, name, rand.Text(), date.Now(r)
	authorize := adminaccess.MediaWriteGuard(r)
	err = db.Transaction(r, func(ctx context.Context) error {
		if err := authorize(ctx); err != nil {
			return err
		}
		if file.FolderID == 0 {
			root, err := media.LibraryRoot(ctx, true)
			if err != nil {
				return err
			}
			file.FolderID = root
		}
		if err := checkFolder(ctx, file.FolderID); err != nil {
			return err
		}
		return file.Register(ctx, source, copies)
	})
	if err != nil {
		if cleanupErr := file.RemoveUnregistered(r); cleanupErr != nil {
			r.Report(cleanupErr)
		}
		field := "file"
		if input.Image != nil {
			field = "image"
		}
		return web.Fail(media.WriteError(r, field, err))
	}
	return adminaccess.MediaOperationResponse(r, web.Created(file))
}

func Update(r *web.Request) *web.Response {
	var input struct {
		Name     string `json:"name"`
		FolderID int64  `json:"folder_id"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if err := media.CheckFileName(r, input.Name); err != nil {
		return web.Fail(err)
	}
	return change(r, func(ctx context.Context, file media.File) error {
		if file.TrashedAt != nil {
			return catalog.Invalid("name", adminaccess.Text(ctx, "Ripristina prima il file.", "Restore the file first."))
		}
		if !file.IsImage() && !strings.EqualFold(path.Ext(file.Name), path.Ext(input.Name)) {
			return catalog.Invalid("name", adminaccess.Text(ctx, "Mantieni l’estensione del documento.", "Keep the document extension."))
		}
		if err := checkFolder(ctx, input.FolderID); err != nil {
			return err
		}
		_, err := media.LibraryFiles(ctx).WhereEq("id", file.ID).Update(ctx, db.Values{"name": input.Name, "folder_id": input.FolderID})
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
		_, err := media.LibraryFiles(ctx).WhereEq("id", file.ID).Update(ctx, db.Values{"trashed_at": date.Now(ctx)})
		return err
	})
}

func Restore(r *web.Request) *web.Response {
	return change(r, func(ctx context.Context, file media.File) error {
		if file.Purging {
			return catalog.Invalid("file", adminaccess.Text(ctx, "Completa l’eliminazione definitiva già avviata.", "Complete the permanent deletion already in progress."))
		}
		_, err := media.LibraryFiles(ctx).WhereEq("id", file.ID).Update(ctx, db.Values{"trashed_at": nil})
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
		return web.Invalid("confirm", adminaccess.Text(r, "Conferma l’eliminazione definitiva.", "Confirm permanent deletion."))
	}
	id, err := r.PathInt("file")
	if err != nil {
		return web.Fail(err)
	}
	switch err := media.PurgeTrashed(r, id, adminaccess.MediaPurgeGuard(r)); {
	case errors.Is(err, media.ErrNotInTrash):
		return web.Invalid("file", adminaccess.Text(r, "Sposta prima il file nel cestino.", "Move the file to the trash first."))
	case errors.Is(err, media.ErrInUse):
		return web.Invalid("file", adminaccess.Text(r, "L’immagine è in uso. Rimuovi prima le assegnazioni.", "The image is in use. Remove its assignments first."))
	case errors.Is(err, media.ErrPurgeDisk):
		r.Report(err)
		return web.Invalid("file", adminaccess.Text(r, "Eliminazione incompleta. Riprova dal cestino.", "Deletion is incomplete. Try again from the trash."))
	case err != nil:
		return web.Fail(err)
	}
	return adminaccess.MediaOperationResponse(r, web.NoContent())
}

func Preview(r *web.Request) *web.Response {
	file, err := findFile(r)
	if err != nil {
		return web.Fail(err)
	}
	if file.Purging || !file.IsImage() {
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
	return media.LibraryFiles(r).Find[media.File](r, id)
}

func change(r *web.Request, update func(context.Context, media.File) error) *web.Response {
	if err := withLockedFile(r, update); err != nil {
		return web.Fail(err)
	}
	return adminaccess.MediaOperationResponse(r, web.NoContent())
}

func withLockedFile(r *web.Request, update func(context.Context, media.File) error) error {
	id, err := r.PathInt("file")
	if err != nil {
		return err
	}
	authorize := adminaccess.MediaWriteGuard(r)
	return db.Transaction(r, func(ctx context.Context) error {
		if err := authorize(ctx); err != nil {
			return err
		}
		file, err := media.LibraryFiles(ctx).LockForUpdate().Find[media.File](ctx, id)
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
		return catalog.Invalid("file", adminaccess.Text(ctx, "L’immagine è in uso. Rimuovi prima le assegnazioni.", "The image is in use. Remove its assignments first."))
	}
	return nil
}

func checkFolder(ctx context.Context, id int64) error {
	_, err := media.LibraryFolders(ctx).SharedLock().Find[media.Folder](ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return catalog.Invalid("folder_id", adminaccess.Text(ctx, "Seleziona una cartella esistente.", "Choose an existing folder."))
	}
	return err
}
