package mediafolders

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/media"
)

func Store(r *web.Request) *web.Response {
	var input struct {
		Name     string `json:"name"`
		ParentID int64  `json:"parent_id"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if err := validateName(r, input.Name); err != nil {
		return web.Fail(err)
	}
	authorize := adminaccess.MediaWriteGuard(r)
	id, err := db.TransactionValue(r, func(ctx context.Context) (int64, error) {
		if err := authorize(ctx); err != nil {
			return 0, err
		}
		if input.ParentID == 0 {
			root, err := media.LibraryRoot(ctx, true)
			if err != nil {
				return 0, err
			}
			input.ParentID = root
		}
		if err := checkDestination(ctx, 0, input.ParentID); err != nil {
			return 0, err
		}
		values := db.Values{"name": input.Name, "parent_id": input.ParentID}
		if owner := media.LibraryOwner(ctx); owner != 0 {
			values["owner_id"] = owner
		}
		return media.LibraryFolders(ctx).InsertGetID(ctx, values)
	})
	if err != nil {
		return folderError(r, err)
	}
	return adminaccess.MediaOperationResponse(r, web.Created(media.Folder{ID: id, Name: input.Name, ParentID: &input.ParentID}))
}

func Update(r *web.Request) *web.Response {
	id, err := r.PathInt("folder")
	if err != nil {
		return web.Fail(err)
	}
	var input struct {
		Name     string `json:"name"`
		ParentID *int64 `json:"parent_id"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if err := validateName(r, input.Name); err != nil {
		return web.Fail(err)
	}
	authorize := adminaccess.MediaWriteGuard(r)
	err = db.Transaction(r, func(ctx context.Context) error {
		if err := authorize(ctx); err != nil {
			return err
		}
		// Moving folders must serialize the ancestry check across concurrent changes.
		root, err := media.LibraryRoot(ctx, false)
		if err != nil {
			return err
		}
		if root == 0 || id == root {
			return &db.NotFoundError{Table: "media_folders"}
		}
		folders := media.LibraryFolders(ctx)
		if _, err := folders.LockForUpdate().Find[media.Folder](ctx, root); err != nil {
			return err
		}
		folder, err := folders.LockForUpdate().Find[media.Folder](ctx, id)
		if err != nil {
			return err
		}
		values := db.Values{"name": input.Name}
		if input.ParentID != nil && (folder.ParentID == nil || *input.ParentID != *folder.ParentID) {
			if err := checkDestination(ctx, id, *input.ParentID); err != nil {
				return err
			}
			values["parent_id"] = *input.ParentID
		}
		_, err = folders.WhereEq("id", id).Update(ctx, values)
		return err
	})
	if err != nil {
		return folderError(r, err)
	}
	return adminaccess.MediaOperationResponse(r, web.NoContent())
}

func checkDestination(ctx context.Context, id, parent int64) error {
	if _, err := media.LibraryFolders(ctx).SharedLock().Find[media.Folder](ctx, parent); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return catalog.Invalid("parent_id", adminaccess.Text(ctx, "Seleziona una cartella esistente.", "Choose an existing folder."))
		}
		return err
	}
	cycle, err := db.SelectOne[bool](ctx, `WITH RECURSIVE ancestors AS (
		SELECT id, parent_id FROM media_folders WHERE id=?
		UNION
		SELECT f.id, f.parent_id FROM media_folders f JOIN ancestors a ON f.id=a.parent_id
	) SELECT EXISTS(SELECT 1 FROM ancestors WHERE id=?)`, parent, id)
	if err != nil {
		return err
	}
	if cycle {
		return catalog.Invalid("parent_id", adminaccess.Text(ctx, "Scegli una cartella esterna a quella che stai spostando.", "Choose a folder outside the one you are moving."))
	}
	return nil
}

func Destroy(r *web.Request) *web.Response {
	id, err := r.PathInt("folder")
	if err != nil {
		return web.Fail(err)
	}
	authorize := adminaccess.MediaWriteGuard(r)
	err = db.Transaction(r, func(ctx context.Context) error {
		if err := authorize(ctx); err != nil {
			return err
		}
		folders := media.LibraryFolders(ctx)
		folder, err := folders.LockForUpdate().Find[media.Folder](ctx, id)
		if err != nil {
			return err
		}
		if folder.ParentID == nil {
			return &db.NotFoundError{Table: "media_folders"}
		}
		children, err := folders.WhereEq("parent_id", id).Exists(ctx)
		if err != nil {
			return err
		}
		files, err := media.LibraryFiles(ctx).WhereEq("folder_id", id).Exists(ctx)
		if err != nil {
			return err
		}
		if children || files {
			return catalog.Invalid("folder", adminaccess.Text(ctx, "Puoi eliminare solo una cartella vuota. Controlla anche il cestino.", "You can only delete an empty folder. Check the trash as well."))
		}
		_, err = folders.WhereEq("id", id).Delete(ctx)
		return err
	})
	if err != nil {
		return web.Fail(err)
	}
	return adminaccess.MediaOperationResponse(r, web.NoContent())
}

func validateName(ctx context.Context, name string) error {
	switch {
	case name == "":
		return catalog.Invalid("name", adminaccess.Text(ctx, "Compila questo campo.", "Fill in this field."))
	case utf8.RuneCountInString(name) > 120:
		return catalog.Invalid("name", adminaccess.Text(ctx, "Usa al massimo 120 caratteri.", "Use up to 120 characters."))
	case strings.ContainsFunc(name, unicode.IsControl):
		return catalog.Invalid("name", adminaccess.Text(ctx, "Rimuovi i caratteri non validi.", "Remove invalid characters."))
	case strings.ContainsAny(name, "/\\") || name == "." || name == "..":
		return catalog.Invalid("name", adminaccess.Text(ctx, "Inserisci un nome di cartella valido.", "Enter a valid folder name."))
	}
	return nil
}

func folderError(r *web.Request, err error) *web.Response {
	switch catalog.Constraint(err) {
	case "media_folders_sibling_name":
		return web.Invalid("name", adminaccess.Text(r, "Esiste già una cartella con questo nome.", "A folder with this name already exists."))
	case "media_folders_parent_id_foreign", "media_folders_parent_id_fkey":
		return web.Invalid("parent_id", adminaccess.Text(r, "Seleziona una cartella esistente.", "Choose an existing folder."))
	}
	return web.Fail(err)
}
