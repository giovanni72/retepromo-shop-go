package mediafolders

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/validation"
	"go.laravel.com/web"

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
	if err := validateName(input.Name); err != nil {
		return web.Fail(err)
	}
	id, err := media.Folders.InsertGetID(r, db.Values{"name": input.Name, "parent_id": input.ParentID})
	if err != nil {
		return folderError(err)
	}
	return web.Created(media.Folder{ID: id, Name: input.Name, ParentID: &input.ParentID})
}

func Update(r *web.Request) *web.Response {
	id, err := r.PathInt("folder")
	if err != nil {
		return web.Fail(err)
	}
	if id == media.RootFolder {
		return web.Abort(404)
	}
	var input struct {
		Name string `json:"name"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if err := validateName(input.Name); err != nil {
		return web.Fail(err)
	}
	count, err := media.Folders.WhereEq("id", id).Update(r, db.Values{"name": input.Name})
	if err != nil {
		return folderError(err)
	}
	if count == 0 {
		return web.Abort(404)
	}
	return web.NoContent()
}

func Destroy(r *web.Request) *web.Response {
	id, err := r.PathInt("folder")
	if err != nil {
		return web.Fail(err)
	}
	if id == media.RootFolder {
		return web.Abort(404)
	}
	err = db.Transaction(r, func(ctx context.Context) error {
		if _, err := media.Folders.LockForUpdate().Find[media.Folder](ctx, id); err != nil {
			return err
		}
		children, err := media.Folders.WhereEq("parent_id", id).Exists(ctx)
		if err != nil {
			return err
		}
		files, err := media.Files.WhereEq("folder_id", id).Exists(ctx)
		if err != nil {
			return err
		}
		if children || files {
			return catalog.Invalid("folder", "Puoi eliminare solo una cartella vuota. Controlla anche il cestino.")
		}
		_, err = media.Folders.WhereEq("id", id).Delete(ctx)
		return err
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}

func validateName(name string) error {
	var invalid validation.Errors
	catalog.CheckText(&invalid, "name", name, 120, true, false)
	if strings.ContainsAny(name, "/\\") || name == "." || name == ".." {
		invalid.Add("name", "Inserisci un nome di cartella valido.")
	}
	if len(invalid) != 0 {
		return &web.InputError{Fields: invalid}
	}
	return nil
}

func folderError(err error) *web.Response {
	switch catalog.Constraint(err) {
	case "media_folders_sibling_name":
		return web.Invalid("name", "Esiste già una cartella con questo nome.")
	case "media_folders_parent_id_foreign", "media_folders_parent_id_fkey":
		return web.Invalid("parent_id", "Seleziona una cartella esistente.")
	}
	return web.Fail(err)
}
