package mediacopies

import (
	"go.laravel.com/web"

	"app/support/adminaccess"
	"app/support/media"
)

func Store(r *web.Request) *web.Response {
	id, err := r.PathInt("file")
	if err != nil {
		return web.Fail(err)
	}
	var input struct {
		Name     string `json:"name"`
		FolderID int64  `json:"folder_id"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	file, err := media.CopyFile(r, id, input.FolderID, input.Name, adminaccess.MediaWriteGuard(r))
	if err != nil {
		return web.Fail(media.WriteError(r, "file", err))
	}
	return adminaccess.MediaOperationResponse(r, web.Created(file))
}
