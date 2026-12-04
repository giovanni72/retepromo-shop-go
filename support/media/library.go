package media

import (
	"context"
	"database/sql"
	"errors"

	"go.laravel.com/db"
)

type libraryOwnerKey struct{}

func WithLibraryOwner(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, libraryOwnerKey{}, id)
}

func LibraryOwner(ctx context.Context) int64 {
	id, _ := ctx.Value(libraryOwnerKey{}).(int64)
	return id
}

func LibraryFolders(ctx context.Context) *db.Query {
	return inLibrary(ctx, allFolders)
}

func inLibrary(ctx context.Context, query *db.Query) *db.Query {
	if owner := LibraryOwner(ctx); owner != 0 {
		return query.WhereEq("owner_id", owner)
	}
	return query.WhereNull("owner_id")
}

func LibraryFiles(ctx context.Context) *db.Query {
	if LibraryOwner(ctx) == 0 {
		return Files
	}
	return allFiles.WhereIn("folder_id", LibraryFolders(ctx).Select("id"))
}

func LibraryRoot(ctx context.Context, create bool) (int64, error) {
	owner := LibraryOwner(ctx)
	if owner == 0 {
		return RootFolder, nil
	}
	root := LibraryFolders(ctx).WhereNull("parent_id")
	id, err := root.Value[int64](ctx, "id")
	if !errors.Is(err, sql.ErrNoRows) {
		return id, err
	}
	if !create {
		return 0, nil
	}
	if _, err := allFolders.InsertOrIgnore(ctx, db.Values{"name": "File personali", "owner_id": owner}); err != nil {
		return 0, err
	}
	return root.Value[int64](ctx, "id")
}
